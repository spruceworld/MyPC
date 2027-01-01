//go:build windows

package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/kbinani/screenshot"
	"golang.org/x/image/draw"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const binaryName = "MyPC.exe"

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	powrprof = windows.NewLazySystemDLL("powrprof.dll")

	procLockWorkStation         = user32.NewProc("LockWorkStation")
	procExitWindowsEx           = user32.NewProc("ExitWindowsEx")
	procKeybdEvent              = user32.NewProc("keybd_event")
	procMessageBoxW             = user32.NewProc("MessageBoxW")
	procSetSuspendState         = powrprof.NewProc("SetSuspendState")
	procGetSystemPowerStatus    = kernel32.NewProc("GetSystemPowerStatus")
	procGlobalMemoryStatusEx    = kernel32.NewProc("GlobalMemoryStatusEx")
	procGetTickCount64          = kernel32.NewProc("GetTickCount64")
	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
)

const (
	vkVolumeMute     = 0xAD
	vkVolumeDown     = 0xAE
	vkVolumeUp       = 0xAF
	vkMediaNext      = 0xB0
	vkMediaPrev      = 0xB1
	vkMediaPlayPause = 0xB3
	keyeventfKeyup   = 0x0002

	esSystemRequired = 0x00000001

	mbIconInformation = 0x40
	mbSetForeground   = 0x10000
	mbTopmost         = 0x40000

	createNoWindow = 0x08000000

	wakeTaskName = "MyPC Wake Check"
)

type winPlatform struct {
	paths Paths
	mu    sync.Mutex
	wake  *bool // cached: querying the task scheduler spawns a process
}

func newPlatform(p Paths) Platform { return &winPlatform{paths: p} }

// hidden runs a console tool without flashing a window.
func hidden(name string, args ...string) *exec.Cmd {
	c := exec.Command(name, args...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	return c
}

func runHidden(name string, args ...string) error {
	out, err := hidden(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg == "" {
			return err
		}
		return fmt.Errorf("%s: %s", name, msg)
	}
	return nil
}

func (w *winPlatform) Shutdown(delay int) error {
	return runHidden("shutdown.exe", "/s", "/t", fmt.Sprint(delay), "/c", "Shutting down from MyPC")
}

func (w *winPlatform) Restart(delay int) error {
	return runHidden("shutdown.exe", "/r", "/t", fmt.Sprint(delay), "/c", "Restarting from MyPC")
}

func (w *winPlatform) CancelShutdown() error {
	if err := runHidden("shutdown.exe", "/a"); err != nil {
		return errors.New("no shutdown was scheduled")
	}
	return nil
}

func (w *winPlatform) Sleep() error     { return suspend(false) }
func (w *winPlatform) Hibernate() error { return suspend(true) }

func suspend(hibernate bool) error {
	h := uintptr(0)
	if hibernate {
		h = 1
	}
	if r, _, err := procSetSuspendState.Call(h, 0, 0); r == 0 {
		return fmt.Errorf("suspend failed: %w", err)
	}
	return nil
}

func (w *winPlatform) Lock() error {
	if r, _, err := procLockWorkStation.Call(); r == 0 {
		return fmt.Errorf("lock failed: %w", err)
	}
	return nil
}

func (w *winPlatform) SignOut() error {
	const ewxLogoff, reasonPlanned = 0, 0x80000000
	if r, _, err := procExitWindowsEx.Call(ewxLogoff, reasonPlanned); r == 0 {
		return fmt.Errorf("sign out failed: %w", err)
	}
	return nil
}

func tap(vk byte, times int) {
	for i := 0; i < times; i++ {
		procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
		procKeybdEvent.Call(uintptr(vk), 0, keyeventfKeyup, 0)
		time.Sleep(time.Millisecond)
	}
}

// Volume uses the media keys Windows already understands: each key press is 2%.
func (w *winPlatform) Volume(action string, level int) error {
	switch action {
	case "up":
		tap(vkVolumeUp, 5)
	case "down":
		tap(vkVolumeDown, 5)
	case "mute":
		tap(vkVolumeMute, 1)
	case "set":
		tap(vkVolumeDown, 50)
		tap(vkVolumeUp, level/2)
	}
	return nil
}

func (w *winPlatform) Media(key string) error {
	switch key {
	case "play_pause":
		tap(vkMediaPlayPause, 1)
	case "next":
		tap(vkMediaNext, 1)
	case "prev":
		tap(vkMediaPrev, 1)
	}
	return nil
}

const keyeventfExtended = 0x0001

// combo holds modifier keys down, taps the last key, then releases.
func combo(vks ...byte) {
	for _, vk := range vks {
		procKeybdEvent.Call(uintptr(vk), 0, 0, 0)
	}
	for i := len(vks) - 1; i >= 0; i-- {
		procKeybdEvent.Call(uintptr(vks[i]), 0, keyeventfKeyup, 0)
	}
}

func extendedTap(vk byte) {
	procKeybdEvent.Call(uintptr(vk), 0, keyeventfExtended, 0)
	procKeybdEvent.Call(uintptr(vk), 0, keyeventfExtended|keyeventfKeyup, 0)
}

func (w *winPlatform) Keys(key string) error {
	switch key {
	case "left":
		extendedTap(0x25)
	case "up":
		extendedTap(0x26)
	case "right":
		extendedTap(0x27)
	case "down":
		extendedTap(0x28)
	case "space":
		tap(0x20, 1)
	case "enter":
		tap(0x0D, 1)
	case "escape":
		tap(0x1B, 1)
	case "f5":
		tap(0x74, 1)
	case "show_desktop":
		combo(0x5B, 0x44) // Win+D
	case "alt_tab":
		combo(0x12, 0x09) // Alt+Tab
	default:
		return fmt.Errorf("unknown key %q", key)
	}
	return nil
}

// Clipboard puts text on the PC's clipboard through clip.exe, which reads
// UTF-16 when the input starts with a byte order mark.
func (w *winPlatform) Clipboard(text string) error {
	u := windows.StringToUTF16(text)
	u = u[:len(u)-1] // drop the terminating NUL
	buf := make([]byte, 2+2*len(u))
	buf[0], buf[1] = 0xFF, 0xFE
	for i, c := range u {
		buf[2+2*i], buf[3+2*i] = byte(c), byte(c>>8)
	}
	c := hidden("clip.exe")
	c.Stdin = bytes.NewReader(buf)
	if out, err := c.CombinedOutput(); err != nil {
		return fmt.Errorf("clipboard: %v %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func builtinApps() []App {
	return []App{
		{ID: "explorer", Name: "File Explorer", Path: "explorer.exe"},
		{ID: "notepad", Name: "Notepad", Path: "notepad.exe"},
		{ID: "calculator", Name: "Calculator", Path: "calc.exe"},
		{ID: "taskmgr", Name: "Task Manager", Path: "taskmgr.exe"},
		{ID: "settings", Name: "Settings", Path: "ms-settings:"},
	}
}

func shellOpen(target, args string) error {
	return windows.ShellExecute(0, windows.StringToUTF16Ptr("open"), windows.StringToUTF16Ptr(target),
		utf16OrNil(args), nil, windows.SW_SHOWNORMAL)
}

func utf16OrNil(s string) *uint16 {
	if s == "" {
		return nil
	}
	return windows.StringToUTF16Ptr(s)
}

func (w *winPlatform) OpenApp(app App) error {
	path, err := registry.ExpandString(app.Path) // allow %LOCALAPPDATA%\...
	if err != nil {
		path = app.Path
	}
	args := make([]string, len(app.Args))
	for i, a := range app.Args {
		args[i] = syscall.EscapeArg(a)
	}
	return shellOpen(path, strings.Join(args, " "))
}

func (w *winPlatform) OpenURL(url string) error { return shellOpen(url, "") }

func (w *winPlatform) Message(text string) error {
	go func() {
		t, _ := windows.UTF16PtrFromString(text)
		c, _ := windows.UTF16PtrFromString("Message from MyPC")
		procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)),
			mbIconInformation|mbSetForeground|mbTopmost)
	}()
	return nil
}

