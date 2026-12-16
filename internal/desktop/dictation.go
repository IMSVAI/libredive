package desktop

import (
	"context"
	"github.com/IMSVAI/libredive/internal/whisper"
	"net/http"
)

func (b *Backend) RegisterDictationRoutes(m *http.ServeMux) {
	ctx, cancel := context.WithCancel(context.Background())
	b.closeVoice = cancel
	whisper.New(b.StateDir()).Register(ctx, m)
}
func (b *Backend) Close() {
	if b.helpers != nil {
		b.helpers.close()
	}
	b.SetCursorHandler(nil)
	b.SetInterfaceReplyHandler(nil)
	if b.closeUpdates != nil {
		b.closeUpdates()
	}
	if b.closeVoice != nil {
		b.closeVoice()
	}
}
