package whisper

import (
	"context"
	"time"
)

// A slot belongs to the store while idle and to exactly one socket while
// checked out. Only the owner may close it. done publishes the decode result.
type warmSlot struct {
	cancel context.CancelFunc
	done   chan struct{}
	worker *sessionWorker
	timer  *time.Timer
}

func (p *warmSlot) preparing() bool {
	if p == nil {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *warmSlot) discard() {
	p.cancel()
	go func() {
		<-p.done
		if p.worker != nil {
			p.worker.close()
		}
	}()
}

func (s *Store) preparing() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.warm.preparing() || s.inUse.preparing()
}

// All Locked methods run under Store.mu. Timer identity protects a worker
// checked out and returned while an old expiry callback waited for the lock.
func (s *Store) expireLocked(p *warmSlot) {
	var timer *time.Timer
	timer = time.AfterFunc(s.idle, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.warm == p && p.timer == timer {
			s.dropLocked()
		}
	})
	p.timer = timer
}
func (s *Store) dropLocked() {
	if p := s.warm; p != nil {
		s.warm = nil
		if p.timer != nil {
			p.timer.Stop()
		}
		p.discard()
	}
}

func (s *Store) prepareLocked() {
	if (s.provider.Provider != "" && s.provider.Provider != "local") || s.startGPU == nil || s.life.Err() != nil || s.recording || s.warm != nil {
		return
	}
	m := s.find(s.cat.Active)
	if m == nil || !s.installed(m) {
		return
	}
	path := s.path(m)
	ctx, cancel := context.WithCancel(s.life)
	p := &warmSlot{cancel: cancel, done: make(chan struct{})}
	s.warm = p
	go func() {
		// Run the actual inference pipeline to compile shaders. Never forward
		// synthetic results to VAD or chat. No microphone access is involved.
		d, err := s.startGPU(ctx, path, true)
		if err == nil {
			if _, err = d.transcribe(make([]byte, bytesPerSecond)); err == nil {
				p.worker = &sessionWorker{ctx: ctx, model: path, current: d, gpu: true, start: startWorker}
			} else {
				d.close()
			}
		}
		close(p.done)
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.warm == p && p.timer == nil {
			s.expireLocked(p)
		}
	}()
}

func (s *Store) checkoutLocked() *warmSlot {
	s.prepareLocked()
	s.recording = true
	p := s.warm
	s.inUse = p
	s.warm = nil
	if p != nil && p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
	return p
}

func (s *Store) release(p *warmSlot, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.recording = false
	s.inUse = nil
	if p != nil {
		if !p.preparing() && p.worker != nil && p.worker.gpu && p.worker.ctx.Err() == nil && id == s.cat.Active {
			s.warm = p
			s.expireLocked(p)
		} else {
			p.discard()
		}
	}
	if id != s.cat.Active {
		s.prepareLocked()
	}
}
