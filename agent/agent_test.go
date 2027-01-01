package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePlatform records calls in order.
type fakePlatform struct {
	mu    sync.Mutex
	calls []string
	fail  map[string]error
}

func (f *fakePlatform) rec(name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, name)
	return f.fail[name]
}
func (f *fakePlatform) Shutdown(d int) error        { return f.rec("shutdown") }
func (f *fakePlatform) Restart(d int) error         { return f.rec("restart") }
func (f *fakePlatform) CancelShutdown() error       { return f.rec("cancel") }
func (f *fakePlatform) Sleep() error                { return f.rec("sleep") }
func (f *fakePlatform) Hibernate() error            { return f.rec("hibernate") }
func (f *fakePlatform) Lock() error                 { return f.rec("lock") }
func (f *fakePlatform) SignOut() error              { return f.rec("signout") }
func (f *fakePlatform) Volume(string, int) error    { return f.rec("volume") }
func (f *fakePlatform) Media(string) error          { return f.rec("media") }
func (f *fakePlatform) OpenApp(a App) error         { return f.rec("app:" + a.ID) }
func (f *fakePlatform) OpenURL(string) error        { return f.rec("url") }
func (f *fakePlatform) Screenshot() ([]byte, error) { return []byte{0xFF, 0xD8}, f.rec("screenshot") }
func (f *fakePlatform) Message(string) error        { return f.rec("message") }
func (f *fakePlatform) Keys(k string) error         { return f.rec("keys:" + k) }
func (f *fakePlatform) Clipboard(string) error      { return f.rec("clipboard") }
func (f *fakePlatform) SetWakeChecks(bool) error    { return f.rec("wake") }
func (f *fakePlatform) WakeChecksEnabled() bool     { return false }
func (f *fakePlatform) KeepAwake() func()           { return func() {} }
func (f *fakePlatform) Info() DeviceInfo            { return DeviceInfo{OS: "test"} }

// fakeServer stands in for Supabase's /rest/v1/rpc endpoint.
type fakeServer struct {
	mu      sync.Mutex
	events  []string // rpc names + details, in order
	pending []Command
	removed bool
	fetches int
}

