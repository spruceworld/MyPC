package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
)

// Realtime is a minimal Phoenix-protocol client for Supabase Realtime. It joins
// one public broadcast topic and signals on every message. Nudges carry no
// data: on a nudge the agent fetches its commands over authenticated RPC.
type Realtime struct {
	wsURL string
	topic string
	// Connected reports connection changes, so the agent can fetch on (re)connect.
	OnConnect func()
	// OnNudge receives the broadcast's inner payload (may be empty).
	OnNudge func(payload json.RawMessage)
	kick    chan struct{}
}

func newRealtime(supabaseURL, key, topic string) (*Realtime, error) {
	u, err := url.Parse(strings.TrimRight(supabaseURL, "/"))
	if err != nil {
		return nil, err
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return nil, fmt.Errorf("bad supabase url %q", supabaseURL)
	}
	u.Path += "/realtime/v1/websocket"
	u.RawQuery = url.Values{"apikey": {key}, "vsn": {"1.0.0"}}.Encode()
	return &Realtime{wsURL: u.String(), topic: topic, kick: make(chan struct{}, 1)}, nil
}

type phxMessage struct {
	Topic   string          `json:"topic"`
	Event   string          `json:"event"`
	Payload json.RawMessage `json:"payload"`
	Ref     *string         `json:"ref"`
	JoinRef *string         `json:"join_ref,omitempty"`
}

func joinMessage(topic, ref string) phxMessage {
	payload, _ := json.Marshal(map[string]any{
		"config": map[string]any{
			"broadcast": map[string]any{"self": false, "ack": false},
			"presence":  map[string]any{"key": ""},
			"private":   false,
		},
	})
	return phxMessage{Topic: "realtime:" + topic, Event: "phx_join", Payload: payload, Ref: &ref, JoinRef: &ref}
}

func heartbeatMessage(ref string) phxMessage {
	return phxMessage{Topic: "phoenix", Event: "heartbeat", Payload: json.RawMessage(`{}`), Ref: &ref}
}

// Reconnect drops the current connection (if any) and dials again at once.
func (r *Realtime) Reconnect() {
	select {
	case r.kick <- struct{}{}:
	default:
	}
}

// Run keeps a connection open until ctx ends, reconnecting with backoff.
func (r *Realtime) Run(ctx context.Context) {
	backoff := time.Second
	for ctx.Err() == nil {
		start := time.Now()
		sctx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		var kicked atomic.Bool
		go func() {
			select {
			case <-r.kick:
				kicked.Store(true)
				cancel()
			case <-done:
			}
		}()
		err := r.session(sctx)
		close(done)
		cancel()
		if kicked.Load() {
			backoff = time.Second
			continue
		}
		if ctx.Err() != nil {
			return
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		log.Printf("realtime disconnected: %v (retry in %s)", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-r.kick:
		case <-time.After(backoff):
		}
		backoff = min(backoff*2, 15*time.Second)
	}
}

func (r *Realtime) session(parent context.Context) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()

	dialCtx, dialCancel := context.WithTimeout(ctx, 20*time.Second)
	conn, _, err := websocket.Dial(dialCtx, r.wsURL, nil)
	dialCancel()
	if err != nil {
		return err
	}
	defer conn.CloseNow()
	conn.SetReadLimit(1 << 20)

	ref := 0
	next := func() string { ref++; return strconv.Itoa(ref) }
	write := func(m phxMessage) error {
		b, _ := json.Marshal(m)
		wctx, c := context.WithTimeout(ctx, 10*time.Second)
		defer c()
		return conn.Write(wctx, websocket.MessageText, b)
	}

	joinRef := next()
	if err := write(joinMessage(r.topic, joinRef)); err != nil {
		return err
	}

	// Heartbeats keep the socket alive through NATs and let us notice a dead
	// link: if no reply arrives within two intervals, the read below times out.
	go func() {
		t := time.NewTicker(25 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := write(heartbeatMessage(next())); err != nil {
					cancel()
					return
				}
			}
		}
	}()

	for {
		rctx, c := context.WithTimeout(ctx, 40*time.Second)
		_, data, err := conn.Read(rctx)
		c()
		if err != nil {
			return err
		}
		var m phxMessage
		if json.Unmarshal(data, &m) != nil {
			continue
		}
		switch {
		case m.Event == "phx_reply" && m.Ref != nil && *m.Ref == joinRef:
			var p struct {
				Status   string          `json:"status"`
				Response json.RawMessage `json:"response"`
			}
			_ = json.Unmarshal(m.Payload, &p)
			if p.Status != "ok" {
				return fmt.Errorf("join refused: %s", string(p.Response))
			}
			log.Print("realtime connected")
			if r.OnConnect != nil {
				r.OnConnect()
			}
		case m.Event == "broadcast" && m.Topic == "realtime:"+r.topic:
			if r.OnNudge != nil {
				var b struct {
					Payload json.RawMessage `json:"payload"`
				}
				_ = json.Unmarshal(m.Payload, &b)
				r.OnNudge(b.Payload)
			}
		case m.Event == "phx_error" || m.Event == "phx_close":
			if m.Topic == "realtime:"+r.topic {
				return fmt.Errorf("channel %s", m.Event)
			}
		}
	}
}
