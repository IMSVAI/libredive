package desktop

import (
	"context"
	"net/http"

	"github.com/IMSVAI/libredive/internal/updater"
)

// RegisterUpdateRoutes installs only the updater API on the authenticated app mux.
func (b *Backend) RegisterUpdateRoutes(m *http.ServeMux, quit func()) {
	u := updater.New(b.StateDir(), quit)
	for _, pattern := range []string{"GET /api/updates", "POST /api/updates/check", "POST /api/updates/channel", "POST /api/updates/apply"} {
		m.Handle(pattern, u)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	b.closeUpdates = func() { cancel(); <-done }
	go func() { defer close(done); u.Run(ctx) }()
}
