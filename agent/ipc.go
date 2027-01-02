package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"
)

// Local IPC between the MyPC service (session 0, holds the connection and
// the device token) and processes in the signed-in user's session: the
// session helper, which carries out commands that need the user's desktop,
// and setup, which pairs the PC. Messages are JSON, one per line.

type ipcMsg struct {
	Op string `json:"op,omitempty"` // client -> service: status, pair, helper

	// pair
	Code string `json:"code,omitempty"`

	// helper hello
	Session uint32 `json:"session,omitempty"`
	User    string `json:"user,omitempty"`

	// service -> helper request / helper -> service reply
	ID     uint64          `json:"id,omitempty"`
	Type   string          `json:"type,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
	OK     bool            `json:"ok,omitempty"`
	Error  string          `json:"error,omitempty"`
	Data   []byte          `json:"data,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`

	// status / pair replies
	Paired bool   `json:"paired,omitempty"`
	Online bool   `json:"online,omitempty"`
	Name   string `json:"name,omitempty"`
}

type ipcConn struct {
	rw  io.ReadWriteCloser
	r   *bufio.Reader
	wmu sync.Mutex
}

func newIPCConn(rw io.ReadWriteCloser) *ipcConn {
	return &ipcConn{rw: rw, r: bufio.NewReaderSize(rw, 64<<10)}
}

func (c *ipcConn) send(m ipcMsg) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, err = c.rw.Write(append(b, '\n'))
	return err
}

func (c *ipcConn) recv() (ipcMsg, error) {
	var m ipcMsg
	line, err := c.r.ReadBytes('\n')
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(line, &m)
}

func (c *ipcConn) Close() error { return c.rw.Close() }

// ---------------------------------------------------------------------------
// Hub: the service side of session helpers.
// ---------------------------------------------------------------------------

var errNoSession = errors.New("nobody is signed in to Windows on this PC yet")

type helperLink struct {
	conn    *ipcConn
	session uint32
	user    string
	mu      sync.Mutex
	waiting map[uint64]chan ipcMsg
	dead    chan struct{}
}

// Hub tracks connected session helpers and routes calls to the one in the
// active console session.
type Hub struct {
	mu      sync.Mutex
	links   []*helperLink
	seq     atomic.Uint64
	active  func() uint32 // active console session id
	changed func()        // called when helpers come or go
}

func newHub(active func() uint32) *Hub {
	if active == nil {
		active = func() uint32 { return 0 }
	}
	return &Hub{active: active}
}

// Attach serves a helper connection until it closes. hello is the helper's
// first message.
func (h *Hub) Attach(conn *ipcConn, hello ipcMsg) {
	l := &helperLink{conn: conn, session: hello.Session, user: hello.User, waiting: map[uint64]chan ipcMsg{}, dead: make(chan struct{})}
	h.mu.Lock()
	// One helper per session: a reconnecting helper replaces its old link.
	for i := 0; i < len(h.links); i++ {
		if h.links[i].session == l.session {
			h.links[i].conn.Close()
			h.links = append(h.links[:i], h.links[i+1:]...)
			i--
		}
	}
	h.links = append(h.links, l)
	h.mu.Unlock()
	log.Printf("session helper connected (session %d, %s)", l.session, l.user)
	h.notify()

	defer func() {
		close(l.dead)
		conn.Close()
		h.mu.Lock()
		for i, x := range h.links {
			if x == l {
				h.links = append(h.links[:i], h.links[i+1:]...)
				break
			}
		}
		h.mu.Unlock()
		log.Printf("session helper disconnected (session %d)", l.session)
		h.notify()
	}()
	for {
		m, err := conn.recv()
		if err != nil {
			return
		}
		l.mu.Lock()
		ch := l.waiting[m.ID]
		delete(l.waiting, m.ID)
		l.mu.Unlock()
		if ch != nil {
			ch <- m
		}
	}
}

func (h *Hub) notify() {
	if h.changed != nil {
		h.changed()
	}
}

func (h *Hub) pick() *helperLink {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.links) == 0 {
		return nil
	}
	want := h.active()
	for i := len(h.links) - 1; i >= 0; i-- {
		if h.links[i].session == want {
			return h.links[i]
		}
	}
	return h.links[len(h.links)-1]
}

// SignedIn reports whether a user session is available, and whose.
func (h *Hub) SignedIn() (bool, string) {
	if l := h.pick(); l != nil {
		return true, l.user
	}
	return false, ""
}

// Call runs one command in the user's session.
func (h *Hub) Call(ctx context.Context, typ string, params any) (ipcMsg, error) {
	l := h.pick()
	if l == nil {
		return ipcMsg{}, errNoSession
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return ipcMsg{}, err
	}
	id := h.seq.Add(1)
	ch := make(chan ipcMsg, 1)
	l.mu.Lock()
	l.waiting[id] = ch
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		delete(l.waiting, id)
		l.mu.Unlock()
	}()
	if err := l.conn.send(ipcMsg{ID: id, Type: typ, Params: raw}); err != nil {
		return ipcMsg{}, fmt.Errorf("session helper: %w", err)
	}
	select {
	case m := <-ch:
		if !m.OK {
			return m, errors.New(m.Error)
		}
		return m, nil
	case <-l.dead:
		return ipcMsg{}, errors.New("the session helper went away")
	case <-ctx.Done():
		return ipcMsg{}, errors.New("the PC took too long to respond")
	}
}

