package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

// startHelper connects a fake session helper to hub, as session sess.
func startHelper(t *testing.T, hub *Hub, plat Platform, sess uint32) (stop func()) {
	t.Helper()
	svcSide, helperSide := net.Pipe()
	hc := newIPCConn(helperSide)
	go func() { _ = serveHelper(hc, plat) }()
	go hub.Attach(newIPCConn(svcSide), ipcMsg{Op: "helper", Session: sess, User: "me"})
	waitFor(t, func() bool {
		hub.mu.Lock()
		defer hub.mu.Unlock()
		for _, l := range hub.links {
			if l.session == sess && l.conn.rw == svcSide {
				return true
			}
		}
		return false
	})
	return func() { helperSide.Close() }
}

func TestSplitPlatformRoutesDesktopCommandsToHelper(t *testing.T) {
	hub := newHub(nil)
	local, desk := &fakePlatform{}, &fakePlatform{}
	sp := &splitPlatform{local: local, hub: hub}

	// Nobody signed in: desktop commands fail clearly, lock is a no-op,
	// power still works.
	if err := sp.Keys("right"); !errors.Is(err, errNoSession) {
		t.Fatalf("keys without session: %v", err)
	}
	if err := sp.Lock(); err != nil {
		t.Fatalf("lock at sign-in screen: %v", err)
	}
	if err := sp.Sleep(); err != nil || local.calls[0] != "sleep" {
		t.Fatalf("sleep: %v %v", err, local.calls)
	}

	stop := startHelper(t, hub, desk, 1)
	defer stop()
	for _, k := range []string{"right", "right", "left", "f5"} {
		if err := sp.Keys(k); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(desk.calls, ","); got != "keys:right,keys:right,keys:left,keys:f5" {
		t.Fatalf("order: %s", got)
	}
	jpeg, err := sp.Screenshot()
	if err != nil || !bytes.Equal(jpeg, []byte{0xFF, 0xD8}) {
		t.Fatalf("screenshot: %v %x", err, jpeg)
	}
	if info := sp.Info(); info.SignedIn == nil || !*info.SignedIn || info.User != "me" {
		t.Fatalf("info: %+v", info)
	}
	if len(local.calls) != 1 {
		t.Fatalf("desktop commands leaked to the service: %v", local.calls)
	}
}

func TestHelperErrorsAndDisconnect(t *testing.T) {
	hub := newHub(nil)
	desk := &fakePlatform{fail: map[string]error{"keys:up": errors.New("boom")}}
	sp := &splitPlatform{local: &fakePlatform{}, hub: hub}
	stop := startHelper(t, hub, desk, 1)
	if err := sp.Keys("up"); err == nil || err.Error() != "boom" {
		t.Fatalf("want boom, got %v", err)
	}
	stop()
	waitFor(t, func() bool { ok, _ := hub.SignedIn(); return !ok })
	if err := sp.Keys("up"); !errors.Is(err, errNoSession) {
		t.Fatalf("after disconnect: %v", err)
	}
}

func TestHubPrefersActiveSessionAndReplacesReconnects(t *testing.T) {
	active := uint32(2)
	hub := newHub(func() uint32 { return active })
	a, b, b2 := &fakePlatform{}, &fakePlatform{}, &fakePlatform{}
	defer startHelper(t, hub, a, 1)()
	defer startHelper(t, hub, b, 2)()
	ctx := context.Background()
	if _, err := hub.Call(ctx, "keys", helperParams{Key: "space"}); err != nil {
		t.Fatal(err)
	}
	if len(b.calls) != 1 || len(a.calls) != 0 {
		t.Fatalf("active session not preferred: a=%v b=%v", a.calls, b.calls)
	}
	defer startHelper(t, hub, b2, 2)() // session 2's helper reconnects
	waitFor(t, func() bool { hub.mu.Lock(); defer hub.mu.Unlock(); return len(hub.links) == 2 })
	if _, err := hub.Call(ctx, "keys", helperParams{Key: "space"}); err != nil {
		t.Fatal(err)
	}
	if len(b2.calls) != 1 {
		t.Fatalf("reconnected helper not used: %v", b2.calls)
	}
}

func TestHubCallTimesOut(t *testing.T) {
	hub := newHub(nil)
	svcSide, helperSide := net.Pipe()
	defer helperSide.Close()
	go hub.Attach(newIPCConn(svcSide), ipcMsg{Session: 1})
	go func() { // a helper that reads but never answers
		c := newIPCConn(helperSide)
		for {
			if _, err := c.recv(); err != nil {
				return
			}
		}
	}()
	waitFor(t, func() bool { ok, _ := hub.SignedIn(); return ok })
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := hub.Call(ctx, "keys", nil); err == nil {
		t.Fatal("expected a timeout")
	}
}
