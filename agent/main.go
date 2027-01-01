// Command mypc-agent runs on a PC and carries out the commands its owner sends
// from the MyPC web app. It keeps one outbound connection to Supabase, so it
// works behind any home router with no port forwarding.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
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
		cfg, err = pairInteractive(paths, *code)
		if err != nil {
			fatal(err)
		}
		if !*foreground {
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

	if !*background && !*foreground {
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

// pairInteractive asks for the code shown on the website and redeems it.
func pairInteractive(paths Paths, code string) (Config, error) {
	cfg := Config{
		SupabaseURL: firstNonEmpty(os.Getenv("MYPC_SUPABASE_URL"), supabaseURL),
		SupabaseKey: firstNonEmpty(os.Getenv("MYPC_SUPABASE_KEY"), supabaseKey),
		SiteURL:     strings.TrimRight(firstNonEmpty(os.Getenv("MYPC_SITE_URL"), siteURL), "/"),
	}
	if cfg.SupabaseURL == "" || cfg.SupabaseKey == "" {
		return cfg, errors.New("this build has no server settings; set MYPC_SUPABASE_URL and MYPC_SUPABASE_KEY")
	}

	con := openConsole("MyPC: connect this PC")
	defer con.Close()
	con.Println("")
	con.Println("  MyPC: control this PC from your phone")
	con.Println("  ------------------------------------")
	con.Println("  1. On your phone, open MyPC and tap Add a PC.")
	con.Println("  2. Type the 8-character code it shows you.")
	con.Println("")

	api := newAPI(cfg.SupabaseURL, cfg.SupabaseKey)
	for attempt := 0; attempt < 5; attempt++ {
		c := code
		if c == "" || attempt > 0 {
			c = con.Prompt("  Pairing code: ")
		}
		c = normalizeCode(c)
		if len(c) != 8 {
			con.Println("  The code has 8 letters and numbers, like ABCD-2345.")
			continue
		}
		res, err := api.Pair(context.Background(), c, describeHost())
		if err != nil {
			con.Println("  " + friendlyError(err))
			continue
		}
		cfg.DeviceID, cfg.DeviceName, cfg.Token, cfg.Topic = res.DeviceID, res.DeviceName, res.Token, res.Topic
		if err := saveConfig(paths, cfg); err != nil {
			return cfg, err
		}
		con.Println("")
		con.Println(fmt.Sprintf("  Connected as \"%s\". You can close this window.", cfg.DeviceName))
		con.Println("  MyPC starts automatically when you sign in to Windows.")
		con.Pause()
		return cfg, nil
	}
	return cfg, errors.New("pairing cancelled")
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
