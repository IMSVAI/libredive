package main

import (
	"context"
	"github.com/IMSVAI/libredive/internal/vncserver"
	"os"
	"path/filepath"
	"time"
)

// Closing the notice skips the check. Only Next starts the temporary server.
func (in *installer) startFirewall() {
	if in.stop == nil {
		in.stop = in.probe()
	}
}
func (in *installer) stopFirewall() {
	if in.stop != nil {
		in.stop()
		in.stop = nil
	}
}
func firewallStep(dir, local string) func() {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	done := make(chan struct{})
	go func() {
		defer close(done)
		state := filepath.Join(local, "libredive")
		if os.MkdirAll(state, 0700) != nil {
			return
		}
		tmp, err := os.MkdirTemp(state, "setup-")
		if err != nil {
			return
		}
		defer os.Remove(tmp)
		defer os.Remove(filepath.Join(tmp, "ultravnc.ini"))
		defer os.Remove(filepath.Join(tmp, "vnc.json"))
		server, e := vncserver.Start(ctx, filepath.Join(dir, "ultravnc", "winvnc.exe"), tmp)
		if e != nil {
			return
		}
		<-ctx.Done()
		server.Stop()
	}()
	return func() { cancel(); <-done }
}
