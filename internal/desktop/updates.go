package desktop

import (
	"context"
	"net/http"
)

// RegisterUpdateRoutes installs only the updater API on the authenticated app mux.
func (b *Backend) RegisterUpdateRoutes(m *http.ServeMux, quit func()) {
	u, routes := newUpdates(b.StateDir(), quit)
	for _, pattern := range routes {
		m.Handle(pattern, u)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	b.closeUpdates = func() { cancel(); <-done }
	go func() { defer close(done); u.Run(ctx) }()
}