// ---------------------------------------------------------------------------
// Helper side: carry out requests on the local desktop.
// ---------------------------------------------------------------------------

type helperParams struct {
	Action  string `json:"action"`
	Level   int    `json:"level"`
	Key     string `json:"key"`
	Text    string `json:"text"`
	URL     string `json:"url"`
	App     App    `json:"app"`
	Enabled bool   `json:"enabled"`
}

// serveHelper answers the service's requests until the connection closes.
// Requests run one at a time in order, except slow ones, so presses stay in
// the order they were made.
func serveHelper(conn *ipcConn, plat Platform) error {
	for {
		m, err := conn.recv()
		if err != nil {
			return err
		}
		if m.Type == "screenshot" || m.Type == "open_app" || m.Type == "open_url" {
			go func(m ipcMsg) { _ = conn.send(runHelperRequest(plat, m)) }(m)
			continue
		}
		_ = conn.send(runHelperRequest(plat, m))
	}
}

func runHelperRequest(plat Platform, m ipcMsg) (reply ipcMsg) {
	reply.ID = m.ID
	defer func() {
		if r := recover(); r != nil {
			reply.OK, reply.Error = false, fmt.Sprintf("internal error: %v", r)
		}
	}()
	var p helperParams
	_ = json.Unmarshal(m.Params, &p)
	var err error
	switch m.Type {
	case "lock":
		err = plat.Lock()
	case "sign_out":
		err = plat.SignOut()
	case "volume":
		err = plat.Volume(p.Action, p.Level)
	case "media":
		err = plat.Media(p.Key)
	case "keys":
		err = plat.Keys(p.Key)
	case "clipboard":
		err = plat.Clipboard(p.Text)
	case "open_app":
		err = plat.OpenApp(p.App)
	case "open_url":
		err = plat.OpenURL(p.URL)
	case "message":
		err = plat.Message(p.Text)
	case "screenshot":
		reply.Data, err = plat.Screenshot()
	case "wake_checks":
		err = plat.SetWakeChecks(p.Enabled)
	case "wake_status":
		reply.Result, _ = json.Marshal(plat.WakeChecksEnabled())
	default:
		err = fmt.Errorf("unknown request %q", m.Type)
	}
	reply.OK = err == nil
	if err != nil {
		reply.Error = err.Error()
	}
	return reply
}

// ---------------------------------------------------------------------------
// splitPlatform: the service's Platform. Power runs here in the service, so
// it works at the lock screen; anything on the user's desktop goes through
// the session helper.
// ---------------------------------------------------------------------------

type splitPlatform struct {
	local Platform
	hub   *Hub
}

func (s *splitPlatform) call(typ string, params any, timeout time.Duration) (ipcMsg, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return s.hub.Call(ctx, typ, params)
}

func (s *splitPlatform) session(typ string, params any) error {
	_, err := s.call(typ, params, 10*time.Second)
	return err
}

func (s *splitPlatform) Shutdown(d int) error  { return s.local.Shutdown(d) }
func (s *splitPlatform) Restart(d int) error   { return s.local.Restart(d) }
func (s *splitPlatform) CancelShutdown() error { return s.local.CancelShutdown() }
func (s *splitPlatform) Sleep() error          { return s.local.Sleep() }
func (s *splitPlatform) Hibernate() error      { return s.local.Hibernate() }
func (s *splitPlatform) KeepAwake() func()     { return s.local.KeepAwake() }

func (s *splitPlatform) Lock() error {
	if ok, _ := s.hub.SignedIn(); !ok {
		return nil // at the sign-in screen: already locked
	}
	return s.session("lock", nil)
}
func (s *splitPlatform) SignOut() error { return s.session("sign_out", nil) }
func (s *splitPlatform) Volume(action string, level int) error {
	return s.session("volume", helperParams{Action: action, Level: level})
}
func (s *splitPlatform) Media(key string) error { return s.session("media", helperParams{Key: key}) }
func (s *splitPlatform) Keys(key string) error  { return s.session("keys", helperParams{Key: key}) }
func (s *splitPlatform) Clipboard(t string) error {
	return s.session("clipboard", helperParams{Text: t})
}
func (s *splitPlatform) OpenApp(app App) error  { return s.session("open_app", helperParams{App: app}) }
func (s *splitPlatform) OpenURL(u string) error { return s.session("open_url", helperParams{URL: u}) }
func (s *splitPlatform) Message(t string) error { return s.session("message", helperParams{Text: t}) }
func (s *splitPlatform) SetWakeChecks(on bool) error {
	return s.session("wake_checks", helperParams{Enabled: on})
}

func (s *splitPlatform) WakeChecksEnabled() bool {
	m, err := s.call("wake_status", nil, 3*time.Second)
	var on bool
	if err == nil {
		_ = json.Unmarshal(m.Result, &on)
	}
	return on
}

func (s *splitPlatform) Screenshot() ([]byte, error) {
	m, err := s.call("screenshot", nil, 20*time.Second)
	return m.Data, err
}

func (s *splitPlatform) Info() DeviceInfo {
	info := s.local.Info()
	signedIn, user := s.hub.SignedIn()
	info.SignedIn = &signedIn
	if user != "" {
		info.User = user
	}
	return info
}
