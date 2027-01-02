//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

// The MyPC Windows service starts at power-on, before anyone signs in. It
// keeps the connection and the device token (readable only by SYSTEM and
// administrators), runs power commands itself, and hands desktop commands to
// the session helper running in the signed-in user's session.

const (
	serviceName = "MyPC"
	pipePath    = `\\.\pipe\MyPC`
	// SYSTEM and administrators: full access. Interactive users: read/write.
	pipeSDDL = "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GRGW;;;IU)"
	// The data folder (it holds the token): SYSTEM and administrators only.
	dataSDDL = "D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
)

func servicePaths() Paths {
	dir := filepath.Join(firstNonEmpty(os.Getenv("ProgramData"), `C:\ProgramData`), "MyPC")
	p := pathsIn(dir)
	if self, err := os.Executable(); err == nil {
		p.Binary = self
	}
	return p
}

func ensureDataDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	sd, err := windows.SecurityDescriptorFromString(dataSDDL)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(dir, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// ---------------------------------------------------------------------------
// Install / uninstall (run elevated by the installer).
// ---------------------------------------------------------------------------

func installService() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if err := ensureDataDir(servicePaths().Dir); err != nil {
		return fmt.Errorf("data folder: %w", err)
	}
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err == nil {
		cfg, _ := s.Config()
		cfg.BinaryPathName = fmt.Sprintf(`"%s" --service`, self)
		cfg.StartType = mgr.StartAutomatic
		cfg.DelayedAutoStart = false
		if err := s.UpdateConfig(cfg); err != nil {
			s.Close()
			return err
		}
	} else {
		s, err = m.CreateService(serviceName, self, mgr.Config{
			DisplayName: "MyPC",
			Description: "Lets you control this PC from your phone with MyPC, from power-on.",
			StartType:   mgr.StartAutomatic,
		}, "--service")
		if err != nil {
			return err
		}
	}
	defer s.Close()
	// Restart within seconds whenever it stops unexpectedly, forever.
	_ = s.SetRecoveryActions([]mgr.RecoveryAction{
		{Type: mgr.ServiceRestart, Delay: 2 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 2 * time.Second},
		{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
	}, 60)
	_ = s.SetRecoveryActionsOnNonCrashFailures(true)
	if st, err := s.Query(); err == nil && st.State == svc.Running {
		return nil
	}
	return s.Start()
}

func stopService() {
	m, err := mgr.Connect()
	if err != nil {
		return
	}
	defer m.Disconnect()
	s, err := m.OpenService(serviceName)
	if err != nil {
		return
	}
	defer s.Close()
	if _, err := s.Control(svc.Stop); err != nil {
		return
	}
	for i := 0; i < 100; i++ {
		if st, err := s.Query(); err != nil || st.State == svc.Stopped {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func uninstallService() error {
	stopService()
	stopOtherAgents("")
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()
	if s, err := m.OpenService(serviceName); err == nil {
		_ = s.Delete()
		s.Close()
	}
	_ = os.RemoveAll(servicePaths().Dir)
	return nil
}

// serviceInstalled reports whether the MyPC service exists (any user can ask).
func serviceInstalled() bool {
	name, _ := windows.UTF16PtrFromString(serviceName)
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return false
	}
	defer windows.CloseServiceHandle(scm)
	h, err := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return false
	}
	windows.CloseServiceHandle(h)
	return true
}

// ---------------------------------------------------------------------------
// The service itself: a supervisor of a SYSTEM worker.
// ---------------------------------------------------------------------------

type mypcService struct{ paths Paths }

func (s *mypcService) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		superviseWith(s.paths, stop, true)
	}()
	status <- svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown}
	for {
		select {
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown:
				status <- svc.Status{State: svc.StopPending}
				close(stop)
				select {
				case <-done:
				case <-time.After(10 * time.Second):
				}
				return false, 0
			}
		case <-done:
			return false, 1 // unexpected: let recovery restart the service
		}
	}
}

