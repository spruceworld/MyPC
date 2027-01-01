package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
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

// The website names each download MyPC-Setup-<code>.exe so setup can pair
// without typing. Browsers may add " (1)" and the like; that's fine.
var setupName = regexp.MustCompile(`(?i)mypc[-_ ]?setup[-_ ]([a-z0-9]{4})-?([a-z0-9]{4})\b`)

func codeFromFilename(path string) string {
	m := setupName.FindStringSubmatch(filepath.Base(path))
	if m == nil {
		return ""
	}
	return strings.ToUpper(m[1] + m[2])
}
