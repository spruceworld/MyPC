package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestRealtimeURL(t *testing.T) {
	r, err := newRealtime("https://abc.supabase.co/", "sb_publishable_x", "device-1")
	if err != nil {
		t.Fatal(err)
	}
	want := "wss://abc.supabase.co/realtime/v1/websocket?apikey=sb_publishable_x&vsn=1.0.0"
	if r.wsURL != want {
		t.Fatalf("got %s", r.wsURL)
	}
}

// A tiny Phoenix server: accept the join, then broadcast one nudge.
func TestRealtimeJoinsAndNudges(t *testing.T) {
	joined := make(chan phxMessage, 1)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("apikey") != "key" {
			http.Error(w, "no key", 401)
			return
		}
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		ctx := r.Context()
		_, data, err := c.Read(ctx)
		if err != nil {
			return
		}
		var m phxMessage
		_ = json.Unmarshal(data, &m)
		joined <- m
		reply, _ := json.Marshal(phxMessage{Topic: m.Topic, Event: "phx_reply", Ref: m.Ref,
			Payload: json.RawMessage(`{"status":"ok","response":{}}`)})
		_ = c.Write(ctx, websocket.MessageText, reply)
		nudge, _ := json.Marshal(phxMessage{Topic: m.Topic, Event: "broadcast",
			Payload: json.RawMessage(`{"type":"broadcast","event":"nudge","payload":{}}`)})
		_ = c.Write(ctx, websocket.MessageText, nudge)
		<-ctx.Done()
	}))
	defer ts.Close()

	r, err := newRealtime(strings.Replace(ts.URL, "http://", "http://", 1), "key", "device-abc")
	if err != nil {
		t.Fatal(err)
	}
	connected, nudged := make(chan struct{}, 1), make(chan struct{}, 1)
	r.OnConnect = func() { connected <- struct{}{} }
	r.OnNudge = func(json.RawMessage) { nudged <- struct{}{} }

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go r.Run(ctx)

	m := <-joined
	if m.Topic != "realtime:device-abc" || m.Event != "phx_join" {
		t.Fatalf("bad join %+v", m)
	}
	var p struct {
		Config struct {
			Private bool `json:"private"`
		} `json:"config"`
	}
	_ = json.Unmarshal(m.Payload, &p)
	if p.Config.Private {
		t.Fatal("topic must be joined as a public channel")
	}
	for _, ch := range []chan struct{}{connected, nudged} {
		select {
		case <-ch:
		case <-ctx.Done():
			t.Fatal("timed out waiting for connect/nudge")
		}
	}
}

func TestReconnectDialsAgainImmediately(t *testing.T) {
	var dials atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		dials.Add(1)
		c, err := websocket.Accept(w, req, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			if _, _, err := c.Read(req.Context()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()

	r, err := newRealtime(srv.URL, "k", "t")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.Run(ctx)
	waitFor(t, func() bool { return dials.Load() == 1 })
	r.Reconnect()
	waitFor(t, func() bool { return dials.Load() == 2 })
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}
