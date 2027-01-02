package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"sync"
	"time"
)

const (
	heartbeatEvery = 15 * time.Second
	// Presses (keys, media, volume…) that waited longer than this while the
	// PC was offline are dropped instead of firing late. Power commands keep
	// the server's 15-minute window.
	interactiveTTL = 60 * time.Second
	// Safety net in case a realtime nudge is lost.
	pollEvery = 60 * time.Second
	// Shutdown/restart "now" still waits this long so the result reaches the server.
	powerGraceSec = 3
)

type agent struct {
	cfg   Config
	paths Paths
	plat  Platform
	api   *API
	apps  []App
	nudge chan struct{}
	// direct carries verified commands straight from realtime nudges.
	direct chan Command
	key    []byte
	// seen stops a command running twice (nudge and poll can both deliver it).
	seen map[string]time.Time
	// wg tracks results still being reported.
	wg        sync.WaitGroup
	rt        *Realtime
	lastCrash string
	announced bool
	onOnline  func()        // called after the first successful heartbeat
	hbNow     chan struct{} // asks the main loop for an immediate heartbeat
	// upload is swappable for tests.
	upload func(ctx context.Context, siteURL, token, commandID string, jpeg []byte) error
}

func newAgent(cfg Config, paths Paths, plat Platform) *agent {
	return &agent{
		cfg:    cfg,
		paths:  paths,
		plat:   plat,
		api:    newAPI(cfg.SupabaseURL, cfg.SupabaseKey),
		apps:   loadApps(paths, builtinApps()),
		nudge:  make(chan struct{}, 1),
		direct: make(chan Command, 32),
		key:    tokenKey(cfg.Token),
		seen:   map[string]time.Time{},
		upload: UploadScreenshot,
		hbNow:  make(chan struct{}, 1),
	}
}

// heartbeatSoon asks for a heartbeat now (for example when a user signs in),
// so the dashboard updates without waiting for the next tick.
func (a *agent) heartbeatSoon() {
	select {
	case a.hbNow <- struct{}{}:
	default:
	}
}

// takeCrashReport loads (once) what the supervisor saved about the last
// worker crash, to report with heartbeats.
func (a *agent) takeCrashReport() {
	if a.paths.LastCrash == "" {
		return
	}
	if b, err := os.ReadFile(a.paths.LastCrash); err == nil {
		a.lastCrash = string(b)
		_ = os.Remove(a.paths.LastCrash)
	}
}

// alive tells the supervisor the main loop is still turning.
func (a *agent) alive() {
	if a.paths.Alive == "" {
		return
	}
	now := time.Now()
	if os.Chtimes(a.paths.Alive, now, now) != nil {
		_ = os.WriteFile(a.paths.Alive, nil, 0o600)
	}
}

// poke asks the main loop to fetch commands. Bursts collapse into one fetch.
func (a *agent) poke() {
	select {
	case a.nudge <- struct{}{}:
	default:
	}
}

// onNudge runs a signed command immediately, or falls back to fetching.
func (a *agent) onNudge(payload json.RawMessage) {
	if c, ok := verifyNudge(a.key, payload, serverNow()); ok {
		select {
		case a.direct <- c:
			return
		default:
		}
	}
	a.poke()
}

func (a *agent) host() HostReport {
	info := a.plat.Info()
	info.Apps = appInfos(a.apps)
	info.WakeChecks = a.plat.WakeChecksEnabled()
	info.LastCrash = a.lastCrash
	return HostReport{Platform: runtime.GOOS, Hostname: hostname(), AgentVersion: version, Info: info}
}

func (a *agent) heartbeat(ctx context.Context, state string) error {
	h := a.host()
	res, err := a.api.Heartbeat(ctx, a.cfg.Token, state, &h)
	if err != nil {
		return err
	}
	if res.DeviceName != "" && res.DeviceName != a.cfg.DeviceName {
		a.cfg.DeviceName = res.DeviceName
		_ = saveConfig(a.paths, a.cfg)
	}
	if a.onOnline != nil {
		a.onOnline()
	}
	if !a.announced && a.paths.Online != "" {
		// Setup waits for this file: proof the background agent is connected.
		a.announced = os.WriteFile(a.paths.Online, []byte(a.cfg.DeviceID), 0o600) == nil
	}
	return nil
}

