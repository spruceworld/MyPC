//go:build windows

package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	runKeyPath   = `Software\Microsoft\Windows\CurrentVersion\Run`
	runValueName = "MyPC"
	mutexName    = `Local\MyPCAgent`

	detachedProcess       = 0x00000008
	createNewProcessGroup = 0x00000200
)

func defaultPaths() (Paths, error) {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		return Paths{}, errors.New("LOCALAPPDATA is not set")
	}
	return pathsIn(filepath.Join(dir, "MyPC")), nil
}

// singleInstance holds a named mutex for the lifetime of the background agent.
func singleInstance() (func(), bool) {
	name, _ := windows.UTF16PtrFromString(mutexName)
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			windows.CloseHandle(h)
		}
		return func() {}, false
	}
	if err != nil {
		log.Printf("mutex: %v", err)
		return func() {}, true
	}
	return func() { windows.CloseHandle(h) }, true
}

func agentRunning() bool {
	name, _ := windows.UTF16PtrFromString(mutexName)
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

func samePath(a, b string) bool {
	ea, _ := filepath.EvalSymlinks(a)
	eb, _ := filepath.EvalSymlinks(b)
	return strings.EqualFold(filepath.Clean(ea), filepath.Clean(eb))
}

// installAndLaunch copies this executable to %LOCALAPPDATA%\MyPC\MyPC.exe,
// starts it at sign-in (per user, no admin rights needed) and launches it now.
// Running a newer download replaces the installed copy.
func installAndLaunch(p Paths) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if !samePath(self, p.Binary) {
		if agentRunning() {
			_ = runHidden("taskkill.exe", "/F", "/IM", binaryName)
			time.Sleep(time.Second)
		}
		if err := copyFile(self, p.Binary); err != nil {
			return fmt.Errorf("install to %s: %w", p.Binary, err)
		}
	}

	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("autostart: %w", err)
	}
	defer k.Close()
	if err := k.SetStringValue(runValueName, fmt.Sprintf(`"%s" --background`, p.Binary)); err != nil {
		return fmt.Errorf("autostart: %w", err)
	}

	if agentRunning() {
		return nil
	}
	return startDetached(p.Binary, "--background")
}

func startDetached(path string, args ...string) error {
	c := exec.Command(path, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: detachedProcess | createNewProcessGroup}
	return c.Start()
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".new"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o700)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}

// uninstallAgent reverses installAndLaunch and forgets the pairing.
func uninstallAgent(p Paths, cfg Config) error {
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue(runValueName)
		k.Close()
	}
	_ = runHidden("schtasks.exe", "/Delete", "/TN", wakeTaskName, "/F")
	if err := removeConfig(p); err != nil {
		return err
	}

	self, _ := os.Executable()
	if samePath(self, p.Binary) {
		// A running program can't delete itself: ask cmd to do it once we exit.
		c := hidden("cmd.exe", "/C", fmt.Sprintf(`ping 127.0.0.1 -n 3 >nul & del /f /q "%s"`, p.Binary))
		return c.Start()
	}
	if agentRunning() {
		_ = runHidden("taskkill.exe", "/F", "/IM", binaryName)
		time.Sleep(time.Second)
	}
	if err := os.Remove(p.Binary); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// ---------------------------------------------------------------------------
// Wake checks: a hidden scheduled task that wakes the PC every 10 minutes.
// ---------------------------------------------------------------------------

const wakeTaskXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo><Description>Wakes this PC for a moment every 10 minutes so MyPC can pick up commands sent while it slept.</Description></RegistrationInfo>
  <Triggers>
    <TimeTrigger>
      <Repetition><Interval>PT10M</Interval><StopAtDurationEnd>false</StopAtDurationEnd></Repetition>
      <StartBoundary>2020-01-01T00:00:00</StartBoundary>
      <Enabled>true</Enabled>
    </TimeTrigger>
  </Triggers>
  <Principals><Principal id="Author"><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>false</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <IdleSettings><StopOnIdleEnd>false</StopOnIdleEnd><RestartOnIdle>false</RestartOnIdle></IdleSettings>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>true</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <WakeToRun>true</WakeToRun>
    <ExecutionTimeLimit>PT5M</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author"><Exec><Command>%s</Command><Arguments>--wake-ping</Arguments></Exec></Actions>
