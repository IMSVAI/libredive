package app

import (
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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

// bubbleDuration is how long a reply bubble stays: longer for longer text.
func bubbleDuration(text string) time.Duration {
	return min(20*time.Second, 5*time.Second+time.Duration(utf8.RuneCountInString(text))*100*time.Millisecond)
}

// ellipsize returns the longest prefix of text, ending in "…", that fits,
// preferring a nearby word boundary. It is the truncation the Windows
// bubble applies, for platforms that measure with a fits callback.
func ellipsize(text string, fits func(string) bool) string {
	if fits(text) {
		return text
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if fits(strings.TrimSpace(string(runes[:mid])) + "…") {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo < len(runes) && !unicode.IsSpace(runes[lo]) {
		for i := lo - 1; i >= max(1, lo-16); i-- {
			if unicode.IsSpace(runes[i]) {
				lo = i
				break
			}
		}
	}
	for {
		s := strings.TrimRight(string(runes[:lo]), " \t\n.…") + "…"
		if lo == 0 || fits(s) {
			return s
		}
		lo--
	}
}