// Screenshot captures every display as one image, scaled to at most 1920 px wide.
func (w *winPlatform) Screenshot() ([]byte, error) {
	n := screenshot.NumActiveDisplays()
	if n == 0 {
		return nil, errors.New("no display (is the PC locked or the screen off?)")
	}
	bounds := image.Rectangle{}
	for i := 0; i < n; i++ {
		bounds = bounds.Union(screenshot.GetDisplayBounds(i))
	}
	img, err := screenshot.CaptureRect(bounds)
	if err != nil {
		return nil, fmt.Errorf("capture failed (the lock screen can't be captured): %w", err)
	}
	var out image.Image = img
	if b := img.Bounds(); b.Dx() > 1920 {
		dst := image.NewRGBA(image.Rect(0, 0, 1920, b.Dy()*1920/b.Dx()))
		draw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
		out = dst
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: 70}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// KeepAwake resets the system idle timer so the PC doesn't fall back asleep
// in the middle of handling commands after a wake.
func (w *winPlatform) KeepAwake() func() {
	procSetThreadExecutionState.Call(esSystemRequired)
	return func() { procSetThreadExecutionState.Call(esSystemRequired) }
}

type systemPowerStatus struct {
	ACLineStatus        byte
	BatteryFlag         byte
	BatteryLifePercent  byte
	SystemStatusFlag    byte
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func (w *winPlatform) Info() DeviceInfo {
	info := DeviceInfo{User: os.Getenv("USERNAME")}

	v := windows.RtlGetVersion()
	name := "Windows 10"
	if v.BuildNumber >= 22000 {
		name = "Windows 11"
	}
	info.OS = fmt.Sprintf("%s (build %d)", name, v.BuildNumber)

	if r, _, _ := procGetTickCount64.Call(); r != 0 {
		info.UptimeSec = int64(r / 1000)
	}

	var ps systemPowerStatus
	if r, _, _ := procGetSystemPowerStatus.Call(uintptr(unsafe.Pointer(&ps))); r != 0 {
		if ps.BatteryFlag&128 == 0 && ps.BatteryLifePercent <= 100 {
			info.Battery = &Battery{Percent: int(ps.BatteryLifePercent), Charging: ps.ACLineStatus == 1}
		}
	}

	ms := memoryStatusEx{Length: uint32(unsafe.Sizeof(memoryStatusEx{}))}
	if r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms))); r != 0 {
		info.Memory = &Memory{UsedPct: int(ms.MemoryLoad), TotalMB: int(ms.TotalPhys >> 20)}
	}
	return info
}

func say(msg string) {
	t, _ := windows.UTF16PtrFromString(msg)
	c, _ := windows.UTF16PtrFromString("MyPC")
	procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), mbIconInformation|mbSetForeground)
}
