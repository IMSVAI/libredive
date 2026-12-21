package supervisor

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/IMSVAI/libredive/internal/paddock"
)

// TestStartPaddock runs a real paddock daemon: LIBREDIVE_TEST_PADDOCK_BIN is
// the directory holding a darwin `paddock` binary.
func TestStartPaddock(t *testing.T) {
	bin := os.Getenv("LIBREDIVE_TEST_PADDOCK_BIN")
	if bin == "" {
		t.Skip("set LIBREDIVE_TEST_PADDOCK_BIN to a directory with paddock")
	}
	state := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := Start(ctx, bin, state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Start(ctx, bin, state); err == nil {
		t.Fatal("a second supervisor took the same state")
	}
	c, err := paddock.New(s.Endpoint, state, "/bin/true", state)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.List(ctx); err != nil {
		t.Fatal(err)
	}
	c.Close()
	group, socket := s.daemon.Process.Pid, s.socket
	s.Close()
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Fatal("socket left behind", err)
	}
	if err := syscall.Kill(-group, 0); err != syscall.ESRCH {
		t.Fatal("paddock still running", err)
	}
}

// TestPaddockStopsWhenAppIsKilled SIGKILLs an app process (this test binary
// as "crash-parent") and expects its paddock group gone within seconds.
func TestPaddockStopsWhenAppIsKilled(t *testing.T) {
	bin := os.Getenv("LIBREDIVE_TEST_PADDOCK_BIN")
	if bin == "" {
		t.Skip("set LIBREDIVE_TEST_PADDOCK_BIN to a directory with paddock")
	}
	app := exec.Command(os.Args[0], "crash-parent", bin, t.TempDir())
	out, err := app.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := app.Start(); err != nil {
		t.Fatal(err)
	}
	var group int
	if _, err := fmt.Fscan(out, &group); err != nil || group <= 0 {
		app.Process.Kill()
		t.Fatal("no paddock group", err)
	}
	if err := syscall.Kill(-group, 0); err != nil {
		t.Fatal("paddock not running", err)
	}
	app.Process.Kill() // SIGKILL: no deferred cleanup runs
	app.Wait()
	for range 80 {
		if syscall.Kill(-group, 0) == syscall.ESRCH {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	syscall.Kill(-group, syscall.SIGKILL)
	t.Fatal("paddock outlived the killed app")
}

// fakePaddock starts an "agent" in its own process group, as paddock does,
// writes its pid, and on SIGINT stops it (cooperative) or ignores SIGINT.
const fakePaddock = `#!/bin/sh
perl -e 'setpgrp(0,0); exec "sleep","300"' &
echo $! > "$1"
if [ "$2" = cooperative ]; then trap 'kill -TERM -- -$(cat "$1"); exit 0' INT; else trap '' INT; fi
while :; do sleep 0.2; done
`

// TestGuardStopsAgents closes a guard's lifeline, as the kernel does when the
// app dies, and expects the agent's own process group gone: right away when
// paddock cleans up on SIGINT, after the 10 s fallback when it does not.
func TestGuardStopsAgents(t *testing.T) {
	for _, mode := range []string{"cooperative", "stubborn"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			script := filepath.Join(dir, "paddock")
			if err := os.WriteFile(script, []byte(fakePaddock), 0700); err != nil {
				t.Fatal(err)
			}
			pidFile := filepath.Join(dir, "agent.pid")
			r, w, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			guard := exec.Command(os.Args[0], "paddock-guard", script, pidFile, mode)
			guard.ExtraFiles = []*os.File{r}
			guard.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := guard.Start(); err != nil {
				t.Fatal(err)
			}
			r.Close()
			// Wait for the pid and for its own group: the child calls setpgrp
			// just after the script has written $!.
			var agent int
			for range 150 {
				if b, err := os.ReadFile(pidFile); err == nil {
					if agent, _ = strconv.Atoi(strings.TrimSpace(string(b))); agent > 0 && syscall.Kill(-agent, 0) == nil {
						break
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
			if agent <= 0 || syscall.Kill(-agent, 0) != nil {
				t.Fatal("agent did not start")
			}
			w.Close() // the app is gone
			guard.Wait()
			for range 20 {
				if syscall.Kill(-agent, 0) == syscall.ESRCH {
					return
				}
				time.Sleep(100 * time.Millisecond)
			}
			syscall.Kill(-agent, syscall.SIGKILL)
			t.Fatal("agent outlived the app")
		})
	}
}

// TestMain also serves the child roles: the guard (as the real binary's
// `paddock-guard`) and an app that starts paddock and waits to be killed.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "paddock-guard":
			if err := Guard(os.Args[2:]); err != nil {
				os.Exit(1)
			}
			os.Exit(0)
		case "crash-parent":
			s, err := Start(context.Background(), os.Args[2], os.Args[3])
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			fmt.Println(s.daemon.Process.Pid)
			select {}
		}
	}
	os.Exit(m.Run())
}
