// Package keys turns text and key names into RFB keysym sequences.
package keys

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/IMSVAI/libredive/internal/rfb"
)

var named = map[string]uint32{
	"enter": 0xff0d, "return": 0xff0d, "tab": 0xff09, "esc": 0xff1b, "escape": 0xff1b,
	"backspace": 0xff08, "delete": 0xffff, "del": 0xffff, "insert": 0xff63, "ins": 0xff63,
	"home": 0xff50, "end": 0xff57, "pageup": 0xff55, "pgup": 0xff55, "pagedown": 0xff56, "pgdn": 0xff56,
	"left": 0xff51, "up": 0xff52, "right": 0xff53, "down": 0xff54, "space": 0x20,
	"printscreen": 0xff61, "prtsc": 0xff61, "menu": 0xff67, "apps": 0xff67,
	"capslock": 0xffe5, "numlock": 0xff7f, "scrolllock": 0xff14, "pause": 0xff13,
	"hangul": rfb.KeyHangul, "hanja": rfb.KeyHanja,
	"ctrl": rfb.KeyControl, "control": rfb.KeyControl, "shift": rfb.KeyShift,
	"alt": rfb.KeyAlt, "win": rfb.KeySuper, "super": rfb.KeySuper, "meta": rfb.KeySuper, "cmd": rfb.KeySuper,
	"ralt": 0xffea, "rctrl": 0xffe4, "rshift": 0xffe2,
}

// Chord parses a key chord such as "ctrl+shift+esc", "win+r", or "F5".
// With shift in the chord a letter is sent upper case, because UltraVNC maps
// a lower-case keysym to an unshifted key and releases a held Shift.
func Chord(spec string) ([]uint32, error) {
	parts := strings.Split(strings.TrimSpace(spec), "+")
	if spec == "+" || strings.HasSuffix(spec, "++") {
		parts = append(parts[:len(parts)-2], "+")
	}
	shift := false
	var out []uint32
	for _, p := range parts {
		name := strings.ToLower(strings.TrimSpace(p))
		if name == "" {
			return nil, fmt.Errorf("empty key in %q", spec)
		}
		if name == "shift" {
			shift = true
		}
		if k, ok := named[name]; ok {
			out = append(out, k)
			continue
		}
		if len(name) >= 2 && name[0] == 'f' {
			var n int
			if _, err := fmt.Sscanf(name[1:], "%d", &n); err == nil && n >= 1 && n <= 24 {
				out = append(out, uint32(0xffbe+n-1))
				continue
			}
		}
		r := []rune(strings.TrimSpace(p))
		if len(r) != 1 {
			return nil, fmt.Errorf("unknown key %q", p)
		}
		ch := r[0]
		if shift && ch >= 'a' && ch <= 'z' {
			ch = unicode.ToUpper(ch)
		}
		out = append(out, Keysym(ch))
	}
	return out, nil
}

// Keysym is the keysym for a character: Latin-1 directly, the rest as
// Unicode keysyms (0x01000000 | code point).
func Keysym(r rune) uint32 {
	switch r {
	case '\n':
		return 0xff0d
	case '\t':
		return 0xff09
	}
	if r < 256 {
		return uint32(r)
	}
	return 0x01000000 | uint32(r)
}

// Unicode types every character as one key press. Latin-1 printable
// characters go through the server's keyboard layout; everything else is a
// Unicode keysym, which UltraVNC injects with KEYEVENTF_UNICODE when
// EnableUnicodeInput is on. ASCII is sent as Unicode keysyms too, so a
// non-US layout cannot change it.
func Unicode(text string) ([]rfb.KeyStroke, error) {
	var out []rfb.KeyStroke
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		var k uint32
		switch {
		case r == '\n' || r == '\t':
			k = Keysym(r)
		case unicode.IsControl(r) || r == unicode.ReplacementChar:
			return nil, fmt.Errorf("unsupported character %U", r)
		case r > 0xffff:
			return nil, fmt.Errorf("character %U is outside the BMP; use clipboard mode", r)
		default:
			k = 0x01000000 | uint32(r)
		}
		out = append(out, rfb.KeyStroke{Keysym: k, Down: true}, rfb.KeyStroke{Keysym: k, Down: false})
	}
	return out, nil
}
