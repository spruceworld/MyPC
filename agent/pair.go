package main

import (
	"context"
	"errors"
	"os"
	"strings"
)

// serverConfig returns the server settings baked into this build (or from the
// environment, for development).
func serverConfig() (Config, error) {
	cfg := Config{
		SupabaseURL: firstNonEmpty(os.Getenv("MYPC_SUPABASE_URL"), supabaseURL),
		SupabaseKey: firstNonEmpty(os.Getenv("MYPC_SUPABASE_KEY"), supabaseKey),
		SiteURL:     strings.TrimRight(firstNonEmpty(os.Getenv("MYPC_SITE_URL"), siteURL), "/"),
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
