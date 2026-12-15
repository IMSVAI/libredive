package whisper

import "testing"

func TestSpeechText(t *testing.T) {
	for in, want := range map[string]string{
		"[BLANK_AUDIO]": "", "[MUSIC] (scissors snipping)": "", "(keyboard clicking)": "", "(keyboard clacking) ...": "", "**door closes** *tap*": "", "♪ … !": "", "【음악】（키보드 소리）": "",
		"Open [MUSIC] Edge (keyboard clicking).": "Open Edge.",
		"[BLANK_AUDIO] 엣지 *타자 소리* 열어 줘":          "엣지 열어 줘",
		"* keyboard clicking *":                  "", "* 키보드 소리 * 열어": "열어",
		"123": "123", "2 * 3 * 4": "2 * 3 * 4", "안녕!": "안녕!",
	} {
		if got := SpeechText(in); got != want {
			t.Errorf("%q => %q, want %q", in, got, want)
		}
	}
}
func TestCueFinal(t *testing.T) {
	for _, reason := range []string{"pause", "flush"} {
		var frames []frame
		result := "(keyboard clacking)"
		s := stream{audio: make([]byte, bytesPerSecond), vad: detector{speaking: true}, decode: func([]byte) (string, error) { return result, nil }, emit: func(f frame) error { frames = append(frames, f); return nil }}
		if err := s.partial(); err != nil || len(frames) != 0 {
			t.Fatal(err, frames)
		}
		if err := s.finish(reason); err != nil || len(frames) != 1 || frames[0]["text"] != "" || frames[0]["reason"] != reason {
			t.Fatal(err, frames)
		}
		s.audio = make([]byte, bytesPerSecond)
		s.vad.speaking = true
		result = "Hi [MUSIC] there"
		if err := s.partial(); err != nil || frames[1]["text"] != "Hi there" {
			t.Fatal(err, frames)
		}
		if err := s.finish(reason); err != nil || frames[2]["text"] != "Hi there" {
			t.Fatal(err, frames)
		}
	}
}
