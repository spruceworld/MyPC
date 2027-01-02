package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAPIKeyHeaders(t *testing.T) {
	for _, tc := range []struct {
		key        string
		wantBearer bool
	}{
		{"sb_publishable_abc", false},
		{"eyJhbGciOi.eyJyb2xlIjoiYW5vbiJ9.sig", true},
	} {
		req, _ := http.NewRequest("POST", "http://x", nil)
		setKeyHeaders(req, tc.key)
		if req.Header.Get("apikey") != tc.key || (req.Header.Get("Authorization") != "") != tc.wantBearer {
			t.Errorf("%s: headers %v", tc.key, req.Header)
		}
	}
}

func TestAPIErrors(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(400)
		_, _ = w.Write([]byte(`{"code":"22023","message":"invalid or expired pairing code"}`))
	}))
	defer ts.Close()
	_, err := newAPI(ts.URL, "k").Pair(context.Background(), "ABCD2345", describeHost())
	var e *apiError
	if !errors.As(err, &e) || e.Code != "22023" {
		t.Fatalf("got %v", err)
	}
	if friendlyError(err) == "" || errors.Is(err, errRemoved) {
		t.Fatal("pairing errors must not look like removal")
	}
}

func TestFetchServerConfig(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agent/config" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"supabase_url":"https://abc.supabase.co/","supabase_key":"sb_publishable_x"}`))
	}))
	defer srv.Close()
	u, k, err := fetchServerConfig(srv.URL)
	if err != nil || u != "https://abc.supabase.co" || k != "sb_publishable_x" {
		t.Fatalf("got %q %q %v", u, k, err)
	}
	if _, _, err := fetchServerConfig(srv.URL + "/nope"); err == nil {
		t.Fatal("expected an error for a missing endpoint")
	}
}