func (a *agent) run(ctx context.Context) error {
	log.Printf("agent %s starting as %q", version, a.cfg.DeviceName)
	a.takeCrashReport()
	a.alive()
	if err := a.heartbeat(ctx, "online"); errors.Is(err, errRemoved) {
		return err
	} else if err != nil {
		log.Printf("first heartbeat failed (will retry): %v", err)
	}

	rt, err := newRealtime(a.cfg.SupabaseURL, a.cfg.SupabaseKey, a.cfg.Topic)
	if err != nil {
		return err
	}
	rt.OnConnect = a.poke
	rt.OnNudge = a.onNudge
	go rt.Run(ctx)
	a.rt = rt

	hb := time.NewTicker(heartbeatEvery)
	poll := time.NewTicker(pollEvery)
	clock := time.NewTicker(10 * time.Second)
	defer hb.Stop()
	defer poll.Stop()
	defer clock.Stop()
	lastWall := time.Now().Round(0)
	a.poke()

	for {
		select {
		case <-ctx.Done():
			shutdownCtx, c := context.WithTimeout(context.Background(), 3*time.Second)
			_ = a.heartbeatState(shutdownCtx, "off")
			c()
			a.wg.Wait()
			return ctx.Err()
		case cmd := <-a.direct:
			release := a.plat.KeepAwake()
			a.runOnce(ctx, cmd)
			release()
		case <-a.nudge:
			if err := a.fetchAndRun(ctx); errors.Is(err, errRemoved) {
				return err
			}
		case <-poll.C:
			a.poke()
		case <-a.hbNow:
			if err := a.heartbeat(ctx, "online"); errors.Is(err, errRemoved) {
				return err
			}
		case <-hb.C:
			if err := a.heartbeat(ctx, "online"); errors.Is(err, errRemoved) {
				return err
			} else if err != nil {
				log.Printf("heartbeat: %v", err)
			}
		case <-clock.C:
			a.alive()
			// Wall-clock jumps mean the PC was asleep: report in and catch up at once.
			now := time.Now().Round(0)
			if now.Sub(lastWall) > 40*time.Second {
				log.Printf("resumed after %s", now.Sub(lastWall).Round(time.Second))
				rt.Reconnect() // the old socket died while asleep
				_ = a.heartbeat(ctx, "online")
				a.poke()
			}
			lastWall = now
		}
	}
}

func (a *agent) heartbeatState(ctx context.Context, state string) error {
	_, err := a.api.Heartbeat(ctx, a.cfg.Token, state, nil)
	return err
}

func (a *agent) fetchAndRun(ctx context.Context) error {
	release := a.plat.KeepAwake()
	defer release()

	cmds, err := a.api.Pending(ctx, a.cfg.Token)
	if err != nil {
		if !errors.Is(err, errRemoved) {
			log.Printf("fetch commands: %v", err)
		}
		return err
	}
	for _, c := range cmds {
		a.runOnce(ctx, c)
	}
	return nil
}

func (a *agent) runOnce(ctx context.Context, c Command) {
	now := time.Now()
	if _, dup := a.seen[c.ID]; dup {
		return
	}
	if len(a.seen) > 500 {
		for id, at := range a.seen {
			if now.Sub(at) > time.Hour {
				delete(a.seen, id)
			}
		}
	}
	a.seen[c.ID] = now
	a.execute(ctx, c)
}

// report sends a result without blocking the next command.
func (a *agent) report(c Command, ok bool, result any, err error) {
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		a.complete(ctx, c, ok, result, err)
	}()
}

func (a *agent) complete(ctx context.Context, c Command, ok bool, result any, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if e := a.api.Complete(ctx, a.cfg.Token, c.ID, ok, result, msg); e != nil {
		log.Printf("report %s %s: %v", c.Type, c.ID, e)
	}
}

