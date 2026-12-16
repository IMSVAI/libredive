// Package supervisor owns the GUI's private daemon and desktop server.
package supervisor

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
	"unsafe"

	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/vncserver"
	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

type Supervisor struct {
	Routes   *paddock.Routes
	Endpoint string
	job      windows.Handle
	lock     *os.File
	server   *vncserver.Server
}

// Start children suspended so even processes created during daemon restore
// are born inside our job. No handle to the job is inherited by a child.
func (s *Supervisor) launch(exe string, args ...string) (*os.Process, error) {
	path, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return nil, err
	}
	dir, err := windows.UTF16PtrFromString(filepath.Dir(exe))
	if err != nil {
		return nil, err
	}
	command, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{exe}, args...)))
	if err != nil {
		return nil, err
	}
	var startup windows.StartupInfo
	startup.Cb = uint32(unsafe.Sizeof(startup))
	var pi windows.ProcessInformation
	if err = windows.CreateProcess(path, command, nil, nil, false, windows.CREATE_SUSPENDED|windows.CREATE_NO_WINDOW, nil, dir, &startup, &pi); err != nil {
		return nil, fmt.Errorf("start %s: %w", exe, err)
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)
	if err = windows.AssignProcessToJobObject(s.job, pi.Process); err != nil {
		windows.TerminateProcess(pi.Process, 1)
		return nil, err
	}
	p, err := os.FindProcess(int(pi.ProcessId))
	if err != nil {
		return nil, err
	}
	if _, err = windows.ResumeThread(pi.Thread); err != nil {
		p.Release()
		return nil, err
	}
	return p, nil
}
func Start(ctx context.Context, bin, state string) (*Supervisor, error) {
	if err := os.MkdirAll(state, 0700); err != nil {
		return nil, err
	}
	path, err := windows.UTF16PtrFromString(filepath.Join(state, "gui.lock"))
	if err != nil {
		return nil, err
	}
	handle, err := windows.CreateFile(path, windows.GENERIC_WRITE, 0, nil, windows.OPEN_ALWAYS, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, fmt.Errorf("lock libredive state (already running?): %w", err)
	}
	s := &Supervisor{lock: os.NewFile(uintptr(handle), "gui.lock")}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()
	s.job, err = windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err = windows.SetInformationJobObject(s.job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return nil, err
	}
	s.server, err = vncserver.StartWith(ctx, filepath.Join(bin, "ultravnc", "winvnc.exe"), state, s.launch)
	if err != nil {
		return nil, err
	}
	pipe := "libredive-" + rand.Text()
	s.Endpoint = "npipe:////./pipe/" + pipe
	s.Routes, err = paddock.PrepareRoutes(filepath.Join(state, "paddock-managed.json"))
	if err != nil {
		return nil, err
	}
	daemon, err := s.launch(filepath.Join(bin, "paddock.exe"), "daemon", "--host", s.Endpoint, "--state", filepath.Join(state, "paddock-managed.json"))
	if err != nil {
		return nil, err
	}
	exited := make(chan *os.ProcessState, 1)
	go func() { st, _ := daemon.Wait(); exited <- st }()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	for {
		conn, e := winio.DialPipeContext(ctx, "\\\\.\\pipe\\"+pipe)
		if e == nil {
			conn.Close()
			ready = true
			return s, nil
		}
		select {
		case st := <-exited:
			return nil, fmt.Errorf("paddock stopped on startup: %v", st)
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err(), e)
		case <-time.After(100 * time.Millisecond):
		}
	}
}
func (s *Supervisor) Close() {
	if s.server != nil {
		s.server.Stop()
		s.server = nil
	}
	if s.job != 0 {
		windows.CloseHandle(s.job)
		s.job = 0
	}
	if s.lock != nil {
		s.lock.Close()
		s.lock = nil
	}
}
