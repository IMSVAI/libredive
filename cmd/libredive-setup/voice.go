package main

import (
	"context"
	"github.com/IMSVAI/libredive/internal/whisper"
	"path/filepath"
	"strconv"
)

type modelStore interface {
	List() whisper.Catalog
	Download(context.Context, string, func(int64)) error
	Select(string) error
}

func voiceStore(in *installer) modelStore {
	return whisper.NewForSetup(filepath.Join(in.sys.localAppData(), "libredive"), true)
}

type modelChoice struct {
	Default bool   `json:"default"`
	ID      string `json:"id"`
	Text    string `json:"text"`
}

func modelOptions(w *wizard, c whisper.Catalog) []modelChoice {
	out := []modelChoice{{Text: w.tr("Skip download")}}
	var smallest int64
	selected := 0
	installed := false
	for _, m := range c.Models {
		label := m.Label + " · " + strconv.FormatInt((m.SizeBytes+999999)/1000000, 10) + " MB"
		if m.ID == c.Recommended {
			label += " " + w.tr("(Recommended)")
		}
		if m.Installed {
			label += " · " + w.tr("Installed")
		}
		installed = installed || m.Installed
		if m.SizeBytes > 0 && (smallest == 0 || m.SizeBytes < smallest) {
			smallest, selected = m.SizeBytes, len(out)
		}
		out = append(out, modelChoice{ID: m.ID, Text: label})
	}
	if installed {
		out[0].Text = w.tr("Keep current model")
		selected = 0
	}
	out[selected].Default = true
	return out
}

const voiceProgress = "Downloading Whisper model"
const voiceWarning = "Unable to set up the voice model. Try again in Settings."

func downloadModel(ctx context.Context, s modelStore, id string, step func(int, string)) string {
	if id == "" {
		return ""
	}
	for _, m := range s.List().Models {
		if m.ID != id || m.SizeBytes <= 0 {
			continue
		}
		if !m.Installed {
			last := -1
			progress := func(n int64) {
				pct := int(min(n*100/m.SizeBytes, 99))
				if pct != last {
					step(pct, voiceProgress)
					last = pct
				}
			}
			progress(0)
			if err := s.Download(ctx, id, progress); err != nil {
				if ctx.Err() != nil {
					return ""
				}
				return voiceWarning
			}
		}
		if ctx.Err() != nil {
			return ""
		}
		if s.Select(id) != nil {
			return voiceWarning
		}
		return ""
	}
	return voiceWarning
}
