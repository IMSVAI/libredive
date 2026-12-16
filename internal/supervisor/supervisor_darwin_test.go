package supervisor

import (
	"context"
	"os"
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
	pid, socket := s.daemon.Process.Pid, s.socket
	s.Close()
	if _, err := os.Stat(socket); !os.IsNotExist(err) {
		t.Fatal("socket left behind", err)
	}
	if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
		t.Fatal("paddock still running", err)
	}
}
