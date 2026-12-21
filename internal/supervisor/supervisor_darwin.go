package supervisor

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/IMSVAI/libredive/internal/applog"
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
//
// paddock runs under a guard (`libredive paddock-guard`, see Guard) that
// holds the read end of a pipe whose write end only this process has. When
// the app ends in any way, crash and SIGKILL included, the kernel closes it
// and the guard stops paddock and its agents. macOS has no parent-death
// signal to do this.
type Supervisor struct {
	Routes   *paddock.Routes
	Endpoint string
	lock     *os.File
	daemon   *exec.Cmd // the guard; paddock is its child, in its process group
	exited   chan struct{}
	socket   string
	lifeline *os.File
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
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	removeStaleSockets(dir)
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	s.lifeline = w
	cmd := exec.Command(self, "paddock-guard", filepath.Join(bin, "paddock"), "daemon", "--host", s.Endpoint, "--state", filepath.Join(state, "paddock-managed.json"))
	cmd.Dir = bin
	cmd.ExtraFiles = []*os.File{r} // fd 3 in the guard
	// paddock's own messages (it keeps the agents' stderr in its events,
	// not here) go to ~/Library/Logs/Libredive/paddock.log.
	if f := applog.Open("paddock.log"); f != nil {
		cmd.Stdout, cmd.Stderr = f, f
		defer f.Close() // the guard has its own copy once started
	}
	// Its own process group, so stopping it stops the agents paddock started.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = cmd.Start()
	r.Close()
	if err != nil {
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

// Close stops paddock: closing the lifeline makes the guard stop it
// (stopPaddock); the group is killed here too if the guard does not finish.
func (s *Supervisor) Close() {
	if s.lifeline != nil {
		s.lifeline.Close()
		s.lifeline = nil
	}
	if s.daemon != nil {
		select {
		case <-s.exited:
		case <-time.After(12 * time.Second):
			_ = syscall.Kill(-s.daemon.Process.Pid, syscall.SIGKILL)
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

// removeStaleSockets deletes paddock sockets that nothing listens on, left
// by an earlier run that could not clean up. A live one (another account
// state directory's app) answers and is kept.
func removeStaleSockets(dir string) {
	stale, _ := filepath.Glob(filepath.Join(dir, "paddock-*.sock"))
	for _, path := range stale {
		if c, err := net.DialTimeout("unix", path, 200*time.Millisecond); err == nil {
			c.Close()
			continue
		}
		_ = os.Remove(path)
	}
}

// Guard is `libredive paddock-guard PADDOCK ARGS...`: it runs paddock in its
// own process group and stops that group when fd 3 (the app's lifeline)
// reaches EOF, which happens when the app exits for any reason. It returns
// when paddock exits.
func Guard(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: paddock-guard PADDOCK [ARGS...]")
	}
	lifeline := os.NewFile(3, "lifeline")
	if lifeline == nil {
		return errors.New("no lifeline")
	}
	syscall.CloseOnExec(3) // paddock and its agents do not inherit it
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}
	exited := make(chan struct{})
	var err error
	go func() { err = cmd.Wait(); close(exited) }()
	appGone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, lifeline) // returns at EOF: the app is gone
		close(appGone)
	}()
	select {
	case <-exited:
		return err
	case <-appGone:
	}
	stopPaddock(cmd.Process.Pid, exited)
	return err
}

// stopPaddock ends paddock the way it cleans up: SIGINT makes the daemon
// stop every instance (each agent runs in its own process group) and exit;
// SIGTERM would leave the agents behind. After 10 s the agents' groups and
// this whole group are killed.
func stopPaddock(pid int, exited <-chan struct{}) {
	signal.Ignore(syscall.SIGINT, syscall.SIGTERM)
	agents := childGroups(pid)
	_ = syscall.Kill(pid, syscall.SIGINT)
	select {
	case <-exited:
	case <-time.After(10 * time.Second):
		for _, g := range append(agents, childGroups(pid)...) {
			_ = syscall.Kill(-g, syscall.SIGKILL)
		}
	}
	_ = syscall.Kill(-syscall.Getpgrp(), syscall.SIGKILL)
}

// childGroups is the process groups of pid's children other than our own.
func childGroups(pid int) []int {
	out, _ := exec.Command("/usr/bin/pgrep", "-P", strconv.Itoa(pid)).Output()
	var groups []int
	for _, f := range strings.Fields(string(out)) {
		child, err := strconv.Atoi(f)
		if err != nil {
			continue
		}
		if g, err := syscall.Getpgid(child); err == nil && g != syscall.Getpgrp() {
			groups = append(groups, g)
		}
	}
	return groups
}
