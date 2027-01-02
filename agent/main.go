// Command mypc-agent runs on a PC and carries out the commands its owner sends
// from the MyPC web app. It keeps one outbound connection to Supabase, so it
// works behind any home router with no port forwarding.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Set at build time with -ldflags "-X main.supabaseURL=... -X main.supabaseKey=... -X main.siteURL=... -X main.version=...".
// They are public values (the publishable key is meant to ship in clients).
var (
	supabaseURL = ""
	supabaseKey = ""
	siteURL     = ""
	version     = "dev"
)

// interactive is false for the background agent, which must never show a
// window of its own: problems go to the log and it keeps retrying.
var interactive = true

func main() {
	var (
		background = flag.Bool("background", false, "run as the background agent (used by autostart)")
		wakePing   = flag.Bool("wake-ping", false, "keep the PC awake briefly so the agent can pick up commands (used by the wake-check task)")
		uninstall  = flag.Bool("uninstall", false, "unpair this PC and remove the agent")
		quiet      = flag.Bool("quiet", false, "with --uninstall: show nothing (used by the uninstaller)")
		foreground = flag.Bool("foreground", false, "run the agent in this terminal without installing (for development)")
		code       = flag.String("code", "", "pairing code (skips the prompt)")
		worker     = flag.Bool("worker", false, "internal: the supervised agent process")
		stopAll    = flag.Bool("stop", false, "stop every running MyPC agent (used by the installer)")
		parent     = flag.Int("parent", 0, "internal: the supervisor's process id")
		asService  = flag.Bool("service", false, "internal: run as the Windows service")
		svcWorker  = flag.Bool("service-worker", false, "internal: the service's worker process")
		installSvc = flag.Bool("install-service", false, "install and start the MyPC service (run elevated by the installer)")
		removeSvc  = flag.Bool("uninstall-service", false, "stop and remove the MyPC service (run elevated by the uninstaller)")
		helper     = flag.Bool("helper", false, "run the session helper (started at sign-in)")
		statusFlag = flag.Bool("status", false, "print the service's status as JSON")
	)
	flag.Parse()

	switch {
	case *asService:
		runService()
		return
	case *installSvc:
		if err := installService(); err != nil {
			fmt.Fprintln(os.Stderr, "install service:", err)
			os.Exit(1)
		}
		return
	case *removeSvc:
		_ = uninstallService()
		return
	case *statusFlag:
		r, err := askService(ipcMsg{Op: "status"}, 5*time.Second, 5*time.Second)
		if err != nil {
			fmt.Println(`{"error":` + strconvQuote(err.Error()) + `}`)
			os.Exit(1)
		}
		b, _ := json.Marshal(r)
		fmt.Println(string(b))
		return
	case *helper:
		if p, err := defaultPaths(); err == nil {
			p.Log = filepath.Join(p.Dir, "helper.log")
			defer setupLog(p)()
		}
		interactive = false
		runHelper()
		return
	case *svcWorker && *worker:
		interactive = false
		runServiceWorkerProcess(*parent)
		return
	}
	interactive = !*background && !*wakePing && !*quiet && !*worker && !*stopAll
	if *stopAll {
		stopService()
		stopOtherAgents("")
		return
	}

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
		if interactive {
			say("MyPC was removed from this PC.")
		}
		return
	case *wakePing:
		runWakePing(paths)
		return
	}

	if (*background || *wakePing) && !*worker && !store && serviceInstalled() {
		log.Print("the MyPC service is installed; this per-user agent isn't needed")
		return
	}
	if !*background && !*foreground && !*worker && !store && serviceInstalled() {
		setupWithService()
		return
	}

	cfg, err := loadConfig(paths)
	if errors.Is(err, os.ErrNotExist) {
		if *background || *worker {
			log.Print("not paired; exiting")
			return
		}
		cfg, err = pairInteractive(paths, *code)
		if errors.Is(err, errSetupOpen) {
			return // the open window was brought to the front
		}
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

	if !*background && !*foreground && !*worker {
		// Opened again from the Start menu or a new download: make sure this
		// copy is the one installed and running, then say so.
		if store {
			if !agentRunning() {
				goto runAgent
			}
		} else if err := installAndLaunch(paths); err != nil {
			fatal(err)
		}
		showConnected(cfg)
		return
	}

runAgent:
	if *worker {
		watchParent(*parent)
		if f, err := os.Create(paths.Crash); err == nil {
			_ = debug.SetCrashOutput(f, debug.CrashOptions{}) // runtime crashes land here
		}
	} else {
		release, ok := singleInstance()
		if !ok {
			log.Print("another agent is already running")
			return
		}
		defer release()
		registerRestart()
		if !*foreground && supervised() {
			superviseAgent(paths)
			return
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Run forever. Anything other than being removed from the account, or
	// Windows ending the session, is logged and retried.
	for backoff := time.Second; ; backoff = min(backoff*2, 30*time.Second) {
		start := time.Now()
		err := runAgentOnce(ctx, cfg, paths)
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, errRemoved):
			log.Print("this device was removed from its account; uninstalling")
			_ = removeInstall(paths)
			if *worker {
				os.Exit(exitRemoved)
			}
			return
		}
		if time.Since(start) > 5*time.Minute {
			backoff = time.Second
		}
		log.Printf("agent stopped: %v (restarting in %s)", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
	}
}

// runAgentOnce runs the agent and turns a panic into an error, so one bad
// moment never ends the background process.
func runAgentOnce(ctx context.Context, cfg Config, paths Paths) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
		}
	}()
	return newAgent(cfg, paths, newPlatform(paths)).run(ctx)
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
	if interactive {
		say("MyPC: " + err.Error())
	}
	os.Exit(1)
}

func strconvQuote(s string) string { return strconv.Quote(s) }

// setupWithService is what opening MyPC does when the service is installed:
// make sure this session's helper runs, then pair or show "Connected".
func setupWithService() {
	ensureHelper()
	st, err := askService(ipcMsg{Op: "status"}, 20*time.Second, 5*time.Second)
	if err != nil {
		fatal(err)
	}
	if st.Paired {
		showConnected(Config{DeviceName: st.Name, SiteURL: strings.TrimRight(siteURL, "/")})
		return
	}
	if _, err := pairThroughService(""); err != nil && !errors.Is(err, errSetupOpen) {
		log.Printf("setup: %v", err)
	}
}

// runServiceWorkerProcess is the SYSTEM worker under the service's
// supervisor. It runs forever; an unpaired or removed PC waits to be paired.
func runServiceWorkerProcess(parent int) {
	paths := servicePaths()
	defer setupLog(paths)()
	watchParent(parent)
	if f, err := os.Create(paths.Crash); err == nil {
		_ = debug.SetCrashOutput(f, debug.CrashOptions{})
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	for backoff := time.Second; ; backoff = min(backoff*2, 30*time.Second) {
		start := time.Now()
		err := func() (err error) {
			defer func() {
				if r := recover(); r != nil {
					err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
				}
			}()
			return runServiceWorker(ctx, paths)
		}()
		switch {
		case ctx.Err() != nil:
			return
		case errors.Is(err, errRemoved):
			log.Print("this device was removed from its account; waiting to be paired again")
			_ = removeConfig(paths)
			os.Exit(exitRemoved)
		}
		if time.Since(start) > 5*time.Minute {
			backoff = time.Second
		}
		log.Printf("service worker stopped: %v (restarting in %s)", err, backoff)
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
	}
}
