package whisper

import "context"

// Retry the exact failed PCM once on the independent CPU runtime. A failed
// Vulkan process is never reused for subsequent utterances on this socket.
type decoder interface {
	transcribe([]byte) (string, error)
	close()
}

type sessionWorker struct {
	ctx     context.Context
	model   string
	current decoder
	start   func(context.Context, string, bool) (decoder, error)
	gpu     bool
}

func openSession(ctx context.Context, model string, gpu bool, start func(context.Context, string, bool) (decoder, error)) (*sessionWorker, error) {
	s := &sessionWorker{ctx: ctx, model: model, gpu: gpu, start: start}
	var err error
	if s.gpu {
		s.current, err = start(ctx, model, true)
		if err == nil {
			return s, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.gpu = false
	}
	s.current, err = start(ctx, model, false)
	if err != nil {
		return nil, err
	}
	return s, nil
}
func (s *sessionWorker) close() {
	if s.current != nil {
		s.current.close()
	}
}
func (s *sessionWorker) transcribe(audio []byte) (string, error) {
	text, err := s.current.transcribe(audio)
	if err == nil || !s.gpu || s.ctx.Err() != nil {
		return text, err
	}
	s.current.close()
	s.gpu = false
	s.current, err = s.start(s.ctx, s.model, false)
	if err != nil {
		return "", err
	}
	return s.current.transcribe(audio)
}