func runService() {
	paths := servicePaths()
	_ = ensureDataDir(paths.Dir)
	closeLog := setupLog(paths)
	defer closeLog()
	log.Printf("service %s starting", version)
	if err := svc.Run(serviceName, &mypcService{paths: paths}); err != nil {
		log.Printf("service: %v", err)
	}
}

// ---------------------------------------------------------------------------
// The SYSTEM worker: pipe server, pairing, and the agent.
// ---------------------------------------------------------------------------

type serviceState struct {
	paths  Paths
	hub    *Hub
	mu     sync.Mutex
	cfg    Config
	paired chan struct{} // closed once paired
	online chan struct{} // closed after the first heartbeat
	once   sync.Once
}

func runServiceWorker(ctx context.Context, paths Paths) error {
	st := &serviceState{
		paths:  paths,
		hub:    newHub(activeConsoleSession),
		paired: make(chan struct{}),
		online: make(chan struct{}),
	}
	if cfg, err := loadConfig(paths); err == nil {
		st.cfg = cfg
		close(st.paired)
	}
	ln, err := winio.ListenPipe(pipePath, &winio.PipeConfig{SecurityDescriptor: pipeSDDL, InputBufferSize: 64 << 10, OutputBufferSize: 64 << 10})
	if err != nil {
		return fmt.Errorf("pipe: %w", err)
	}
	defer ln.Close()
	go st.serve(ln)

	// Waiting to be paired is not a hang: keep telling the supervisor.
	waiting := time.NewTicker(10 * time.Second)
	touch := func() { now := time.Now(); _ = os.Chtimes(paths.Alive, now, now) }
	touch()
wait:
	for {
		select {
		case <-st.paired:
			break wait
		case <-waiting.C:
			touch()
		case <-ctx.Done():
			waiting.Stop()
			return ctx.Err()
		}
	}
	waiting.Stop()
	st.mu.Lock()
	cfg := st.cfg
	st.mu.Unlock()
	if cfg.SiteURL == "" {
		cfg.SiteURL = strings.TrimRight(siteURL, "/")
	}
	a := newAgent(cfg, paths, &splitPlatform{local: newPlatform(paths), hub: st.hub})
	a.onOnline = func() { st.once.Do(func() { close(st.online) }) }
	st.hub.changed = a.heartbeatSoon
	return a.run(ctx)
}

func (st *serviceState) serve(ln net.Listener) {
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go st.handle(c)
	}
}

func (st *serviceState) handle(c net.Conn) {
	conn := newIPCConn(c)
	m, err := conn.recv()
	if err != nil {
		conn.Close()
		return
	}
	switch m.Op {
	case "helper":
		if !isOurBinary(c) {
			log.Print("rejected a session helper that isn't MyPC")
			conn.Close()
			return
		}
		st.hub.Attach(conn, m) // returns when the helper disconnects
	case "status":
		_ = conn.send(st.status())
		conn.Close()
	case "pair":
		_ = conn.send(st.pair(m.Code))
		conn.Close()
	default:
		conn.Close()
	}
}

func (st *serviceState) status() ipcMsg {
	st.mu.Lock()
	defer st.mu.Unlock()
	signedIn, _ := st.hub.SignedIn()
	r := ipcMsg{OK: true, Paired: st.cfg.Token != "", Name: st.cfg.DeviceName}
	select {
	case <-st.online:
		r.Online = true
	default:
	}
	if signedIn {
		r.Result = json.RawMessage(`{"signed_in":true}`)
	}
	return r
}

