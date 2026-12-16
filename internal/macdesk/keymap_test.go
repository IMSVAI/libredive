package macdesk

import (
	"testing"

	"github.com/IMSVAI/libredive/internal/keys"
)

func TestChordKeys(t *testing.T) {
	for spec, want := range map[string][]macKey{
		"cmd+v":          {{code: 55}, {code: 9}},
		"win+shift+a":    {{code: 55}, {code: 56}, {code: 0, shift: true}},
		"ctrl+alt+esc":   {{code: 59}, {code: 58}, {code: 53}},
		"F5":             {{code: 96}},
		"shift+tab":      {{code: 56}, {code: 48}},
		"ctrl+shift+esc": {{code: 59}, {code: 56}, {code: 53}},
	} {
		syms, err := keys.Chord(spec)
		if err != nil {
			t.Fatal(spec, err)
		}
		for i, s := range syms {
			got, err := keyFor(s)
			if err != nil || got != want[i] {
				t.Fatalf("%s[%d] = %v %v, want %v", spec, i, got, err, want[i])
			}
		}
	}
	if _, err := keyFor(0xff31); err == nil {
		t.Fatal("hangul key should be unsupported")
	}
}

func TestScancodeASCII(t *testing.T) {
	strokes, _, err := keys.Scancode("Hi! a_b\n", keys.IMEEnglish, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range strokes {
		if _, err := keyFor(s.Keysym); err != nil {
			t.Fatal(err)
		}
	}
	if k, _ := keyFor('!'); k != (macKey{code: 18, shift: true}) {
		t.Fatal(k)
	}
}
