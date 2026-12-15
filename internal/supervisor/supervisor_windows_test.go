package supervisor

import (
	"context"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/vncserver"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPrivateServers(t *testing.T) {
	bin := os.Getenv("LIBREDIVE_TEST_BIN")
	if bin == "" {
		t.Skip("set LIBREDIVE_TEST_BIN to the directory containing the test binaries")
	}
	state := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s, err := Start(ctx, bin, state)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if other, e := Start(ctx, bin, state); e == nil {
		other.Close()
		t.Fatal("concurrent GUI allowed")
	}
	c, err := paddock.New(s.Endpoint, state, filepath.Join(bin, "libredive.exe"), state)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if l, e := c.List(ctx); e != nil || len(l) != 0 {
		t.Fatal("expected empty private daemon", e)
	}
	info, err := vncserver.ReadInfo(state)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(info.PID))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	s.Close()
	if status, e := windows.WaitForSingleObject(h, 5000); e != nil || status != windows.WAIT_OBJECT_0 {
		t.Fatal("winvnc still running", e)
	}
	if _, e := os.Stat(filepath.Join(state, "vnc.json")); !os.IsNotExist(e) {
		t.Fatal("stale vnc.json")
	}
	if _, e := c.List(ctx); e == nil {
		t.Fatal("paddock still running")
	}
}
