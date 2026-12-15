package whisper

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Store) Register(ctx context.Context, m *http.ServeMux) {
	if usableVulkan() {
		s.mu.Lock()
		s.life = ctx
		s.idle = 3 * time.Minute
		s.startGPU = startWorker
		s.prepareLocked()
		s.mu.Unlock()
		context.AfterFunc(ctx, func() { s.mu.Lock(); defer s.mu.Unlock(); s.dropLocked() })
	}
	m.HandleFunc("GET /api/settings/whisper/provider", s.providerSettings)
	m.HandleFunc("POST /api/settings/whisper/provider", s.providerSettings)
	m.HandleFunc("GET /api/settings/whisper/models", func(w http.ResponseWriter, r *http.Request) { reply(w, s.List()) })
	m.HandleFunc("GET /api/dictation", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		p := s.provider
		s.mu.Unlock()
		if p.Provider != "" && p.Provider != "local" {
			reply(w, frame{"available": p.valid(), "preparing": false})
			return
		}
		_, err := os.Stat(filepath.Join(runtimeDir(), "whisper.dll"))
		reply(w, frame{"available": err == nil && s.List().Active != "", "preparing": s.preparing()})
	})
	for pattern, action := range map[string]func(string) error{
		"POST /api/settings/whisper/models/{id}/download": func(id string) error {
			model, err := s.begin(id)
			if model != nil {
				go s.fetch(ctx, model, nil)
			}
			return err
		},
		"POST /api/settings/whisper/models/{id}/select": s.Select,
		"DELETE /api/settings/whisper/models/{id}":      s.Delete,
	} {
		m.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			if err := action(r.PathValue("id")); err != nil {
				http.Error(w, err.Error(), 409)
				return
			}
			w.WriteHeader(204)
		})
	}
	m.HandleFunc("GET /api/dictation/ws", func(w http.ResponseWriter, r *http.Request) { s.socket(ctx, w, r) })
}

func (s *Store) socket(parent context.Context, w http.ResponseWriter, r *http.Request) {
	c, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"dictation"}, CompressionMode: websocket.CompressionDisabled})
	if err != nil {
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(65536)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	stop := context.AfterFunc(parent, cancel)
	defer stop()
	emit := func(v frame) error {
		out, done := context.WithTimeout(ctx, 5*time.Second)
		defer done()
		return wsjson.Write(out, c, v)
	}
	s.mu.Lock()
	model := s.find(s.cat.Active)
	p := s.provider
	remote := p.Provider != "" && p.Provider != "local"
	if s.recording || (!remote && (model == nil || !s.installed(model))) {
		s.mu.Unlock()
		emit(frame{"type": "error", "message": "Select an installed model and close any other recording."})
		return
	}
	var path, id string
	if !remote {
		path = s.path(model)
		id = model.ID
	}
	slot := s.checkoutLocked()
	s.mu.Unlock()
	defer s.release(slot, id)
	type packet struct {
		kind websocket.MessageType
		data []byte
	}
	// Bound retained PCM to one minute. When inference falls behind, leave
	// subsequent frames in the transport instead of dropping audio or cancelling.
	queue := make(chan packet, 8192)
	drained := make(chan struct{}, 1)
	var queued atomic.Int64
	// Keep reading during inference so disconnect cancels the child immediately.
	go func() {
		defer cancel()
		for {
			kind, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			n := int64(len(data))
			for queued.Load()+n > 60*bytesPerSecond {
				select {
				case <-drained:
				case <-ctx.Done():
					return
				}
			}
			queued.Add(n)
			select {
			case queue <- packet{kind, data}:
			case <-ctx.Done():
				return
			}
		}
	}()
	var worker *sessionWorker
	if slot != nil {
		if slot.preparing() && emit(frame{"type": "preparing"}) != nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-slot.done:
		}
		worker = slot.worker
	}
	if worker == nil && !remote {
		worker, err = openSession(ctx, path, false, startWorker)
		if err == nil {
			defer worker.close()
		}
	}
	if err != nil {
		emit(frame{"type": "error", "message": err.Error()})
		return
	}
	st := stream{emit: emit}
	if remote {
		st.cloud, err = newCloud(ctx, p)
		if err != nil {
			emit(frame{"type": "error", "message": err.Error()})
			return
		}
		defer st.cloud.close()
	} else {
		st.decode = worker.transcribe
	}
	if err = emit(frame{"type": "ready"}); err != nil {
		return
	}
	if slot != nil && slot.worker != nil {
		st.decode = func(pcm []byte) (string, error) {
			stop := context.AfterFunc(ctx, slot.cancel)
			text, err := worker.transcribe(pcm)
			if !stop() {
				slot.cancel()
			}
			return text, err
		}
	}

	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if len(queue) == 0 {
				// Delay speculative partials on slow CPU models, including after GPU failure.
				if !remote && model.RAMBytes >= 2*gib && !worker.gpu {
					st.partialDelay = 4 * bytesPerSecond
				}
				err = st.partial()
			}
		case p := <-queue:
			queued.Add(-int64(len(p.data)))
			select {
			case drained <- struct{}{}:
			default:
			}
			if p.kind == websocket.MessageBinary {
				if len(p.data)%2 != 0 {
					err = errors.New("invalid PCM16 frame")
				} else {
					err = st.feed(p.data)
				}
			} else {
				var control struct{ Type string }
				if json.Unmarshal(p.data, &control) != nil {
					err = errors.New("invalid control")
				} else {
					switch control.Type {
					case "stop":
						return
					case "flush":
						err = st.finish("flush")
					default:
						err = errors.New("unknown control")
					}
				}
			}
		}
		if err != nil {
			message := "Whisper could not process the audio."
			if remote {
				switch err {
				case errNetwork, errAuth, errInput, errQuota:
					message = err.Error()
				default:
					message = errNetwork.Error()
				}
			}
			emit(frame{"type": "error", "message": message})
			return
		}
	}
}
