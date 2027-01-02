package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// Config is written once at pairing time. The token is a secret: the file is
// only readable by the current user.
type Config struct {
	SupabaseURL string `json:"supabase_url"`
	SupabaseKey string `json:"supabase_key"`
	SiteURL     string `json:"site_url"`
	DeviceID    string `json:"device_id"`
	DeviceName  string `json:"device_name"`
	Token       string `json:"token"`
	Topic       string `json:"topic"`
}

type Paths struct {
	Dir       string // data folder
	Config    string
	Log       string
	Apps      string // optional user list of extra apps
	Alive     string // touched by the worker's main loop; the supervisor watches it
	Crash     string // the worker's crash output
	LastCrash string // the last crash, reported with the next heartbeat
	Online    string // written after the first successful heartbeat
	Binary    string // where the installed agent lives
}

func pathsIn(dir string) Paths {
	return Paths{
		Dir:       dir,
		Config:    filepath.Join(dir, "config.json"),
		Log:       filepath.Join(dir, "agent.log"),
		Apps:      filepath.Join(dir, "apps.json"),
		Alive:     filepath.Join(dir, "alive"),
		Crash:     filepath.Join(dir, "crash.log"),
		LastCrash: filepath.Join(dir, "last_crash.txt"),
		Online:    filepath.Join(dir, "online"),
		Binary:    filepath.Join(dir, binaryName),
	}
}

func loadConfig(p Paths) (Config, error) {
	var c Config
	b, err := os.ReadFile(p.Config)
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("read %s: %w", p.Config, err)
	}
	if c.Token == "" || c.SupabaseURL == "" {
		return c, fmt.Errorf("incomplete config in %s: %w", p.Config, os.ErrNotExist)
	}
	return c, nil
}

func saveConfig(p Paths, c Config) error {
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	tmp := p.Config + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, p.Config)
}

func removeConfig(p Paths) error {
	err := os.Remove(p.Config)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// setupLog writes to agent.log (and stderr), starting fresh past 1 MB.
func setupLog(p Paths) func() {
	if err := os.MkdirAll(p.Dir, 0o700); err != nil {
		return func() {}
	}
	if st, err := os.Stat(p.Log); err == nil && st.Size() > 1<<20 {
		_ = os.Rename(p.Log, p.Log+".old")
	}
	f, err := os.OpenFile(p.Log, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return func() {}
	}
	log.SetOutput(io.MultiWriter(f, os.Stderr))
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("mypc ")
	return func() { _ = f.Close() }
}
