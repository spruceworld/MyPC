package main

import (
	"encoding/json"
	"strconv"
	"sync/atomic"
	"testing"
)

var cmdSeq atomic.Int64

// cmd builds a test command with a unique id.
func cmd(t, params string) Command {
	return Command{ID: "c" + strconv.FormatInt(cmdSeq.Add(1), 10), Type: t, Params: json.RawMessage(params)}
}

func TestParseCommandAccepts(t *testing.T) {
	cases := []struct {
		c    Command
		want parsed
	}{
		{cmd("lock", `{}`), parsed{Type: "lock"}},
		{cmd("shutdown", `{"delay":600}`), parsed{Type: "shutdown", Delay: 600}},
		{cmd("volume", `{"action":"set","level":40}`), parsed{Type: "volume", Action: "set", Level: 40}},
		{cmd("media", `{"key":"next"}`), parsed{Type: "media", Key: "next"}},
		{cmd("open_app", `{"id":"notepad","name":"Notepad"}`), parsed{Type: "open_app", AppID: "notepad"}},
		{cmd("open_url", `{"url":"https://example.com/a?b=1"}`), parsed{Type: "open_url", URL: "https://example.com/a?b=1"}},
		{cmd("message", `{"text":"  dinner's ready  "}`), parsed{Type: "message", Text: "dinner's ready"}},
		{cmd("wake_checks", `{"enabled":true}`), parsed{Type: "wake_checks", Enabled: true}},
		{cmd("keys", `{"key":"f5"}`), parsed{Type: "keys", Key: "f5"}},
		{cmd("clipboard", `{"text":"hello"}`), parsed{Type: "clipboard", Text: "hello"}},
	}
	for _, tc := range cases {
		got, err := parseCommand(tc.c)
		if err != nil {
			t.Errorf("%s %s: unexpected error %v", tc.c.Type, tc.c.Params, err)
			continue
		}
		if got != tc.want {
			t.Errorf("%s: got %+v want %+v", tc.c.Type, got, tc.want)
		}
	}
}

func TestParseCommandRejects(t *testing.T) {
	bad := []Command{
		cmd("format_disk", `{}`),
		cmd("shutdown", `{"delay":-1}`),
		cmd("volume", `{"action":"set","level":101}`),
		cmd("volume", `{"action":"set","level":10.5}`),
		cmd("volume", `{"action":"blast"}`),
		cmd("media", `{"key":"eject"}`),
		cmd("open_app", `{"id":"C:\\Windows\\System32\\cmd.exe"}`),
		cmd("open_app", `{"id":"../evil"}`),
		cmd("open_url", `{"url":"file:///C:/Windows/System32/cmd.exe"}`),
		cmd("open_url", `{"url":"javascript:alert(1)"}`),
		cmd("open_url", `{"url":"https://"}`),
		cmd("message", `{"text":"   "}`),
		cmd("wake_checks", `{"enabled":"yes"}`),
		cmd("lock", `not json`),
		cmd("keys", `{"key":"ctrl+alt+del"}`),
		cmd("clipboard", `{"text":""}`),
	}
	for _, c := range bad {
		if _, err := parseCommand(c); err == nil {
			t.Errorf("%s %s: expected rejection", c.Type, c.Params)
		}
	}
}

func TestPowerTransitions(t *testing.T) {
	if s, ok := isPowerTransition(parsed{Type: "shutdown"}); !ok || s != "shutting_down" {
		t.Fatal("immediate shutdown should be a transition")
	}
	if _, ok := isPowerTransition(parsed{Type: "shutdown", Delay: 600}); ok {
		t.Fatal("a scheduled shutdown leaves the PC online")
	}
	if s, _ := isPowerTransition(parsed{Type: "sleep"}); s != "sleeping" {
		t.Fatal("sleep should report sleeping")
	}
	if _, ok := isPowerTransition(parsed{Type: "lock"}); ok {
		t.Fatal("lock is not a transition")
	}
}

func TestNormalizeCode(t *testing.T) {
	if got := normalizeCode(" abcd-2345 \r\n"); got != "ABCD2345" {
		t.Fatalf("got %q", got)
	}
}

func TestCodeFromFilename(t *testing.T) {
	cases := map[string]string{
		`C:\Users\me\Downloads\MyPC-Setup-ABCD2345.exe`:      "ABCD2345",
		`C:\Users\me\Downloads\MyPC-Setup-abcd-2345 (1).exe`: "ABCD2345",
		"MyPC Setup ZZZZ9999.exe":                            "ZZZZ9999",
		"MyPC-Setup.exe":                                     "",
		"mypc-agent.exe":                                     "",
		"MyPC-Setup-ABCD23456.exe":                           "",
	}
	for in, want := range cases {
		if got := codeFromFilename(in); got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}
