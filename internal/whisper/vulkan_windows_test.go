package whisper

import (
	"context"
	"errors"
	"testing"
)

type fakeDecoder struct{ failed, closed bool }

func (d *fakeDecoder) close() { d.closed = true }
func (d *fakeDecoder) transcribe(audio []byte) (string, error) {
	if d.failed {
		return "", errors.New("device lost")
	}
	return string(audio), nil
}

func TestVulkanFallback(t *testing.T) {
	for _, stage := range []string{"probe", "init", "decode", "ok"} {
		t.Run(stage, func(t *testing.T) {
			cpu, gpu := &fakeDecoder{}, &fakeDecoder{failed: stage == "decode"}
			starts := 0
			s, err := openSession(t.Context(), "model", stage != "probe", func(ctx context.Context, path string, useGPU bool) (decoder, error) {
				starts++
				if !useGPU {
					return cpu, nil
				}
				if stage == "init" {
					return nil, errors.New("init failed")
				}
				return gpu, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			defer s.close()
			for _, pcm := range []string{"first", "next"} {
				text, err := s.transcribe([]byte(pcm))
				if err != nil || text != pcm || s.gpu != (stage == "ok") {
					t.Fatal(text, err, s.gpu)
				}
			}
			if starts != map[string]int{"probe": 1, "init": 2, "decode": 2, "ok": 1}[stage] || gpu.closed != (stage == "decode") {
				t.Fatal(starts, gpu.closed)
			}
		})
	}
}