</Task>`

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func (w *winPlatform) SetWakeChecks(enabled bool) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !enabled {
		_ = runHidden("schtasks.exe", "/Delete", "/TN", wakeTaskName, "/F")
		off := false
		w.wake = &off
		return nil
	}

	// schtasks wants the XML as UTF-16 with a byte order mark.
	xml := fmt.Sprintf(wakeTaskXML, xmlEscape(w.paths.Binary))
	u := utf16.Encode([]rune(xml))
	buf := make([]byte, 2+2*len(u))
	buf[0], buf[1] = 0xFF, 0xFE
	for i, c := range u {
		buf[2+2*i], buf[3+2*i] = byte(c), byte(c>>8)
	}
	f := filepath.Join(w.paths.Dir, "wake-task.xml")
	if err := os.WriteFile(f, buf, 0o600); err != nil {
		return err
	}
	defer os.Remove(f)
	if err := runHidden("schtasks.exe", "/Create", "/TN", wakeTaskName, "/XML", f, "/F"); err != nil {
		return err
	}
	// Wake timers are usually allowed on AC power already; ask for it on both. Best effort.
	_ = runHidden("powercfg.exe", "/SETACVALUEINDEX", "SCHEME_CURRENT", "SUB_SLEEP", "RTCWAKE", "1")
	_ = runHidden("powercfg.exe", "/SETDCVALUEINDEX", "SCHEME_CURRENT", "SUB_SLEEP", "RTCWAKE", "1")
	_ = runHidden("powercfg.exe", "/SETACTIVE", "SCHEME_CURRENT")
	on := true
	w.wake = &on
	return nil
}

func (w *winPlatform) WakeChecksEnabled() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.wake == nil {
		on := hidden("schtasks.exe", "/Query", "/TN", wakeTaskName).Run() == nil
		w.wake = &on
	}
	return *w.wake
}

// runWakePing is what the wake task runs: make sure the agent is up, then hold
// the PC awake long enough for it to reconnect and run what is waiting.
// Afterwards Windows returns to sleep on its own.
func runWakePing(p Paths) {
	if !agentRunning() {
		if _, err := os.Stat(p.Config); err == nil {
			_ = startDetached(p.Binary, "--background")
		}
	}
	for i := 0; i < 6; i++ {
		procSetThreadExecutionState.Call(esSystemRequired)
		time.Sleep(15 * time.Second)
	}
}

// ---------------------------------------------------------------------------
// A console window for the one-time pairing prompt. The agent is built as a
// GUI program (no console at sign-in), so it opens one only when needed.
// ---------------------------------------------------------------------------

var (
	procAllocConsole    = kernel32.NewProc("AllocConsole")
	procFreeConsole     = kernel32.NewProc("FreeConsole")
	procSetConsoleTitle = kernel32.NewProc("SetConsoleTitleW")
)

type console struct {
	in  *bufio.Reader
	out io.Writer
	fin *os.File
	fo  *os.File
}

func openConsole(title string) *console {
	procAllocConsole.Call()
	t, _ := windows.UTF16PtrFromString(title)
	procSetConsoleTitle.Call(uintptr(unsafe.Pointer(t)))
	c := &console{out: io.Discard, in: bufio.NewReader(strings.NewReader(""))}
	if fin, err := os.OpenFile("CONIN$", os.O_RDWR, 0); err == nil {
		c.fin, c.in = fin, bufio.NewReader(fin)
	}
	if fo, err := os.OpenFile("CONOUT$", os.O_RDWR, 0); err == nil {
		c.fo, c.out = fo, fo
	}
	return c
}

func (c *console) Println(s string) { fmt.Fprintln(c.out, s) }

func (c *console) Prompt(s string) string {
	fmt.Fprint(c.out, s)
	line, _ := c.in.ReadString('\n')
	return strings.TrimSpace(line)
}

// Pause keeps the window open long enough to read the result.
func (c *console) Pause() {
	fmt.Fprintln(c.out, "")
	fmt.Fprint(c.out, "  Press Enter to close (closes by itself in 15 seconds).")
	done := make(chan struct{})
	go func() {
		_, _ = c.in.ReadString('\n')
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(15 * time.Second):
	}
}

func (c *console) Close() error {
	if c.fin != nil {
		c.fin.Close()
	}
	if c.fo != nil {
		c.fo.Close()
	}
	procFreeConsole.Call()
	return nil
}
