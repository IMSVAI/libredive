//go:build !windows

package localipc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
)

// Dir holds the sockets. A unix socket path is limited to about 104 bytes,
// so names are hashed into a short per-user directory.
func Dir() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(base, "libredive", "ipc")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	// MkdirAll keeps an existing directory's mode; never share it.
	return dir, os.Chmod(dir, 0700)
}

func path(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(name))
	p := filepath.Join(dir, hex.EncodeToString(sum[:8])+".sock")
	if len(p) >= 104 {
		return "", errors.New("socket path too long: " + p)
	}
	return p, nil
}

type listener struct {
	net.Listener
	path string
}

// Close removes the socket file as well, unless another listener replaced it.
func (l *listener) Close() error {
	err := l.Listener.Close()
	_ = os.Remove(l.path)
	return err
}

// Listen opens a unix socket for name, mode 0600 in a 0700 directory.
// bufferSize is a Windows pipe setting and is ignored here.
func Listen(name string, bufferSize int32) (net.Listener, error) {
	p, err := path(name)
	if err != nil {
		return nil, err
	}
	_ = os.Remove(p) // a stale socket from a crashed process
	l, err := net.Listen("unix", p)
	if err != nil {
		return nil, err
	}
	l.(*net.UnixListener).SetUnlinkOnClose(false)
	if err = os.Chmod(p, 0600); err != nil {
		l.Close()
		return nil, err
	}
	return &listener{l, p}, nil
}

// Dial connects to a socket opened by Listen.
func Dial(ctx context.Context, name string) (net.Conn, error) {
	p, err := path(name)
	if err != nil {
		return nil, err
	}
	var d net.Dialer
	return d.DialContext(ctx, "unix", p)
}
