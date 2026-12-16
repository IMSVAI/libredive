package desktop

import (
	"crypto/rand"
	"net"
	"testing"

	"github.com/Microsoft/go-winio"
)

// listenPaddock is a stand-in daemon endpoint for paddock.New.
func listenPaddock(*testing.T) (net.Listener, string, error) {
	pipe := "libredive-test-" + rand.Text()
	ln, err := winio.ListenPipe(`\\.\pipe\`+pipe, nil)
	return ln, "npipe:////./pipe/" + pipe, err
}

const testProgram = "opencode.exe"
