//go:build !windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const binaryName = "mypc-agent"

var errUnsupported = errors.New("not supported on this operating system yet")

// stubPlatform lets the agent run on Linux/macOS for development: it connects,
// reports, and answers ping, but does not touch the machine.
type stubPlatform struct{ wake bool }

func newPlatform(Paths) Platform { return &stubPlatform{} }

func (s *stubPlatform) Shutdown(int) error          { return errUnsupported }
func (s *stubPlatform) Restart(int) error           { return errUnsupported }
func (s *stubPlatform) CancelShutdown() error       { return errUnsupported }
func (s *stubPlatform) Sleep() error                { return errUnsupported }
func (s *stubPlatform) Hibernate() error            { return errUnsupported }
func (s *stubPlatform) Lock() error                 { return errUnsupported }
func (s *stubPlatform) SignOut() error              { return errUnsupported }
func (s *stubPlatform) Volume(string, int) error    { return errUnsupported }
func (s *stubPlatform) Media(string) error          { return errUnsupported }
func (s *stubPlatform) OpenApp(App) error           { return errUnsupported }
func (s *stubPlatform) OpenURL(string) error        { return errUnsupported }
func (s *stubPlatform) Screenshot() ([]byte, error) { return nil, errUnsupported }
func (s *stubPlatform) Message(t string) error      { fmt.Println("message:", t); return nil }
func (s *stubPlatform) Keys(string) error           { return errUnsupported }
func (s *stubPlatform) Clipboard(string) error      { return errUnsupported }
func (s *stubPlatform) SetWakeChecks(on bool) error { s.wake = on; return nil }
func (s *stubPlatform) WakeChecksEnabled() bool     { return s.wake }
func (s *stubPlatform) KeepAwake() func()           { return func() {} }
func (s *stubPlatform) Info() DeviceInfo {
	return DeviceInfo{OS: "dev stub", UptimeSec: int64(time.Since(startedAt).Seconds())}
}

var startedAt = time.Now()

func builtinApps() []App { return nil }

func defaultPaths() (Paths, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return Paths{}, err
	}
	return pathsIn(filepath.Join(dir, "mypc")), nil
}

func singleInstance() (func(), bool) { return func() {}, true }
func isPackaged() bool               { return false }
func agentRunning() bool             { return false }
func openDashboard(Config)           {}
func registerRestart()               {}
func showConnected(cfg Config)       { log.Printf("connected as %q", cfg.DeviceName) }
func runWakePing(Paths)              {}
func say(msg string)                 { fmt.Fprintln(os.Stderr, msg) }
func installAndLaunch(p Paths) error {
	say("Paired. Autostart is only automatic on Windows; run `mypc-agent --foreground` to start the agent here.")
	return nil
}

func uninstallAgent(p Paths, _ Config) error { return removeConfig(p) }
func removeInstall(p Paths) error            { return removeConfig(p) }

type console struct{ in *bufio.Reader }

func openConsole(string) *console   { return &console{in: bufio.NewReader(os.Stdin)} }
func (c *console) Println(s string) { fmt.Println(s) }
func (c *console) Prompt(s string) string {
	fmt.Print(s)
	line, _ := c.in.ReadString('\n')
	return strings.TrimSpace(line)
}
func (c *console) Pause()       {}
func (c *console) Close() error { return nil }
func stopOtherAgents(string)    {}