func (s *fakeServer) handler(platform *fakePlatform) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fn := strings.TrimPrefix(r.URL.Path, "/rest/v1/rpc/")
		body, _ := io.ReadAll(r.Body)
		var args map[string]any
		_ = json.Unmarshal(body, &args)
		if r.Header.Get("apikey") != "sb_publishable_test" {
			w.WriteHeader(401)
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.removed {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"code":"28P01","message":"unknown device"}`))
			return
		}
		switch fn {
		case "agent_pending":
			s.fetches++
			_ = json.NewEncoder(w).Encode(s.pending)
			s.pending = nil
		case "agent_complete":
			platform.mu.Lock()
			after := len(platform.calls)
			platform.mu.Unlock()
			s.events = append(s.events, "complete:"+boolStr(args["p_ok"])+":after="+itoa(after))
			w.WriteHeader(204)
		case "agent_heartbeat":
			s.events = append(s.events, "heartbeat:"+args["p_state"].(string))
			_, _ = w.Write([]byte(`[{"device_id":"d1","device_name":"PC","topic":"t"}]`))
		default:
			w.WriteHeader(404)
		}
	})
}

func boolStr(v any) string {
	if b, _ := v.(bool); b {
		return "ok"
	}
	return "fail"
}

func itoa(i int) string { return string(rune('0' + i)) }

// run fetches, executes and waits for async reports.
func run(a *agent) error {
	err := a.fetchAndRun(context.Background())
	a.wg.Wait()
	return err
}

func newTestAgent(t *testing.T, srv *fakeServer) (*agent, *fakePlatform) {
	t.Helper()
	plat := &fakePlatform{fail: map[string]error{}}
	ts := httptest.NewServer(srv.handler(plat))
	t.Cleanup(ts.Close)
	dir := t.TempDir()
	cfg := Config{SupabaseURL: ts.URL, SupabaseKey: "sb_publishable_test", Token: "tok", Topic: "t", DeviceName: "PC"}
	a := newAgent(cfg, pathsIn(dir), plat)
	a.apps = []App{{ID: "notepad", Name: "Notepad", Path: "notepad.exe"}}
	return a, plat
}

func TestShutdownReportsBeforeGoingDark(t *testing.T) {
	srv := &fakeServer{pending: []Command{cmd("shutdown", `{"delay":0}`)}}
	a, plat := newTestAgent(t, srv)
	if err := run(a); err != nil {
		t.Fatal(err)
	}
	// shutdown.exe is scheduled (with a grace delay), then success and state are reported.
	want := []string{"complete:ok:after=1", "heartbeat:shutting_down"}
	if strings.Join(srv.events, ",") != strings.Join(want, ",") || plat.calls[0] != "shutdown" {
		t.Fatalf("events %v calls %v", srv.events, plat.calls)
	}
}

func TestSleepReportsFirst(t *testing.T) {
	srv := &fakeServer{pending: []Command{cmd("sleep", `{}`)}}
	a, plat := newTestAgent(t, srv)
	_ = run(a)
	want := "complete:ok:after=0,heartbeat:sleeping"
	if strings.Join(srv.events, ",") != want || len(plat.calls) != 1 || plat.calls[0] != "sleep" {
		t.Fatalf("events %v calls %v", srv.events, plat.calls)
	}
}

func TestFailuresAreReported(t *testing.T) {
	srv := &fakeServer{pending: []Command{cmd("lock", `{}`), cmd("open_app", `{"id":"spotify"}`), cmd("rm_rf", `{}`)}}
	a, plat := newTestAgent(t, srv)
	plat.fail["lock"] = errors.New("nope")
	_ = run(a)
	if strings.Join(srv.events, ",") != "complete:fail:after=1,complete:fail:after=1,complete:fail:after=1" {
		t.Fatalf("events %v", srv.events)
	}
}

func TestAllowlistedAppOpens(t *testing.T) {
	srv := &fakeServer{pending: []Command{cmd("open_app", `{"id":"notepad"}`)}}
	a, plat := newTestAgent(t, srv)
	_ = run(a)
	if len(plat.calls) != 1 || plat.calls[0] != "app:notepad" || srv.events[0] != "complete:ok:after=1" {
		t.Fatalf("events %v calls %v", srv.events, plat.calls)
	}
}

func TestScreenshotIsUploaded(t *testing.T) {
	srv := &fakeServer{pending: []Command{cmd("screenshot", `{}`)}}
	a, _ := newTestAgent(t, srv)
	var got []byte
	a.upload = func(_ context.Context, _, token, id string, jpeg []byte) error {
		if token != "tok" || id == "" {
			t.Errorf("bad upload args %q %q", token, id)
		}
		got = jpeg
		return nil
	}
	_ = run(a)
	if len(got) != 2 || len(srv.events) != 0 {
		t.Fatalf("upload %v events %v (web app completes screenshots)", got, srv.events)
	}
}

func TestRemovedDeviceIsDetected(t *testing.T) {
	srv := &fakeServer{removed: true}
	a, _ := newTestAgent(t, srv)
	if err := run(a); !errors.Is(err, errRemoved) {
		t.Fatalf("want errRemoved, got %v", err)
	}
}

func TestLoadAppsMergesValidEntries(t *testing.T) {
	dir := t.TempDir()
	p := pathsIn(dir)
	_ = os.WriteFile(p.Apps, []byte(`[
		{"id":"spotify","name":"Spotify","path":"C:\\Spotify.exe"},
		{"id":"Bad ID","name":"x","path":"y"},
		{"id":"notepad","name":"dupe","path":"z"},
		{"id":"nopath","name":"x"}
	]`), 0o600)
	apps := loadApps(p, []App{{ID: "notepad", Name: "Notepad", Path: "notepad.exe"}})
	if len(apps) != 2 || apps[1].ID != "spotify" {
		t.Fatalf("got %+v", apps)
	}
}

func TestConfigRoundTrip(t *testing.T) {
	p := pathsIn(filepath.Join(t.TempDir(), "nested"))
	c := Config{SupabaseURL: "https://x.supabase.co", SupabaseKey: "k", Token: "t", Topic: "tp", DeviceID: "d"}
	if err := saveConfig(p, c); err != nil {
		t.Fatal(err)
	}
	got, err := loadConfig(p)
	if err != nil || got != c {
		t.Fatalf("got %+v err %v", got, err)
	}
	st, _ := os.Stat(p.Config)
	if st.Mode().Perm()&0o077 != 0 {
		t.Fatalf("config readable by others: %v", st.Mode())
	}
}

func TestSignedNudgeRunsWithoutFetchAndOnlyOnce(t *testing.T) {
	c := cmd("keys", `{"key":"right"}`)
	srv := &fakeServer{pending: []Command{c}} // the poll would deliver it again
	a, plat := newTestAgent(t, srv)
	n := signedNudge{V: 1, ID: c.ID, Type: c.Type, Params: string(c.Params), TS: time.Now().UnixMilli()}
	a.onNudge(makeNudge(a.key, n))

	got := <-a.direct
	a.runOnce(context.Background(), got)
	a.wg.Wait()
	if srv.fetches != 0 || len(plat.calls) != 1 || plat.calls[0] != "keys:right" {
		t.Fatalf("fetches %d calls %v", srv.fetches, plat.calls)
	}
	_ = run(a) // poll returns the same id: must not run twice
	if len(plat.calls) != 1 {
		t.Fatalf("ran twice: %v", plat.calls)
	}
}

func TestUnsignedNudgeFallsBackToFetch(t *testing.T) {
	a, _ := newTestAgent(t, &fakeServer{})
	a.onNudge(json.RawMessage(`{}`))
	select {
	case <-a.nudge:
	default:
		t.Fatal("unsigned nudge should trigger a fetch")
	}
}

func TestStaleInteractiveCommandsAreDropped(t *testing.T) {
	old := time.Now().Add(-5 * time.Minute)
	fresh := time.Now().Add(-2 * time.Second)
	cases := []struct {
		cmd     Command
		wantRan bool
	}{
		{Command{ID: nextID(), Type: "keys", Params: json.RawMessage(`{"key":"right"}`), CreatedAt: old}, false},
		{Command{ID: nextID(), Type: "keys", Params: json.RawMessage(`{"key":"right"}`), CreatedAt: fresh}, true},
		{Command{ID: nextID(), Type: "lock", Params: json.RawMessage(`{}`), CreatedAt: old}, true},
	}
	for _, tc := range cases {
		if got := !tc.cmd.CreatedAt.IsZero() && !isPowerType(tc.cmd.Type) && serverNow().Sub(tc.cmd.CreatedAt) > interactiveTTL; got == tc.wantRan {
			t.Errorf("%s created %s ago: dropped=%v", tc.cmd.Type, time.Since(tc.cmd.CreatedAt).Round(time.Second), got)
		}
	}
}

func TestServerClockSkew(t *testing.T) {
	defer clockSkew.Store(0)
	noteServerTime(time.Now().Add(2 * time.Minute).UTC().Format(http.TimeFormat))
	if d := serverNow().Sub(time.Now()); d < 110*time.Second || d > 130*time.Second {
		t.Fatalf("skew %s, want about 2m", d)
	}
	noteServerTime(time.Now().Add(time.Second).UTC().Format(http.TimeFormat))
	if clockSkew.Load() != 0 {
		t.Fatal("sub-3s differences should be ignored")
	}
}