func (st *serviceState) pair(code string) ipcMsg {
	code = normalizeCode(code)
	if len(code) != 8 {
		return ipcMsg{Error: "The code has 8 letters and numbers, like ABCD-2345."}
	}
	st.mu.Lock()
	if st.cfg.Token != "" {
		st.mu.Unlock()
		return ipcMsg{Error: "This PC is already paired. Remove it from your dashboard to pair it again."}
	}
	st.mu.Unlock()

	base, err := serverConfig()
	if err != nil {
		return ipcMsg{Error: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cfg, err := redeem(ctx, st.paths, base, code)
	if err != nil {
		return ipcMsg{Error: friendlyError(err)}
	}
	st.mu.Lock()
	st.cfg = cfg
	st.mu.Unlock()
	close(st.paired)
	select { // setup says "Connected" only once the PC has checked in
	case <-st.online:
		return ipcMsg{OK: true, Paired: true, Online: true, Name: cfg.DeviceName}
	case <-time.After(15 * time.Second):
		return ipcMsg{OK: true, Paired: true, Name: cfg.DeviceName}
	}
}

// isOurBinary checks that a pipe client is this same MyPC.exe.
func isOurBinary(c net.Conn) bool {
	f, ok := c.(interface{ Fd() uintptr })
	if !ok {
		return false
	}
	var pid uint32
	if windows.GetNamedPipeClientProcessId(windows.Handle(f.Fd()), &pid) != nil {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	self, _ := os.Executable()
	return samePath(processPath(h), self)
}

func activeConsoleSession() uint32 { return windows.WTSGetActiveConsoleSessionId() }

// ---------------------------------------------------------------------------
// Clients in the user's session: setup and the session helper.
// ---------------------------------------------------------------------------

func dialService(timeout time.Duration) (*ipcConn, error) {
	c, err := winio.DialPipe(pipePath, &timeout)
	if err != nil {
		return nil, err
	}
	return newIPCConn(c), nil
}

// askService sends one request and returns the reply, waiting up to wait
// for the service to be reachable (it may still be starting).
func askService(req ipcMsg, wait, replyTimeout time.Duration) (ipcMsg, error) {
	deadline := time.Now().Add(wait)
	for {
		conn, err := dialService(2 * time.Second)
		if err == nil {
			defer conn.Close()
			if err := conn.send(req); err != nil {
				return ipcMsg{}, err
			}
			type res struct {
				m   ipcMsg
				err error
			}
			ch := make(chan res, 1)
			go func() { m, err := conn.recv(); ch <- res{m, err} }()
			select {
			case r := <-ch:
				return r.m, r.err
			case <-time.After(replyTimeout):
				return ipcMsg{}, errors.New("MyPC didn't answer in time")
			}
		}
		if time.Now().After(deadline) {
			return ipcMsg{}, fmt.Errorf("the MyPC service isn't running: %w", err)
		}
		time.Sleep(300 * time.Millisecond)
	}
}

const helperMutex = `Local\MyPCHelper`

// runHelper connects to the service and carries out desktop commands for
// this session, reconnecting forever. It never shows a window of its own.
func runHelper() {
	name, _ := windows.UTF16PtrFromString(helperMutex)
	h, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return // one helper per session
	}
	defer windows.CloseHandle(h)

	var sess uint32
	_ = windows.ProcessIdToSessionId(uint32(os.Getpid()), &sess)
	who := ""
	if u, err := user.Current(); err == nil {
		who = u.Username
		if i := strings.LastIndex(who, `\`); i >= 0 {
			who = who[i+1:]
		}
	}
	paths, _ := defaultPaths()
	plat := newPlatform(paths)
	for {
		conn, err := dialService(5 * time.Second)
		if err == nil {
			if conn.send(ipcMsg{Op: "helper", Session: sess, User: who}) == nil {
				log.Print("helper connected to the service")
				err = serveHelper(conn, plat)
			}
			conn.Close()
			log.Printf("helper disconnected: %v", err)
		}
		time.Sleep(time.Second)
	}
}

func helperRunning() bool {
	name, _ := windows.UTF16PtrFromString(helperMutex)
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

func ensureHelper() {
	if helperRunning() {
		return
	}
	if self, err := os.Executable(); err == nil {
		_ = startDetached(self, "--helper")
	}
}
