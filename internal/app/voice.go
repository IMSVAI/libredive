package app

import (
	"math"
	"strings"
	"time"
)

// voiceState is what the page reports while dictation runs.
type voiceState struct {
	Status, Partial, ChatID string
	Running                 bool
	Tools                   []struct{ Kind, Text string }
}

func (s voiceState) presentation() (string, string) {
	if s.Status == "preparing" {
		return "Preparing voice…", ""
	}
	if !s.Running {
		return "Listening…", ""
	}
	label := "Thinking…"
	var details []string
	for _, t := range s.Tools {
		text := strings.TrimSpace(strings.ReplaceAll(t.Text, "\x00", ""))
		if text == "" {
			continue
		}
		switch t.Kind {
		case "execute":
			label = "Running command…"
		case "edit":
			label = "Editing file…"
		default:
			continue
		}
		details = append(details, label+"\n"+text)
	}
	return label, strings.Join(details, "\n\n")
}

// approvalPrompt is the permission request the page shows in voice mode.
type approvalPrompt struct {
	Key, Title, Approve, Reject string
	Options                     []struct{ OptionID, Name string }
}

// pulseAlpha breathes the listening badge while the agent runs.
func pulseAlpha(d time.Duration) uintptr {
	return uintptr(170 + 50*math.Cos(d.Seconds()*math.Pi))
}

func transcriptTail(s string) string {
	r := []rune(strings.Join(strings.Fields(strings.ReplaceAll(s, "\x00", "")), " "))
	if len(r) > 22 {
		return "…" + string(r[len(r)-22:])
	}
	return string(r)
}
