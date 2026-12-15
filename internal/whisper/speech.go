package whisper

import (
	"regexp"
	"strings"
	"unicode"
)

// Whisper can describe noises even after VAD detected enough energy.
// Keep balanced cues out of both speculative text and the final transcript.
var soundCue = regexp.MustCompile(`\[[^\[\]\r\n]*\]|\([^()\r\n]*\)|（[^（）\r\n]*）|【[^【】\r\n]*】|\*+[ \t]*\p{L}[^*\r\n]*\*+`)
var cueSpace = regexp.MustCompile(` +([,.!?;:，。！？])`)

func SpeechText(text string) string {
	cleaned := soundCue.ReplaceAllString(text, " ")
	if cleaned != text {
		cleaned = cueSpace.ReplaceAllString(strings.Join(strings.Fields(cleaned), " "), "$1")
	}
	for _, r := range cleaned {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return strings.TrimSpace(cleaned)
		}
	}
	return ""
}
