// Command mypc-agent runs on a PC and carries out the commands its owner sends
// from the MyPC web app. It keeps one outbound connection to Supabase, so it
// works behind any home router with no port forwarding.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
)

// Set at build time with -ldflags "-X main.supabaseURL=... -X main.supabaseKey=... -X main.siteURL=... -X main.version=...".
// They are public values (the publishable key is meant to ship in clients).
var (
	supabaseURL = ""
	supabaseKey = ""
	siteURL     = ""
	version     = "dev"
)

func main() {
	var (
		background = flag.Bool("background", false, "run as the background agent (used by autostart)")
		wakePing   = flag.Bool("wake-ping", false, "keep the PC awake briefly so the agent can pick up commands (used by the wake-check task)")
		uninstall  = flag.Bool("uninstall", false, "unpair this PC and remove the agent")
		foreground = flag.Bool("foreground", false, "run the agent in this terminal without installing (for development)")
		code       = flag.String("code", "", "pairing code (skips the prompt)")
	)
	flag.Parse()

	// Inside a Microsoft Store (MSIX) package, Windows owns installing,
	// starting at sign-in and uninstalling; the agent just runs.
	store := isPackaged()

	paths, err := defaultPaths()
	if err != nil {
		fatal(err)
	}
	closeLog := setupLog(paths)
	defer closeLog()

	switch {
	case *uninstall:
		cfg, _ := loadConfig(paths)
		if err := uninstallAgent(paths, cfg); err != nil {
			fatal(err)
		}
		say("MyPC agent removed from this PC.")
		return
	case *wakePing:
		runWakePing(paths)
		return
	}

	cfg, err := loadConfig(paths)
	if errors.Is(err, os.ErrNotExist) {
		if *background {
			log.Print("not paired; exiting")
			return
		}
		c := *code
		if c == "" {
			if self, err := os.Executable(); err == nil {
				c = codeFromFilename(self)
			}
		}
		cfg, err = pairInteractive(paths, c)
		if err != nil {
			fatal(err)
		}
		if !*foreground && !store {
			if err := installAndLaunch(paths); err != nil {
				fatal(err)
			}
			return
		}
	} else if err != nil {
		fatal(err)
	}
	if cfg.SiteURL == "" && siteURL != "" {
		// Paired with a build that had no site URL; a newer build fills it in.
		cfg.SiteURL = strings.TrimRight(siteURL, "/")
		_ = saveConfig(paths, cfg)
	}

	if store && !*background && !*foreground && agentRunning() {
		// Opened from the Start menu while already running: show the dashboard.
		openDashboard(cfg)
		return
	}
	if !store && !*background && !*foreground {
		// Opened again after setup (or a newer download): install this copy if
		// it is newer and make sure the background agent is running.
		if err := installAndLaunch(paths); err != nil {
			fatal(err)
		}
		say("MyPC is set up on this PC and running in the background.")
		return
	}

	release, ok := singleInstance()
	if !ok {
		log.Print("another agent is already running")
		return
	}
	defer release()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a := newAgent(cfg, paths, newPlatform(paths))
	if err := a.run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		if errors.Is(err, errRemoved) {
			log.Print("this device was removed from its account; uninstalling")
			_ = uninstallAgent(paths, cfg)
			return
		}
		fatal(err)
	}
}

func normalizeCode(s string) string {
	s = strings.ToUpper(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

func fatal(err error) {
	log.Print("fatal: ", err)
	say("MyPC: " + err.Error())
	os.Exit(1)
}
