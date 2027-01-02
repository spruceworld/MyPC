package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

// serverConfig returns the server settings baked into this build (or from the
// environment, for development).
func serverConfig() (Config, error) {
	cfg := Config{
		SupabaseURL: firstNonEmpty(os.Getenv("MYPC_SUPABASE_URL"), supabaseURL),
		SupabaseKey: firstNonEmpty(os.Getenv("MYPC_SUPABASE_KEY"), supabaseKey),
		SiteURL:     strings.TrimRight(firstNonEmpty(os.Getenv("MYPC_SITE_URL"), siteURL), "/"),
	}
	// The website says which server it uses, so moving the server (say, to a
	// nearer region) never needs a new agent build.
	if os.Getenv("MYPC_SUPABASE_URL") == "" && cfg.SiteURL != "" {
		if u, k, err := fetchServerConfig(cfg.SiteURL); err == nil {
			cfg.SupabaseURL, cfg.SupabaseKey = u, k
		} else {
			log.Printf("server settings from %s: %v (using built-in)", cfg.SiteURL, err)
		}
	}
	if cfg.SupabaseURL == "" || cfg.SupabaseKey == "" {
		return cfg, errors.New("this build has no server settings; set MYPC_SUPABASE_URL and MYPC_SUPABASE_KEY")
	}
	return cfg, nil
}

// redeem trades a pairing code for this device's identity and saves it.
func redeem(ctx context.Context, paths Paths, cfg Config, code string) (Config, error) {
	res, err := newAPI(cfg.SupabaseURL, cfg.SupabaseKey).Pair(ctx, code, describeHost())
	if err != nil {
		return cfg, err
	}
	cfg.DeviceID, cfg.DeviceName, cfg.Token, cfg.Topic = res.DeviceID, res.DeviceName, res.Token, res.Topic
	return cfg, saveConfig(paths, cfg)
}

func fetchServerConfig(site string) (url, key string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site+"/api/agent/config", nil)
	if err != nil {
		return "", "", err
	}
	res, err := (&http.Client{Transport: warmTransport}).Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("status %d", res.StatusCode)
	}
	var v struct {
		SupabaseURL string `json:"supabase_url"`
		SupabaseKey string `json:"supabase_key"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&v); err != nil {
		return "", "", err
	}
	if !strings.HasPrefix(v.SupabaseURL, "https://") || v.SupabaseKey == "" {
		return "", "", errors.New("incomplete settings")
	}
	return strings.TrimRight(v.SupabaseURL, "/"), v.SupabaseKey, nil
}
