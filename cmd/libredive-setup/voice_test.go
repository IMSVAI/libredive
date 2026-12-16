package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/IMSVAI/libredive/internal/whisper"
)

type testModels struct {
	installed bool
	downloads int
	selected  string
	failure   error
}

func (m *testModels) List() whisper.Catalog {
	return whisper.Catalog{Recommended: "tiny", Models: []whisper.Model{{ID: "tiny", Label: "Tiny", SizeBytes: 80000000, Installed: m.installed}}}
}
func (m *testModels) Download(ctx context.Context, id string, progress func(int64)) error {
	m.downloads++
	progress(40000000)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return m.failure
}
func (m *testModels) Select(id string) error { m.selected = id; return nil }
func TestModelChoices(t *testing.T) {
	in := &installer{sys: fakeSystem{root: t.TempDir()}}
	s := newSetup(in, newWizard(in, options{}), func() {}, func(bool) {})
	s.store = &testModels{}
	s.show("options")
	s.setLanguage("ko")
	v := s.view()
	if len(v.Models) != 2 || v.Models[0].ID != "" || !strings.Contains(v.Models[1].Text, "80 MB (추천)") {
		t.Fatalf("%+v", v.Models)
	}
}
func TestModelDefaults(t *testing.T) {
	in := &installer{sys: fakeSystem{root: t.TempDir()}}
	w := newWizard(in, options{language: "en"})
	models := []whisper.Model{{ID: "base", SizeBytes: 20}, {ID: "tiny", SizeBytes: 10}, {ID: "large", SizeBytes: 30}}
	for _, tc := range []struct {
		name            string
		installed, want int
		label           string
	}{
		{"fresh", -1, 2, "Skip download"}, {"existing", 2, 0, "Keep current model"}, {"empty", -1, 0, "Skip download"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := whisper.Catalog{Recommended: "large", Models: append([]whisper.Model(nil), models...)}
			if tc.name == "empty" {
				c.Models = nil
			}
			if tc.installed >= 0 {
				c.Models[tc.installed].Installed = true
			}
			choices := modelOptions(w, c)
			if choices[0].ID != "" || choices[0].Text != tc.label {
				t.Fatalf("%+v", choices)
			}
			for i, m := range choices {
				if m.Default != (i == tc.want) {
					t.Fatalf("%+v", choices)
				}
			}
		})
	}
}

func TestOptionalVoice(t *testing.T) {
	for _, tc := range []struct {
		name, id             string
		cached, fail, cancel bool
		downloads            int
		selected, warning    string
	}{
		{"skip", "", false, false, false, 0, "", ""},
		{"unknown", "bad", false, false, false, 0, "", voiceWarning},
		{"existing", "tiny", true, false, false, 0, "tiny", ""},
		{"new", "tiny", false, false, false, 1, "tiny", ""},
		{"offline", "tiny", false, true, false, 1, "", voiceWarning},
		{"cancel", "tiny", false, false, true, 1, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &testModels{installed: tc.cached}
			if tc.fail {
				m.failure = errors.New("offline")
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			pct := -1
			warning := downloadModel(ctx, m, tc.id, func(n int, _ string) {
				pct = n
				if tc.cancel {
					cancel()
				}
			})
			if warning != tc.warning || m.downloads != tc.downloads || m.selected != tc.selected || (m.downloads > 0 && pct != 50) {
				t.Fatalf("warning %q, store %+v, progress %d", warning, m, pct)
			}
		})
	}
}

func TestSetupModelSkipAndLanguage(t *testing.T) {
	in := &installer{sys: fakeSystem{root: t.TempDir()}}
	closed := false
	s := newSetup(in, newWizard(in, options{}), func() { closed = true }, func(bool) {})
	store := &testModels{}
	s.store = store
	for _, tag := range []string{"ko", "en"} {
		s.setLanguage(tag)
		s.show("options")
		for i := 0; i < 40; i++ {
			v := s.view()
			if v.Lang != tag || len(v.Models) != 2 || v.Models[0].ID != "" || v.Models[1].ID != "tiny" || !v.Models[1].Default {
				t.Fatalf("unexpected default: %+v", v)
			}
			if warning := downloadModel(context.Background(), store, v.Models[0].ID, in.step); warning != "" {
				t.Fatal(warning)
			}
		}
		if store.downloads != 0 || store.selected != "" {
			t.Fatal("explicit skip changed model")
		}
		ctx, stop := context.WithCancel(context.Background())
		s.w.page = pageProgress
		s.stopModel = stop
		s.cancel()
		if ctx.Err() == nil || closed || s.view().Lang != tag {
			t.Fatalf("skip failed in %s", tag)
		}
		s.stopModel = nil
		s.w.page = pageWelcome
	}
}
