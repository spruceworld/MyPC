//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A small native setup window: icon, title, one status line, a code box and
// a button. When the download's file name carries the pairing code, it
// connects without any typing.

var (
	gdi32 = windows.NewLazySystemDLL("gdi32.dll")

	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procTranslateMessage = user32.NewProc("TranslateMessage")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procIsDialogMessageW = user32.NewProc("IsDialogMessageW")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procSendMessageW     = user32.NewProc("SendMessageW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procSetWindowTextW   = user32.NewProc("SetWindowTextW")
	procGetWindowTextW   = user32.NewProc("GetWindowTextW")
	procEnableWindow     = user32.NewProc("EnableWindow")
	procSetFocus         = user32.NewProc("SetFocus")
	procLoadImageW       = user32.NewProc("LoadImageW")
	procLoadCursorW      = user32.NewProc("LoadCursorW")
	procGetSystemMetrics = user32.NewProc("GetSystemMetrics")
	procGetSysColorBrush = user32.NewProc("GetSysColorBrush")
	procAdjustWindowRect = user32.NewProc("AdjustWindowRect")
	procGetDpiForSystem  = user32.NewProc("GetDpiForSystem")
	procSetForegroundWnd = user32.NewProc("SetForegroundWindow")
	procCreateFontW      = gdi32.NewProc("CreateFontW")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmSetFont        = 0x0030
	wmCommand        = 0x0111
	wmCtlColorStatic = 0x0138
	wmApp            = 0x8000
	wmPaired         = wmApp + 1
	wmStarting       = wmApp + 2

	wsOverlapped  = 0x00000000
	wsCaption     = 0x00C00000
	wsSysMenu     = 0x00080000
	wsMinimizeBox = 0x00020000
	wsChild       = 0x40000000
	wsVisible     = 0x10000000
	wsTabStop     = 0x00010000
	wsBorder      = 0x00800000

	ssIcon          = 0x0003
	esCenter        = 0x0001
	esUppercase     = 0x0008
	bsDefPushButton = 0x0001
	stmSetIcon      = 0x0170
	emSetLimitText  = 0x00C5
	emSetCueBanner  = 0x1501

	swHide = 0
	swShow = 5

	colorWindow = 5
	idButton    = 1 // IDOK, so Enter in the code box presses it
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

func u16(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }

type setupWindow struct {
	paths Paths
	cfg   Config
	scale float64

	hwnd, status, edit, button uintptr
	mutedSet                   map[uintptr]bool // statics drawn in grey
	dashboard                  bool             // the button opens the dashboard
	viaService                 bool             // pair through the MyPC service

	mu     sync.Mutex
	result Config
	err    error
	done   bool
}

func (w *setupWindow) px(v int) int32 { return int32(float64(v)*w.scale + 0.5) }

func (w *setupWindow) font(size int, weight int, face string) uintptr {
	f, _, _ := procCreateFontW.Call(uintptr(-w.px(size)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1 /*DEFAULT_CHARSET*/, 0, 0, 5 /*CLEARTYPE_QUALITY*/, 0, uintptr(unsafe.Pointer(u16(face))))
	return f
}

func (w *setupWindow) child(class, text string, style uintptr, x, y, cx, cy int, id uintptr, font uintptr) uintptr {
	h, _, _ := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(u16(class))), uintptr(unsafe.Pointer(u16(text))),
		wsChild|wsVisible|style, uintptr(w.px(x)), uintptr(w.px(y)), uintptr(w.px(cx)), uintptr(w.px(cy)),
		w.hwnd, id, 0, 0)
	if font != 0 {
		procSendMessageW.Call(h, wmSetFont, font, 1)
	}
	return h
}

func setText(h uintptr, s string) { procSetWindowTextW.Call(h, uintptr(unsafe.Pointer(u16(s)))) }

func getText(h uintptr) string {
	buf := make([]uint16, 64)
	procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return windows.UTF16ToString(buf)
}

func enable(h uintptr, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	procEnableWindow.Call(h, v)
}

func show(h uintptr, on bool) {
	if on {
		procShowWindow.Call(h, swShow)
	} else {
		procShowWindow.Call(h, swHide)
	}
}

// pairInteractive shows the setup window and returns once the PC is paired
// (or the window is closed).
func pairInteractive(paths Paths, code string) (Config, error) {
	return pairWindow(paths, code, false)
}

// pairThroughService is setup when the MyPC service is installed: the code
// goes to the service, which holds the pairing.
func pairThroughService(code string) (Config, error) {
	return pairWindow(Paths{}, code, true)
}

func pairWindow(paths Paths, code string, viaService bool) (Config, error) {
	cfg := Config{SiteURL: strings.TrimRight(siteURL, "/")}
	if !viaService {
		var err error
		if cfg, err = serverConfig(); err != nil {
			return cfg, err
		}
	}
	release, ok := oneSetupWindow()
	if !ok {
		return cfg, errSetupOpen
	}
	defer release()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	w := &setupWindow{paths: paths, cfg: cfg, scale: 1, viaService: viaService}
	if r, _, _ := procGetDpiForSystem.Call(); r != 0 {
		w.scale = float64(r) / 96
	}
	if err := w.create(); err != nil {
		return cfg, err
	}

	if code = normalizeCode(code); len(code) == 8 {
		w.connect(code)
	} else {
		w.askForCode("")
	}
	w.loop()

	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.done {
		if w.result.Token != "" {
			return w.result, nil // paired; main makes sure the agent starts
		}
		return cfg, errors.New("setup was closed before this PC was connected")
	}
	return w.result, nil
}

// showConnected is what opening MyPC again shows: it's running, and as what.
func showConnected(cfg Config) {
	release, ok := oneSetupWindow()
	if !ok {
		return
	}
	defer release()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w := &setupWindow{cfg: cfg, scale: 1, result: cfg, done: true, dashboard: true}
	if r, _, _ := procGetDpiForSystem.Call(); r != 0 {
		w.scale = float64(r) / 96
	}
	if w.create() != nil {
		return
	}
	w.showDone(cfg.DeviceName)
	w.loop()
}

func (w *setupWindow) loop() {
	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if ok, _, _ := procIsDialogMessageW.Call(w.hwnd, uintptr(unsafe.Pointer(&m))); ok != 0 {
			continue
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (w *setupWindow) showDone(name string) {
	show(w.edit, false)
	setText(w.status, fmt.Sprintf("\u2713  Connected as \u201c%s\u201d.\r\nMyPC runs quietly in the background and starts with Windows. You can close this window.", name))
	if w.dashboard {
		setText(w.button, "Open dashboard")
	} else {
		setText(w.button, "Done")
	}
	enable(w.button, true)
	procSetFocus.Call(w.button)
}

func (w *setupWindow) create() error {
	inst, _, _ := procGetModuleHandleW.Call(0)
	icon, _, _ := procLoadImageW.Call(inst, uintptr(unsafe.Pointer(u16("APP"))), 1 /*IMAGE_ICON*/, uintptr(w.px(48)), uintptr(w.px(48)), 0)
	iconSm, _, _ := procLoadImageW.Call(inst, uintptr(unsafe.Pointer(u16("APP"))), 1, uintptr(w.px(16)), uintptr(w.px(16)), 0)
	cursor, _, _ := procLoadCursorW.Call(0, 32512 /*IDC_ARROW*/)
	bg, _, _ := procGetSysColorBrush.Call(colorWindow)

	class := u16("MyPCSetup")
	wc := wndClassEx{
		Size:       uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc:    windows.NewCallback(w.proc),
		Instance:   inst,
		Icon:       icon,
		Cursor:     cursor,
		Background: bg,
		ClassName:  class,
		IconSm:     iconSm,
	}
	if r, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return fmt.Errorf("register window: %w", err)
	}

	style := uintptr(wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox)
	rc := rect{0, 0, w.px(460), w.px(262)}
	procAdjustWindowRect.Call(uintptr(unsafe.Pointer(&rc)), style, 0)
	cw, ch := rc.Right-rc.Left, rc.Bottom-rc.Top
	sw, _, _ := procGetSystemMetrics.Call(0)
	sh, _, _ := procGetSystemMetrics.Call(1)

	h, _, err := procCreateWindowExW.Call(0, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(u16("MyPC Setup"))),
		style, uintptr((int32(sw)-cw)/2), uintptr((int32(sh)-ch)/2), uintptr(cw), uintptr(ch), 0, 0, inst, 0)
	if h == 0 {
		return fmt.Errorf("create window: %w", err)
	}
	w.hwnd = h

	title := w.font(24, 600, "Segoe UI")
	body := w.font(15, 400, "Segoe UI")
	small := w.font(12, 400, "Segoe UI")
	mono := w.font(20, 600, "Consolas")

	ic := w.child("STATIC", "", ssIcon, 28, 28, 48, 48, 0, 0)
	procSendMessageW.Call(ic, stmSetIcon, icon, 0)
	w.child("STATIC", "MyPC", 0, 92, 26, 340, 34, 0, title)
	sub := w.child("STATIC", "Control this PC from your phone, from anywhere.", 0, 92, 60, 350, 22, 0, body)
	w.status = w.child("STATIC", "", 0, 28, 104, 404, 48, 0, body)
	w.edit = w.child("EDIT", "", wsBorder|wsTabStop|esCenter|esUppercase, 28, 162, 250, 38, 0, mono)
	procSendMessageW.Call(w.edit, emSetLimitText, 9, 0)
	procSendMessageW.Call(w.edit, emSetCueBanner, 1, uintptr(unsafe.Pointer(u16("ABCD-2345"))))
	w.button = w.child("BUTTON", "Connect", wsTabStop|bsDefPushButton, 292, 162, 140, 38, idButton, body)
	foot := w.child("STATIC", "© 2027 Aarit Poddar · @iblameaarit", 0, 28, 226, 404, 20, 0, small)
	w.mutedSet = map[uintptr]bool{sub: true, foot: true}

	procShowWindow.Call(h, swShow)
	procSetForegroundWnd.Call(h)
	return nil
}

func (w *setupWindow) askForCode(problem string) {
	msg := "On your phone, open MyPC, tap Add a PC, and type the code it shows."
	if problem != "" {
		msg = problem
	}
	setText(w.status, msg)
	setText(w.button, "Connect")
	show(w.edit, true)
	enable(w.edit, true)
	enable(w.button, true)
	procSetFocus.Call(w.edit)
}

func (w *setupWindow) connect(code string) {
	setText(w.status, "Connecting this PC to your account…")
	setText(w.edit, code[:4]+"-"+code[4:])
	enable(w.edit, false)
	enable(w.button, false)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		var res Config
		var err error
		if w.viaService {
			res, err = w.pairViaService(code)
		} else {
			res, err = redeem(ctx, w.paths, w.cfg, code)
		}
		if err == nil && !isPackaged() && !w.viaService {
			procPostMessageW.Call(w.hwnd, wmStarting, 0, 0)
			err = startAndConfirm(w.paths, res.DeviceID)
		}
		w.mu.Lock()
		w.result, w.err = res, err
		w.done = err == nil
		w.mu.Unlock()
		procPostMessageW.Call(w.hwnd, wmPaired, 0, 0)
	}()
}

