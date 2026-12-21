package desktop

import (
	"context"
	"net/http"

	"github.com/IMSVAI/libredive/internal/updater"
)

// newUpdates on macOS only checks GitHub Releases (daily, can be turned off)
// and opens the release page; the dmg is installed by hand.
func newUpdates(state string, _ func()) (interface {
	http.Handler
	Run(context.Context)
}, []string) {
	return updater.NewMac(state), []string{"GET /api/updates", "POST /api/updates/check", "POST /api/updates/channel", "POST /api/updates/apply", "POST /api/updates/auto"}
}
