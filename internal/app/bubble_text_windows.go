package app

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	inlineMarkers = strings.NewReplacer("**", "", "`", "", "\r", "")
	heading       = regexp.MustCompile(`(?m)^[ \t]*#{1,6}[ \t]+`)
	inlineLink    = regexp.MustCompile(`!?\[([^\]\n]*)\]\((?:[^()\n]|\([^()\n]*\))*\)`)
	bullet        = regexp.MustCompile(`(?m)^[ \t]*\*[ \t]+`)
	emphasis      = regexp.MustCompile(`\*([^*\n]+)\*`)
)

func plainReply(raw string) string {
	text := strings.ReplaceAll(raw, "\x00", "")
	text = heading.ReplaceAllString(text, "")
	text = inlineLink.ReplaceAllString(text, "$1")
	text = bullet.ReplaceAllString(text, "• ")
	text = inlineMarkers.Replace(text)
	return strings.TrimSpace(emphasis.ReplaceAllString(text, "$1"))
}

// Keep the original stream separate from the measured preview. A wider
// work area or an expired neighbour can make more of the reply visible.
func (m *bubble) fit(width, height int) (int, int) {
	o := m.window
	if m.fitWidth == width && m.fitHeight == height && o.surface.dc != 0 && o.surface.text == o.text {
		return o.surface.width, o.surface.height
	}
	m.fitWidth, m.fitHeight = width, height
	padX, padY := 2*int(o.px(14)), 2*int(o.px(11))
	width = max(width, padX+1)
	dc, _, _ := user32.NewProc("GetDC").Call(o.hwnd)
	defer user32.NewProc("ReleaseDC").Call(o.hwnd, dc)
	measure := func(text string) (int, int) {
		o.text = text
		r := winRect{Right: int32(width - padX)}
		o.drawText(dc, &r, 0x400) // DT_CALCRECT with the paint font and DT_WORDBREAK
		w := int(r.Right) + padX
		// Keep the measured wrapping width for multi-line text. Narrowing it to
		// the longest line can reflow punctuation when DrawText paints it.
		if w < width {
			check := winRect{Right: r.Right}
			o.drawText(dc, &check, 0x400)
			if check.Bottom != r.Bottom || check.Right > r.Right {
				w = width
			}
		}
		return w, int(r.Bottom) + padY
	}
	if w, h := measure(m.plain); w <= width && h <= height {
		return w, h
	}
	runes := []rune(m.plain)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		w, h := measure(strings.TrimSpace(string(runes[:mid])) + "…")
		if w <= width && h <= height {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	// Prefer a nearby word boundary, but allow a long unbroken word to fit.
	if lo < len(runes) && !unicode.IsSpace(runes[lo]) {
		for i := lo - 1; i >= max(1, lo-16); i-- {
			if unicode.IsSpace(runes[i]) {
				lo = i
				break
			}
		}
	}
	for {
		w, h := measure(strings.TrimRight(string(runes[:lo]), " \t\n.…") + "…")
		if lo == 0 || w <= width && h <= height {
			return w, h
		}
		lo--
	}
}