func (w *setupWindow) proc(hwnd, msg, wparam, lparam uintptr) uintptr {
	switch msg {
	case wmCommand:
		if wparam&0xFFFF == idButton {
			w.mu.Lock()
			done := w.done
			w.mu.Unlock()
			if done {
				if w.dashboard {
					openDashboard(w.cfg)
				}
				procDestroyWindow.Call(hwnd)
				return 0
			}
			w.mu.Lock()
			retry := errors.Is(w.err, errNotStarted)
			w.mu.Unlock()
			if retry {
				w.retryStart()
				return 0
			}
			code := normalizeCode(getText(w.edit))
			if len(code) != 8 {
				w.askForCode("The code has 8 letters and numbers, like ABCD-2345.")
				return 0
			}
			w.connect(code)
		}
		return 0
	case wmStarting:
		setText(w.status, "Connected to your account. Starting MyPC in the background…")
		return 0
	case wmPaired:
		w.mu.Lock()
		res, err := w.result, w.err
		w.mu.Unlock()
		if errors.Is(err, errNotStarted) {
			setText(w.status, err.Error())
			setText(w.button, "Try again")
			enable(w.button, true)
			return 0
		}
		if err != nil {
			w.askForCode(friendlyError(err))
			return 0
		}
		w.showDone(res.DeviceName)
		closeSoon(hwnd, 2500*time.Millisecond)
		return 0
	case wmCtlColorStatic:
		// Statics default to a grey dialog background; match the window instead.
		procSetBkMode.Call(wparam, 1 /*TRANSPARENT*/)
		if w.mutedSet[lparam] {
			procSetTextColor.Call(wparam, 0x00706A66) // BGR grey
		}
		b, _, _ := procGetSysColorBrush.Call(colorWindow)
		return b
	case wmClose:
		procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wparam, lparam)
	return r
}

