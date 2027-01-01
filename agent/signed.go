package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"time"
)

// maxNudgeAge bounds how old (or how far in the future, for PCs with a wrong
// clock) a signed nudge may be before the agent ignores its payload and
// fetches over RPC instead.
const maxNudgeAge = 90 * time.Second

type signedNudge struct {
	V      int    `json:"v"`
	ID     string `json:"id"`
	Type   string `json:"type"`
	Params string `json:"params"`
	TS     int64  `json:"ts"`
	Sig    string `json:"sig"`
}

// tokenKey is the HMAC key the database signs with: hex(sha256(token)).
func tokenKey(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return []byte(hex.EncodeToString(sum[:]))
}

func signNudge(key []byte, n signedNudge) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(n.ID + "|" + n.Type + "|" + n.Params + "|" + strconv.FormatInt(n.TS, 10)))
	return hex.EncodeToString(m.Sum(nil))
}

// verifyNudge returns the command carried by a nudge, if it is authentic and fresh.
func verifyNudge(key []byte, raw json.RawMessage, now time.Time) (Command, bool) {
	var n signedNudge
	if json.Unmarshal(raw, &n) != nil || n.V != 1 || n.ID == "" || n.Sig == "" {
		return Command{}, false
	}
	got, err := hex.DecodeString(n.Sig)
	if err != nil {
		return Command{}, false
	}
	want, _ := hex.DecodeString(signNudge(key, n))
	if !hmac.Equal(got, want) {
		return Command{}, false
	}
	at := time.UnixMilli(n.TS)
	if d := now.Sub(at); d > maxNudgeAge || d < -maxNudgeAge {
		return Command{}, false
	}
	return Command{ID: n.ID, Type: n.Type, Params: json.RawMessage(n.Params), CreatedAt: at}, true
}
