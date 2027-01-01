//go:build windows

package main

import (
	"bytes"
	"crypto/sha256"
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

// Data (config, log) lives in %LOCALAPPDATA%\MyPC; the program itself in
// %LOCALAPPDATA%\Programs\MyPC, the standard per-user install folder.
func defaultPaths() (Paths, error) {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		return Paths{}, errors.New("LOCALAPPDATA is not set")
	}
	p := pathsIn(filepath.Join(dir, "MyPC"))
	p.Binary = filepath.Join(dir, "Programs", "MyPC", binaryName)
	return p, nil
}

// legacyBinary is where agents before 2.0 installed themselves.
func legacyBinary(p Paths) string { return filepath.Join(p.Dir, binaryName) }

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

// isAgentImage matches every name an agent has ever run under: the installed
// MyPC.exe, the old mypc-agent.exe download and the old per-code downloads
// (MyPC-Setup-ABCD2345.exe). It never matches the installer, MyPC-Setup.exe.
func isAgentImage(name string) bool {
	n := strings.ToLower(name)
	return n == "mypc.exe" || strings.HasPrefix(n, "mypc-agent") || strings.HasPrefix(n, "mypc-setup-")
}

// stopOtherAgents ends every other running agent of this user, whatever its
// version or location, so exactly one is ever connected. Processes running
// the program at keep (if not empty) are left alone.
func stopOtherAgents(keep string) {
	self := uint32(os.Getpid())
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer windows.CloseHandle(snap)
	var e windows.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	var stopped []windows.Handle
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == self || !isAgentImage(windows.UTF16ToString(e.ExeFile[:])) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_TERMINATE|windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, e.ProcessID)
		if err != nil {
			continue // another user's process, or already gone
		}
		if keep != "" && samePath(processPath(h), keep) {
			windows.CloseHandle(h)
			continue
		}
		if windows.TerminateProcess(h, 0) == nil {
			log.Printf("stopped old agent (pid %d)", e.ProcessID)
			stopped = append(stopped, h)
		} else {
			windows.CloseHandle(h)
		}
	}
	for _, h := range stopped {
		windows.WaitForSingleObject(h, 5000)
		windows.CloseHandle(h)
	}
	for i := 0; keep == "" && i < 50 && agentRunning(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
}

func processPath(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if windows.QueryFullProcessImageName(h, 0, &buf[0], &n) != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// installedByInstaller is true when MyPC-Setup.exe (Inno Setup) put this
// program here. The installer then owns autostart, the Start menu entry and
// the Installed apps entry.
func installedByInstaller(binary string) bool {
	_, err := os.Stat(filepath.Join(filepath.Dir(binary), "unins000.exe"))
	return err == nil
}

func sameFile(a, b string) bool {
	ha, ea := fileHash(a)
	hb, eb := fileHash(b)
	return ea == nil && eb == nil && bytes.Equal(ha, hb)
}

func fileHash(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return nil, err
	}
	return h.Sum(nil), nil
}

// installAndLaunch makes sure this exact program is the one installed and
// running in the background: it stops any other agent, installs this copy if
// it differs, starts at sign-in and launches now. Safe to call repeatedly.
func installAndLaunch(p Paths) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	fresh := samePath(self, p.Binary) || sameFile(self, p.Binary)
	if fresh {
		stopOtherAgents(p.Binary) // old versions elsewhere
		cleanupLegacy(p)
		if agentRunning() {
			return nil
		}
	} else {
		stopOtherAgents("")
	}

	if !samePath(self, p.Binary) && !fresh {
		var cerr error
		for i := 0; i < 10; i++ {
			if cerr = copyFile(self, p.Binary); cerr == nil {
				break
			}
			time.Sleep(300 * time.Millisecond)
		}
		if cerr != nil {
			return fmt.Errorf("install to %s: %w", p.Binary, cerr)
		}
	}
	cleanupLegacy(p)

	if !installedByInstaller(p.Binary) {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE)
		if err != nil {
			return fmt.Errorf("autostart: %w", err)
		}
		err = k.SetStringValue(runValueName, fmt.Sprintf(`"%s" --background`, p.Binary))
		k.Close()
		if err != nil {
			return fmt.Errorf("autostart: %w", err)
		}
		registerInstalledApp(p)
	}
	if (&winPlatform{paths: p}).WakeChecksEnabled() {
		_ = (&winPlatform{paths: p}).SetWakeChecks(true) // point the task at the new location
	}
	return startDetached(p.Binary, "--background")
}

// cleanupLegacy removes what agents before 2.0 left behind.
func cleanupLegacy(p Paths) {
	_ = os.Remove(legacyBinary(p))
	_ = os.Remove(legacyBinary(p) + ".new")
	_ = os.Remove(filepath.Join(os.Getenv("APPDATA"), `Microsoft\Windows\Start Menu\Programs\MyPC.url`))
	if installedByInstaller(p.Binary) {
		_ = registry.DeleteKey(registry.CURRENT_USER, uninstallKeyPath) // the installer has its own entry
	}
}

const uninstallKeyPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall\MyPC`

// registerInstalledApp lists MyPC under Settings > Apps > Installed apps when
// it was installed without the installer (per user, no admin rights).
func registerInstalledApp(p Paths) {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKeyPath, registry.SET_VALUE)
	if err != nil {
		return
	}
	defer k.Close()
	size := uint32(0)
	if st, err := os.Stat(p.Binary); err == nil {
		size = uint32(st.Size() / 1024)
	}
	_ = k.SetStringValue("DisplayName", "MyPC")
	_ = k.SetStringValue("DisplayVersion", version)
	_ = k.SetStringValue("Publisher", "Aarit Poddar")
	_ = k.SetStringValue("DisplayIcon", p.Binary+",0")
	_ = k.SetStringValue("InstallLocation", filepath.Dir(p.Binary))
	_ = k.SetStringValue("UninstallString", fmt.Sprintf(`"%s" --uninstall`, p.Binary))
	_ = k.SetStringValue("URLInfoAbout", siteURL)
	_ = k.SetDWordValue("EstimatedSize", size)
	_ = k.SetDWordValue("NoModify", 1)
	_ = k.SetDWordValue("NoRepair", 1)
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

// uninstallAgent stops the agent and forgets the pairing. The installer's
// uninstaller calls it before deleting the program files.
func uninstallAgent(p Paths, cfg Config) error {
	stopOtherAgents("")
	return removeInstall(p)
}

// removeInstall undoes autostart and forgets the pairing, leaving running
// processes alone (the worker calls it about itself).
func removeInstall(p Paths) error {
	_ = runHidden("schtasks.exe", "/Delete", "/TN", wakeTaskName, "/F")
	if isPackaged() {
		return removeConfig(p) // the Store owns the app itself
	}
	if k, err := registry.OpenKey(registry.CURRENT_USER, runKeyPath, registry.SET_VALUE); err == nil {
		_ = k.DeleteValue(runValueName)
		k.Close()
	}
	_ = registry.DeleteKey(registry.CURRENT_USER, uninstallKeyPath)
	cleanupLegacy(p)
	if err := removeConfig(p); err != nil {
		return err
	}
	if self, _ := os.Executable(); !samePath(self, p.Binary) && !installedByInstaller(p.Binary) && !agentRunning() {
		_ = os.Remove(p.Binary)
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
	xml := fmt.Sprintf(wakeTaskXML, xmlEscape(launchTarget(w.paths)))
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
			_ = startDetached(launchTarget(p), "--background")
		}
	}
	for i := 0; i < 6; i++ {
		procSetThreadExecutionState.Call(esSystemRequired)
		time.Sleep(15 * time.Second)
	}
}
