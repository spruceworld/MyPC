package main

import (
	"encoding/json"
	"testing"
	"time"
)

func makeNudge(key []byte, n signedNudge) json.RawMessage {
	n.Sig = signNudge(key, n)
	b, _ := json.Marshal(n)
	return b
}

func TestVerifyNudge(t *testing.T) {
	key := tokenKey("device-token")
	now := time.Now()
	base := signedNudge{V: 1, ID: "c1", Type: "volume", Params: `{"level": 40, "action": "set"}`, TS: now.UnixMilli()}

	c, ok := verifyNudge(key, makeNudge(key, base), now)
	if !ok || c.ID != "c1" || c.Type != "volume" || string(c.Params) != base.Params {
		t.Fatalf("valid nudge rejected: %+v %v", c, ok)
	}

	// Tampered type, wrong key, stale, empty.
	tampered := makeNudge(key, base)
	var m map[string]any
	_ = json.Unmarshal(tampered, &m)
	m["type"] = "shutdown"
	tb, _ := json.Marshal(m)
	if _, ok := verifyNudge(key, tb, now); ok {
		t.Fatal("tampered nudge accepted")
	}
	if _, ok := verifyNudge(tokenKey("other"), makeNudge(key, base), now); ok {
		t.Fatal("nudge with wrong key accepted")
	}
	old := base
	old.TS = now.Add(-5 * time.Minute).UnixMilli()
	if _, ok := verifyNudge(key, makeNudge(key, old), now); ok {
		t.Fatal("stale nudge accepted")
	}
	if _, ok := verifyNudge(key, json.RawMessage(`{}`), now); ok {
		t.Fatal("empty nudge accepted")
	}
}

// Must match what Postgres computes in private_nudge_device():
// encode(hmac(id|type|params|ts, encode(digest(token,'sha256'),'hex'), 'sha256'), 'hex')
func TestSignatureMatchesPostgres(t *testing.T) {
	// Computed with: select encode(extensions.hmac('c1|lock|{}|1700000000000',
	//   encode(extensions.digest('tok','sha256'),'hex'), 'sha256'), 'hex');
	const want = "ceb7f515899aa5c6e1caa5feebe12719d59c0ddaab96c71fd3d0e99f0bf02647"
	got := signNudge(tokenKey("tok"), signedNudge{ID: "c1", Type: "lock", Params: "{}", TS: 1700000000000})
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
