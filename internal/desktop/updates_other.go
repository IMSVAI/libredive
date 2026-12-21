//go:build !darwin

package desktop

import (
	"context"
	"net/http"

	"github.com/IMSVAI/libredive/internal/updater"
)

// newUpdates is the Windows updater: download, verify and run the setup.
func newUpdates(state string, quit func()) (interface {
	http.Handler
	Run(context.Context)
}, []string) {
	return updater.New(state, quit), []string{"GET /api/updates", "POST /api/updates/check", "POST /api/updates/channel", "POST /api/updates/apply"}
}
