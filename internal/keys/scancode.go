package keys

import (
	"fmt"
	"strings"

	"github.com/IMSVAI/libredive/internal/rfb"
)

// IME is the state of the Korean input method when typing starts.
type IME string

const (
	IMEEnglish IME = "english"
	IMEKorean  IME = "korean"
)

// Scancode types text as real key presses on a US layout, the way a person
// at the keyboard would: ASCII as its key (upper case and symbols with
// Shift, which the server adds itself from the layout), and Hangul as
// two-set (두벌식) jamo keys after switching the IME with the Hangul key.
// toggle is the keysym that switches the IME (rfb.KeyHangul by default;
// right Alt on some Korean keyboards). It returns the keystrokes and the IME
// state at the end.
func Scancode(text string, start IME, toggle uint32) ([]rfb.KeyStroke, IME, error) {
	if toggle == 0 {
		toggle = rfb.KeyHangul
	}
	state := start
	var out []rfb.KeyStroke
	tap := func(k uint32) {
		out = append(out, rfb.KeyStroke{Keysym: k, Down: true}, rfb.KeyStroke{Keysym: k, Down: false})
	}
	want := func(s IME) {
		if state != s {
			tap(toggle)
			state = s
		}
	}
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		switch {
		case r == '\n' || r == '\t':
			tap(Keysym(r))
		case r == ' ':
			tap(' ') // space works in either IME state
		case r > 0x20 && r < 0x7f:
			want(IMEEnglish)
			tap(uint32(r))
		default:
			seq, ok := hangulKeys(r)
			if !ok {
				return nil, state, fmt.Errorf("character %q cannot be typed in scancode mode; use unicode or clipboard", r)
			}
			want(IMEKorean)
			for _, c := range seq {
				tap(uint32(c))
			}
		}
	}
	return out, state, nil
}

var (
	choKeys  = []string{"r", "R", "s", "e", "E", "f", "a", "q", "Q", "t", "T", "d", "w", "W", "c", "z", "x", "v", "g"}
	jungKeys = []string{"k", "o", "i", "O", "j", "p", "u", "P", "h", "hk", "ho", "hl", "y", "n", "nj", "np", "nl", "b", "m", "ml", "l"}
	jongKeys = []string{"", "r", "R", "rt", "s", "sw", "sg", "e", "f", "fr", "fa", "fq", "ft", "fx", "fv", "fg", "a", "q", "qt", "t", "T", "d", "w", "c", "z", "x", "v", "g"}
	// Compatibility jamo U+3131..U+3163 typed on their own.
	compatKeys = []string{
		"r", "R", "rt", "s", "sw", "sg", "e", "E", "f", "fr", "fa", "fq", "ft", "fx", "fv", "fg", "a", "q", "Q", "qt", "t", "T", "d", "w", "W", "c", "z", "x", "v", "g",
		"k", "o", "i", "O", "j", "p", "u", "P", "h", "hk", "ho", "hl", "y", "n", "nj", "np", "nl", "b", "m", "ml", "l",
	}
)

func hangulKeys(r rune) (string, bool) {
	switch {
	case r >= 0xac00 && r <= 0xd7a3:
		i := int(r - 0xac00)
		cho, jung, jong := i/(21*28), i/28%21, i%28
		return choKeys[cho] + jungKeys[jung] + jongKeys[jong], true
	case r >= 0x3131 && r <= 0x3163:
		return compatKeys[r-0x3131], true
	}
	return "", false
}
