//go:build windows

package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The background agent runs as two processes: this small supervisor, which
// holds the single-instance mutex, and a worker that does the work. Whatever
// happens to the worker (a crash, being killed, hanging), the supervisor
// starts a fresh one within seconds. The worker's crash output is kept and
// reported with the next heartbeat so failures are visible on the dashboard.

const (
	exitRemoved   = 3 // the worker found this device removed and uninstalled
	hangAfter     = 90 * time.Second
	checkInterval = 5 * time.Second
)

func supervised() bool { return true }

func superviseAgent(paths Paths) {
	self, err := os.Executable()
	if err != nil {
		log.Printf("supervisor: %v", err)
		return
	}
	job := killOnCloseJob()
	backoff := time.Second
	for {
		start := time.Now()
		code := runWorker(self, paths, job)
		if code == exitRemoved {
			log.Print("supervisor: device removed; stopping")
			return
		}
		if _, err := os.Stat(paths.Config); err != nil {
			log.Print("supervisor: no pairing; stopping")
			return
		}
		if time.Since(start) > time.Minute {
			backoff = time.Second
		}
		log.Printf("supervisor: worker exited (code %d); restarting in %s", code, backoff)
		time.Sleep(backoff)
		backoff = min(backoff*2, 30*time.Second)
	}
}

// runWorker starts one worker and waits for it to end, ending it itself if
// it stops reporting that its main loop is alive.
func runWorker(self string, paths Paths, job windows.Handle) int {
	_ = os.WriteFile(paths.Alive, nil, 0o600)
	cmd := exec.Command(self, "--worker", "--parent", strconv.Itoa(os.Getpid()))
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Start(); err != nil {
		log.Printf("supervisor: start worker: %v", err)
		return -1
	}
	if job != 0 {
		if h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); err == nil {
			_ = windows.AssignProcessToJobObject(job, h)
			windows.CloseHandle(h)
		}
	}
	done := make(chan int, 1)
	go func() {
		_ = cmd.Wait()
		done <- cmd.ProcessState.ExitCode()
	}()

	t := time.NewTicker(checkInterval)
	defer t.Stop()
	last := time.Now().Round(0)
	for {
		select {
		case code := <-done:
			if code != 0 && code != exitRemoved {
				recordCrash(paths, code)
			}
			return code
		case <-t.C:
			now := time.Now().Round(0)
			slept := now.Sub(last) > 3*checkInterval // the PC was asleep: give the worker time
			last = now
			if slept {
				_ = os.Chtimes(paths.Alive, now, now)
				continue
			}
			if st, err := os.Stat(paths.Alive); err == nil && now.Sub(st.ModTime()) > hangAfter {
				log.Printf("supervisor: worker stopped responding for %s; restarting it", now.Sub(st.ModTime()).Round(time.Second))
				_ = os.WriteFile(paths.Crash, []byte("worker hung: main loop silent for over 90 s\n"), 0o600)
				_ = cmd.Process.Kill()
			}
		}
	}
}

// recordCrash keeps the end of the worker's crash output for the next
// heartbeat to report.
func recordCrash(paths Paths, code int) {
	tail, _ := os.ReadFile(paths.Crash)
	if len(tail) > 3000 {
		tail = tail[len(tail)-3000:]
	}
	msg := fmt.Sprintf("%s worker exit %d\n%s", time.Now().UTC().Format(time.RFC3339), code, tail)
	_ = os.WriteFile(paths.LastCrash, []byte(msg), 0o600)
}

// killOnCloseJob makes workers die with the supervisor, so there is never an
// orphan worker beside a new supervisor's worker.
func killOnCloseJob() windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		windows.CloseHandle(job)
		return 0
	}
	return job
}

// watchParent ends the worker if its supervisor disappears.
func watchParent(pid int) {
	if pid <= 0 {
		return
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		os.Exit(0) // already gone
	}
	go func() {
		windows.WaitForSingleObject(h, windows.INFINITE)
		os.Exit(0)
	}()
}
