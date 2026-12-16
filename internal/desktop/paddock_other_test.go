//go:build !windows

package desktop

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

// listenPaddock is a stand-in daemon endpoint for paddock.New. The socket
// directory is short: a unix socket path is limited to about 104 bytes.
func listenPaddock(t *testing.T) (net.Listener, string, error) {
	dir, err := os.MkdirTemp("", "ld")
	if err != nil {
		return nil, "", err
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "p.sock")
	ln, err := net.Listen("unix", path)
	return ln, "unix://" + path, err
}

const testProgram = "opencode"
