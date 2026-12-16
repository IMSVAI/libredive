package paddock

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/Microsoft/go-winio"
)

// dialer accepts only a local named pipe endpoint, npipe:////./pipe/<name>.
func dialer(endpoint string) (func(context.Context) (net.Conn, error), error) {
	name, ok := strings.CutPrefix(endpoint, "npipe:////./pipe/")
	if !ok || name == "" || strings.ContainsAny(name, "/\\") {
		return nil, errors.New("expected a local named pipe endpoint")
	}
	return func(ctx context.Context) (net.Conn, error) {
		return winio.DialPipeContext(ctx, "\\\\.\\pipe\\"+name)
	}, nil
}
