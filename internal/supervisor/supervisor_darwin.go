package supervisor

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/IMSVAI/libredive/internal/localipc"
	"github.com/IMSVAI/libredive/internal/paddock"
)

// Supervisor on macOS runs only the private paddock daemon. There is no VNC
// server: `libredive mcp` drives this Mac through internal/macdesk directly.
//
// paddock is exec'd as a direct child of the app so it, and the `libredive
// mcp` it starts, are attributed to Libredive.app for TCC (Screen Recording,
// Accessibility, Input Monitoring). Starting it through launchd or open(1)
// would make it a separate responsible process.
type Supervisor struct {
	Routes   *paddock.Routes
	Endpoint string
	lock     *os.File
	daemon   *exec.Cmd
	exited   chan struct{}
	socket   string
}

func Start(ctx context.Context, bin, state string) (*Supervisor, error) {
	if err := os.MkdirAll(state, 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(state, "gui.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		return nil, fmt.Errorf("lock libredive state (already running?): %w", err)
	}
	s := &Supervisor{lock: lock}
	ready := false
	defer func() {
		if !ready {
			s.Close()
		}
	}()
	dir, err := localipc.Dir()
	if err != nil {
		return nil, err
	}
	// Short: a unix socket path is limited to about 104 bytes.
	s.socket = filepath.Join(dir, "paddock-"+rand.Text()[:12]+".sock")
	s.Endpoint = "unix://" + s.socket
	s.Routes, err = paddock.PrepareRoutes(filepath.Join(state, "paddock-managed.json"))
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(filepath.Join(bin, "paddock"), "daemon", "--host", s.Endpoint, "--state", filepath.Join(state, "paddock-managed.json"))
	cmd.Dir = bin
	// Its own process group, so Close stops the agents it started as well.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("start paddock: %w", err)
	}
	s.daemon, s.exited = cmd, make(chan struct{})
	go func() { cmd.Wait(); close(s.exited) }()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var d net.Dialer
	for {
		conn, e := d.DialContext(ctx, "unix", s.socket)
		if e == nil {
			conn.Close()
			ready = true
			return s, nil
		}
		select {
		case <-s.exited:
			return nil, fmt.Errorf("paddock stopped on startup: %v", cmd.ProcessState)
		case <-ctx.Done():
			return nil, errors.Join(ctx.Err(), e)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// Close stops paddock's process group: SIGTERM, then SIGKILL after 5s.
// TODO(mac): a crashed app leaves paddock running; macOS has no
// parent-death signal, so the daemon should also watch its parent.
func (s *Supervisor) Close() {
	if s.daemon != nil {
		pgid := s.daemon.Process.Pid
		_ = syscall.Kill(-pgid, syscall.SIGTERM)
		select {
		case <-s.exited:
		case <-time.After(5 * time.Second):
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			<-s.exited
		}
		s.daemon = nil
	}
	if s.socket != "" {
		_ = os.Remove(s.socket)
		s.socket = ""
	}
	if s.lock != nil {
		s.lock.Close()
		s.lock = nil
	}
}
