// Package macdesk is macOS self-control for the MCP desktop tools: it
// captures the main display with ScreenCaptureKit and injects input with
// CGEvent, in the same method set the Windows VNC client offers, so the
// tool logic in internal/mcp is shared. It uses purego, not cgo.
//
// The CoreGraphics, permission and capture code is ported from imrs
// apps/imrs-desktop (screen_darwin.go, capture_darwin.go).
package macdesk

import "fmt"

// Event flag masks (CGEventFlags).
const (
	flagShift   = 0x00020000
	flagControl = 0x00040000
	flagOption  = 0x00080000
	flagCommand = 0x00100000
)

// macKey is a macOS virtual key code (Carbon kVK_*) on an ANSI US layout,
// with the Shift needed to produce the keysym's character.
type macKey struct {
	code  uint16
	shift bool
}

// modifier flags by key code.
var modifierFlags = map[uint16]uint64{
	56: flagShift, 60: flagShift, 59: flagControl, 62: flagControl,
	58: flagOption, 61: flagOption, 55: flagCommand, 54: flagCommand,
}

var namedKeys = map[uint32]uint16{
	0xff0d: 36, 0xff09: 48, 0xff1b: 53, 0xff08: 51, 0xffff: 117, 0xff63: 114,
	0xff50: 115, 0xff57: 119, 0xff55: 116, 0xff56: 121,
	0xff51: 123, 0xff52: 126, 0xff53: 124, 0xff54: 125, 0x20: 49,
	0xffe5: 57,
	0xffe1: 56, 0xffe2: 60, 0xffe3: 59, 0xffe4: 62, 0xffe9: 58, 0xffea: 61,
	0xffeb: 55, 0xffec: 54, 0xffe7: 55, // Super and Meta are Command
}

// F1..F20.
var functionKeys = []uint16{122, 120, 99, 118, 96, 97, 98, 100, 101, 109, 103, 111, 105, 107, 113, 106, 64, 79, 80, 90}

var asciiKeys = func() map[rune]macKey {
	m := map[rune]macKey{}
	plain := map[rune]uint16{
		'a': 0, 's': 1, 'd': 2, 'f': 3, 'h': 4, 'g': 5, 'z': 6, 'x': 7, 'c': 8, 'v': 9, 'b': 11,
		'q': 12, 'w': 13, 'e': 14, 'r': 15, 'y': 16, 't': 17, '1': 18, '2': 19, '3': 20, '4': 21,
		'6': 22, '5': 23, '=': 24, '9': 25, '7': 26, '-': 27, '8': 28, '0': 29, ']': 30, 'o': 31,
		'u': 32, '[': 33, 'i': 34, 'p': 35, 'l': 37, 'j': 38, '\'': 39, 'k': 40, ';': 41,
		'\\': 42, ',': 43, '/': 44, 'n': 45, 'm': 46, '.': 47, '`': 50,
	}
	for r, k := range plain {
		m[r] = macKey{code: k}
		if r >= 'a' && r <= 'z' {
			m[r-'a'+'A'] = macKey{code: k, shift: true}
		}
	}
	for shifted, base := range map[rune]rune{
		'!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7', '*': '8', '(': '9', ')': '0',
		'_': '-', '+': '=', '{': '[', '}': ']', '|': '\\', ':': ';', '"': '\'', '<': ',', '>': '.', '?': '/', '~': '`',
	} {
		m[shifted] = macKey{code: plain[base], shift: true}
	}
	return m
}()

// keyFor maps a keysym from internal/keys to a Mac key. Unicode keysyms
// (0x01000000 | code point) have no key; callers type them as text.
func keyFor(keysym uint32) (macKey, error) {
	if k, ok := namedKeys[keysym]; ok {
		return macKey{code: k}, nil
	}
	if keysym >= 0xffbe && keysym < 0xffbe+uint32(len(functionKeys)) {
		return macKey{code: functionKeys[keysym-0xffbe]}, nil
	}
	if k, ok := asciiKeys[rune(keysym)]; ok && keysym < 0x80 {
		return k, nil
	}
	switch keysym {
	case 0xff31, 0xff34:
		return macKey{}, fmt.Errorf("the Hangul/Hanja key does not exist on a Mac; switch the input source with the shortcut set in System Settings > Keyboard, or use unicode or clipboard mode")
	}
	return macKey{}, fmt.Errorf("no Mac key for keysym %#x", keysym)
}

// isUnicode reports a keysym that carries a character instead of a key.
func isUnicode(keysym uint32) (rune, bool) {
	if keysym&0xff000000 == 0x01000000 {
		return rune(keysym & 0x00ffffff), true
	}
	return 0, false
}