var errNotStarted = errors.New("This PC is paired, but MyPC couldn't start in the background. " +
	"If your antivirus blocked it, allow MyPC, then press Try again.")

// startAndConfirm starts the background agent and waits until it has
// reached the server, so setup never says "Connected" for a PC that isn't.
func startAndConfirm(paths Paths, deviceID string) error {
	_ = os.Remove(paths.Online)
	for attempt := 0; attempt < 3; attempt++ {
		if err := installAndLaunch(paths); err != nil {
			log.Printf("setup: start agent: %v", err)
		}
		for i := 0; i < 40; i++ { // 10 s per attempt
			if b, err := os.ReadFile(paths.Online); err == nil && string(b) == deviceID {
				return nil
			}
			time.Sleep(250 * time.Millisecond)
		}
		log.Printf("setup: agent not online after attempt %d", attempt+1)
	}
	return errNotStarted
}

func (w *setupWindow) retryStart() {
	enable(w.button, false)
	setText(w.status, "Starting MyPC in the background…")
	go func() {
		w.mu.Lock()
		res := w.result
		w.mu.Unlock()
		err := startAndConfirm(w.paths, res.DeviceID)
		w.mu.Lock()
		w.err = err
		w.done = err == nil
		w.mu.Unlock()
		procPostMessageW.Call(w.hwnd, wmPaired, 0, 0)
	}()
}

