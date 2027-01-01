package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// parsed is a validated command, ready to run.
type parsed struct {
	Type    string
	Delay   int
	Action  string
	Level   int
	Key     string
	AppID   string
	URL     string
	Text    string
	Enabled bool
}

// parseCommand checks a command strictly. The database already limits types,
// but the agent is the last line of defence and trusts nothing it receives.
func parseCommand(c Command) (parsed, error) {
	p := parsed{Type: c.Type}
	var raw map[string]any
	if len(c.Params) > 0 {
		if err := json.Unmarshal(c.Params, &raw); err != nil {
			return p, fmt.Errorf("bad params: %w", err)
		}
	}
	num := func(k string) (int, bool) {
		f, ok := raw[k].(float64)
		return int(f), ok && f == float64(int(f))
	}
	str := func(k string) string {
		s, _ := raw[k].(string)
		return s
	}

	switch c.Type {
	case "ping", "cancel_shutdown", "sleep", "hibernate", "lock", "sign_out", "screenshot":
	case "shutdown", "restart":
		if d, ok := num("delay"); ok {
			if d < 0 || d > 24*3600 {
				return p, errors.New("delay must be 0-86400 seconds")
			}
			p.Delay = d
		}
	case "volume":
		p.Action = str("action")
		switch p.Action {
		case "up", "down", "mute":
		case "set":
			l, ok := num("level")
			if !ok || l < 0 || l > 100 {
				return p, errors.New("level must be 0-100")
			}
			p.Level = l
		default:
			return p, fmt.Errorf("unknown volume action %q", p.Action)
		}
	case "media":
		p.Key = str("key")
		if p.Key != "play_pause" && p.Key != "next" && p.Key != "prev" {
			return p, fmt.Errorf("unknown media key %q", p.Key)
		}
	case "open_app":
		p.AppID = str("id")
		if !validAppID.MatchString(p.AppID) {
			return p, errors.New("bad app id")
		}
	case "open_url":
		u, err := url.Parse(str("url"))
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(str("url")) > 2000 {
			return p, errors.New("only http and https links can be opened")
		}
		p.URL = u.String()
	case "message":
		p.Text = strings.TrimSpace(str("text"))
		if p.Text == "" || utf8.RuneCountInString(p.Text) > 300 {
			return p, errors.New("message must be 1-300 characters")
		}
	case "keys":
		p.Key = str("key")
		if !allowedKeys[p.Key] {
			return p, fmt.Errorf("unknown key %q", p.Key)
		}
	case "clipboard":
		p.Text = str("text")
		if p.Text == "" || utf8.RuneCountInString(p.Text) > 5000 {
			return p, errors.New("clipboard text must be 1-5000 characters")
		}
	case "wake_checks":
		b, ok := raw["enabled"].(bool)
		if !ok {
			return p, errors.New("enabled must be true or false")
		}
		p.Enabled = b
	default:
		return p, fmt.Errorf("unsupported command %q (update the agent?)", c.Type)
	}
	return p, nil
}

// allowedKeys are the keystrokes the phone can send: a presentation remote
// plus a couple of window shortcuts. Nothing that can type arbitrary text.
var allowedKeys = map[string]bool{
	"left": true, "right": true, "up": true, "down": true,
	"space": true, "enter": true, "escape": true, "f5": true,
	"show_desktop": true, "alt_tab": true,
}

// isPowerTransition says whether a command takes the PC offline, and which state to report.
func isPowerTransition(p parsed) (string, bool) {
	switch p.Type {
	case "shutdown":
		if p.Delay == 0 {
			return "shutting_down", true
		}
	case "restart":
		if p.Delay == 0 {
			return "restarting", true
		}
	case "sleep", "hibernate":
		return "sleeping", true
	case "sign_out":
		return "off", true
	}
	return "", false
}
