package whisper

import (
	"encoding/binary"
	"math"
	"strings"
	"time"
)

// Port of Parrot b494f11 api/parrot/{vad,stt,session}.py. The adaptive
// energy detector runs in 512-sample windows regardless of worklet size.
type detector struct {
	floor               float64
	seen, voiced, quiet int
	speaking            bool
}

func (v *detector) feed(pcm []byte) (start, end bool) {
	var sum float64
	for i := 0; i < len(pcm); i += 2 {
		x := float64(int16(binary.LittleEndian.Uint16(pcm[i:]))) / 32768
		sum += x * x
	}
	rms := math.Sqrt(sum/512) + 1e-9
	v.seen++
	if v.seen <= 15 {
		// Cap initial calibration so speaking immediately does not mask the speaker.
		f := min(rms, 0.003)
		if v.seen == 1 {
			v.floor = f
		} else {
			v.floor = 0.9*v.floor + 0.1*f
		}
		if rms < 0.01 {
			return false, false
		}
	}
	if rms < 2.5*v.floor {
		v.floor = 0.995*v.floor + 0.005*rms
	}
	speech := rms >= 2.5*v.floor && rms/max(6*v.floor, 0.0001) >= 0.5
	if speech {
		v.quiet = 0
		v.voiced += 32
		if !v.speaking && v.voiced >= 200 {
			v.speaking = true
			start = true
		}
	} else if v.speaking {
		v.quiet += 32
		if v.quiet >= 600 {
			v.speaking = false
			v.voiced = 0
			v.quiet = 0
			end = true
		}
	} else {
		v.voiced = 0
	}
	return
}

// LocalAgreement-2 commits the common prefix of consecutive hypotheses.
type agreement struct {
	previous, committed []string
	last                string
	covered, seq        int
	settled             bool
}

func (a *agreement) update(text string, n int) {
	words := strings.Fields(text)
	i := 0
	for i < len(words) && i < len(a.previous) && words[i] == a.previous[i] {
		i++
	}
	a.settled = len(a.previous) > 0 && i == len(words)
	a.previous = words
	if i > len(a.committed) {
		a.committed = words[:i]
	}
	a.last = text
	a.covered = n
	a.seq++
}

type frame = map[string]any
type stream struct {
	cloud        *cloudSession
	decode       func([]byte) (string, error)
	emit         func(frame) error
	vad          detector
	tail, audio  []byte
	a            agreement
	prefix       string
	id           int
	last         time.Time
	partialDelay int
}

const bytesPerSecond = 32000

func (s *stream) feed(data []byte) error {
	s.tail = append(s.tail, data...)
	for len(s.tail) >= 1024 {
		chunk := s.tail[:1024]
		s.tail = s.tail[1024:]
		start, end := s.vad.feed(chunk)
		s.audio = append(s.audio, chunk...)
		if start {
			s.id++
			if err := s.emit(frame{"type": "speech.start", "utteranceId": s.id}); err != nil {
				return err
			}
		}
		if s.cloud != nil && s.cloud.Provider != "openai" && s.vad.speaking && len(s.audio)-s.cloud.sent >= 3072 {
			if err := s.partial(); err != nil {
				return err
			}
		}
		if end {
			if err := s.finish("pause"); err != nil {
				return err
			}
			continue
		}
		if !s.vad.speaking {
			// Keep enough pre-roll to include the onset, never decode idle room noise.
			if len(s.audio) > bytesPerSecond/2 {
				s.audio = s.audio[len(s.audio)-bytesPerSecond/2:]
			}
		} else if len(s.audio)+1023 >= 30*bytesPerSecond {
			// Preserve long speech as one send until an actual pause.
			text, err := s.finalText()
			if err != nil {
				return err
			}
			s.prefix = strings.TrimSpace(s.prefix + " " + text)
			s.audio = nil
			s.a = agreement{}
		}
	}
	return nil
}
func (s *stream) partial() error {
	if s.cloud != nil {
		if !s.vad.speaking || s.cloud.Provider == "openai" || len(s.audio) == 0 {
			return nil
		}
		text, err := s.cloud.push(s.audio, false)
		if err != nil || text == s.a.last {
			return err
		}
		s.a.last = text
		s.a.seq++
		return s.emit(frame{"type": "partial", "utteranceId": s.id, "seq": s.a.seq, "text": strings.TrimSpace(s.prefix + " " + text), "stable": s.prefix})
	}
	if !s.vad.speaking || len(s.audio) < max(bytesPerSecond/2, s.partialDelay) || time.Since(s.last) < 400*time.Millisecond {
		return nil
	}
	s.last = time.Now()
	text, err := s.transcript()
	if err != nil {
		return err
	}
	if text == "" {
		// A later silence hypothesis invalidates a settled partial.
		s.a.settled = false
		s.a.previous = nil
		if s.a.last == "" {
			return nil
		}
		s.a = agreement{seq: s.a.seq}
	}
	s.a.update(text, len(s.audio))
	return s.emit(frame{"type": "partial", "utteranceId": s.id, "seq": s.a.seq, "text": strings.TrimSpace(s.prefix + " " + text), "stable": strings.TrimSpace(s.prefix + " " + strings.Join(s.a.committed, " "))})
}
func (s *stream) finalText() (string, error) {
	if s.cloud != nil {
		if len(s.audio) == 0 {
			return "", nil
		}
		return s.cloud.push(s.audio, true)
	}
	if s.a.settled && s.a.last != "" && len(s.audio)-s.a.covered <= 1200*32 {
		return s.a.last, nil
	}
	if len(s.audio) < bytesPerSecond/10 {
		return "", nil
	}
	return s.transcript()
}
func (s *stream) transcript() (string, error) {
	text, err := s.decode(s.audio)
	return SpeechText(text), err
}
func (s *stream) finish(reason string) error {
	if reason == "flush" {
		s.audio = append(s.audio, s.tail...)
		s.tail = nil
		if !s.vad.speaking {
			s.id++
			if err := s.emit(frame{"type": "speech.start", "utteranceId": s.id}); err != nil {
				return err
			}
			if s.vad.voiced == 0 {
				s.audio = nil
			}
		}
	}
	text, err := s.finalText()
	if err != nil {
		return err
	}
	text = strings.TrimSpace(s.prefix + " " + text)
	s.audio = nil
	s.prefix = ""
	s.a = agreement{}
	s.last = time.Time{}
	s.vad.speaking = false
	s.vad.voiced = 0
	s.vad.quiet = 0
	return s.emit(frame{"type": "final", "reason": reason, "utteranceId": s.id, "text": text})
}