func closeSoon(hwnd uintptr, after time.Duration) {
	go func() {
		time.Sleep(after)
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
	}()
}

var (
	errSetupOpen        = errors.New("setup is already open")
	procFindWindowW     = user32.NewProc("FindWindowW")
	procShowWindowAsync = user32.NewProc("ShowWindowAsync")
)

// oneSetupWindow lets only one MyPC window exist: a second launch brings the
// first to the front instead of opening another (and pairing twice).
func oneSetupWindow() (func(), bool) {
	name, _ := windows.UTF16PtrFromString(`Local\MyPCSetupWindow`)
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		if h != 0 {
			windows.CloseHandle(h)
		}
		if hw, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(u16("MyPCSetup"))), 0); hw != 0 {
			procShowWindowAsync.Call(hw, 9 /*SW_RESTORE*/)
			procSetForegroundWnd.Call(hw)
		}
		return func() {}, false
	}
	return func() {
		if h != 0 {
			windows.CloseHandle(h)
		}
	}, true
}

func (w *setupWindow) pairViaService(code string) (Config, error) {
	r, err := askService(ipcMsg{Op: "pair", Code: code}, 10*time.Second, 40*time.Second)
	if err != nil {
		return Config{}, err
	}
	if !r.OK {
		return Config{}, errors.New(r.Error)
	}
	if !r.Online {
		return Config{}, errors.New("This PC is paired but couldn't reach the internet yet. Check the connection; MyPC keeps trying on its own.")
	}
	return Config{DeviceName: r.Name, SiteURL: w.cfg.SiteURL}, nil
}
