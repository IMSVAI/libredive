//go:build !windows

package paddock

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
)

// dialer accepts only a local unix socket endpoint, unix:///abs/path.sock,
// the form paddock's --host takes.
func dialer(endpoint string) (func(context.Context) (net.Conn, error), error) {
	path, ok := strings.CutPrefix(endpoint, "unix://")
	if !ok || !filepath.IsAbs(path) {
		return nil, errors.New("expected a local unix socket endpoint")
	}
	var d net.Dialer
	return func(ctx context.Context) (net.Conn, error) {
		return d.DialContext(ctx, "unix", path)
	}, nil
}
