package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"
)

// errRemoved means the server no longer knows this device's token: the owner
// removed it from the dashboard. The agent uninstalls itself when it sees this.
var errRemoved = errors.New("device removed")

// API talks to the agent_* Postgres functions through Supabase's REST endpoint.
type API struct {
	base string
	key  string
	http *http.Client
}

func newAPI(supabaseURL, key string) *API {
	return &API{
		base: strings.TrimRight(supabaseURL, "/"),
		key:  key,
		http: &http.Client{Timeout: 20 * time.Second, Transport: warmTransport},
	}
}

type apiError struct {
	Status  int
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("server returned %d", e.Status)
}

func (a *API) rpc(ctx context.Context, fn string, args any, out any) error {
	body, err := json.Marshal(args)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/rest/v1/rpc/"+fn, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	setKeyHeaders(req, a.key)

	res, err := a.http.Do(req)
	if err == nil {
		noteServerTime(res.Header.Get("Date"))
	}
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		e := &apiError{Status: res.StatusCode}
		_ = json.Unmarshal(data, e)
		if e.Code == "28P01" {
			return errRemoved
		}
		return e
	}
	if out == nil || len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// setKeyHeaders authenticates as the public (anon) role. New-style keys
// (sb_publishable_...) go only in apikey; legacy JWT keys also as a bearer.
func setKeyHeaders(req *http.Request, key string) {
	req.Header.Set("apikey", key)
	if strings.Count(key, ".") == 2 {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

type PairResult struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Token      string `json:"token"`
	Topic      string `json:"topic"`
}

func (a *API) Pair(ctx context.Context, code string, host HostReport) (PairResult, error) {
	var rows []PairResult
	if err := a.rpc(ctx, "agent_pair", map[string]any{"p_code": code, "p_info": host}, &rows); err != nil {
		return PairResult{}, err
	}
	if len(rows) == 0 {
		return PairResult{}, errors.New("empty pairing response")
	}
	return rows[0], nil
}

type HeartbeatResult struct {
	DeviceID   string `json:"device_id"`
	DeviceName string `json:"device_name"`
	Topic      string `json:"topic"`
}

func (a *API) Heartbeat(ctx context.Context, token, state string, host *HostReport) (HeartbeatResult, error) {
	args := map[string]any{"p_token": token, "p_state": state}
	if host != nil {
		args["p_info"] = host
	}
	var rows []HeartbeatResult
	if err := a.rpc(ctx, "agent_heartbeat", args, &rows); err != nil {
		return HeartbeatResult{}, err
	}
	if len(rows) == 0 {
		return HeartbeatResult{}, errRemoved
	}
	return rows[0], nil
}

type Command struct {
	ID        string          `json:"id"`
	Type      string          `json:"type"`
	Params    json.RawMessage `json:"params"`
	CreatedAt time.Time       `json:"created_at"`
}

func (a *API) Pending(ctx context.Context, token string) ([]Command, error) {
	var cmds []Command
	err := a.rpc(ctx, "agent_pending", map[string]any{"p_token": token}, &cmds)
	return cmds, err
}

func (a *API) Complete(ctx context.Context, token, id string, ok bool, result any, errText string) error {
	args := map[string]any{"p_token": token, "p_command_id": id, "p_ok": ok, "p_result": result}
	if errText != "" {
		args["p_error"] = errText
	}
	return a.rpc(ctx, "agent_complete", args, nil)
}

// UploadScreenshot posts a JPEG to the web app, which stores it and completes the command.
func UploadScreenshot(ctx context.Context, siteURL, token, commandID string, jpeg []byte) error {
	if siteURL == "" {
		return errors.New("no site URL configured for screenshot upload")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(siteURL, "/")+"/api/agent/screenshot", bytes.NewReader(jpeg))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Command-Id", commandID)
	req.Header.Set("Content-Type", "image/jpeg")
	res, err := (&http.Client{Timeout: 60 * time.Second, Transport: warmTransport}).Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&e)
		return fmt.Errorf("upload failed (%d): %s", res.StatusCode, e.Error)
	}
	return nil
}

func friendlyError(err error) string {
	var e *apiError
	if errors.As(err, &e) {
		if strings.Contains(e.Message, "pairing code") {
			return "That code is wrong or has expired. Get a new one on your phone and try again."
		}
		return "Server error: " + e.Error()
	}
	return "Can't reach the server. Check the internet connection and try again. (" + err.Error() + ")"
}

// warmTransport keeps one TLS connection to Supabase open between calls.
// Heartbeats every 15 s keep it in use, so results are reported without a
// fresh handshake.
var warmTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	ForceAttemptHTTP2:     true,
	MaxIdleConns:          8,
	MaxIdleConnsPerHost:   4,
	IdleConnTimeout:       5 * time.Minute,
	TLSHandshakeTimeout:   10 * time.Second,
	ResponseHeaderTimeout: 15 * time.Second,
}

// clockSkew is the server's clock minus this PC's, learned from response
// Date headers. PC clocks drift; command ages are judged on server time.
var clockSkew atomic.Int64

func noteServerTime(date string) {
	t, err := http.ParseTime(date)
	if err != nil {
		return
	}
	d := time.Until(t) // Date has 1 s resolution: ignore small differences
	if d > -3*time.Second && d < 3*time.Second {
		d = 0
	}
	clockSkew.Store(int64(d))
}

func serverNow() time.Time { return time.Now().Add(time.Duration(clockSkew.Load())) }