func (a *agent) execute(ctx context.Context, c Command) {
	log.Printf("command %s %s %s", c.ID, c.Type, string(c.Params))
	p, err := parseCommand(c)
	if err != nil {
		a.report(c, false, nil, err)
		return
	}
	if !c.CreatedAt.IsZero() && !isPowerType(p.Type) && serverNow().Sub(c.CreatedAt) > interactiveTTL {
		a.report(c, false, nil, errors.New("dropped: sent while the PC was offline"))
		return
	}
	if slowCommand(p.Type) {
		// Screenshots and opening things can take a second or more; keys and
		// volume presses queued behind them shouldn't wait.
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			a.safeExecute(ctx, c, p)
		}()
		return
	}
	a.safeExecute(ctx, c, p)
}

func isPowerType(t string) bool {
	switch t {
	case "shutdown", "restart", "cancel_shutdown", "sleep", "hibernate", "sign_out", "lock", "wake_checks":
		return true
	}
	return false
}

func slowCommand(t string) bool {
	return t == "screenshot" || t == "open_app" || t == "open_url"
}

// safeExecute runs one command; a panic fails that command, nothing more.
func (a *agent) safeExecute(ctx context.Context, c Command, p parsed) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("command %s panicked: %v", c.ID, r)
			a.report(c, false, nil, fmt.Errorf("internal error: %v", r))
		}
	}()
	var err error

	// Commands that take the PC offline report success first: afterwards
	// there is nobody left to report.
	if state, ok := isPowerTransition(p); ok {
		switch p.Type {
		case "shutdown":
			err = a.plat.Shutdown(powerGraceSec)
		case "restart":
			err = a.plat.Restart(powerGraceSec)
		}
		if err != nil {
			a.complete(ctx, c, false, nil, err)
			return
		}
		a.complete(ctx, c, true, nil, nil)
		_ = a.heartbeatState(ctx, state)
		switch p.Type {
		case "sleep":
			err = a.plat.Sleep()
		case "hibernate":
			err = a.plat.Hibernate()
		case "sign_out":
			err = a.plat.SignOut()
		}
		if err != nil {
			log.Printf("%s failed after reporting: %v", p.Type, err)
			_ = a.heartbeat(ctx, "online")
		}
		return
	}

	var result any
	switch p.Type {
	case "ping":
		result = map[string]any{"pong": true, "version": version}
	case "shutdown":
		err = a.plat.Shutdown(p.Delay)
		result = map[string]any{"delay": p.Delay}
	case "restart":
		err = a.plat.Restart(p.Delay)
		result = map[string]any{"delay": p.Delay}
	case "cancel_shutdown":
		err = a.plat.CancelShutdown()
	case "lock":
		err = a.plat.Lock()
	case "volume":
		err = a.plat.Volume(p.Action, p.Level)
	case "media":
		err = a.plat.Media(p.Key)
	case "open_app":
		app, found := a.findApp(p.AppID)
		if !found {
			err = errors.New("that app is not on this PC's list")
		} else {
			err = a.plat.OpenApp(app)
		}
	case "open_url":
		err = a.plat.OpenURL(p.URL)
	case "message":
		err = a.plat.Message(p.Text)
	case "keys":
		err = a.plat.Keys(p.Key)
	case "clipboard":
		err = a.plat.Clipboard(p.Text)
	case "wake_checks":
		err = a.plat.SetWakeChecks(p.Enabled)
		if err == nil {
			_ = a.heartbeat(ctx, "online")
		}
	case "screenshot":
		var jpeg []byte
		jpeg, err = a.plat.Screenshot()
		if err == nil {
			// The web app stores the image and marks the command done.
			if err = a.upload(ctx, a.cfg.SiteURL, a.cfg.Token, c.ID, jpeg); err == nil {
				return
			}
		}
	}
	a.report(c, err == nil, result, err)
}

func (a *agent) findApp(id string) (App, bool) {
	for _, app := range a.apps {
		if app.ID == id {
			return app, true
		}
	}
	return App{}, false
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

func describeHost() HostReport {
	return HostReport{Platform: runtime.GOOS, Hostname: hostname(), AgentVersion: version}
}
