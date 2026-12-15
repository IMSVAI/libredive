package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuide(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	dir, err := ChatDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "AGENTS.md")
	if err = os.WriteFile(path, []byte("keep this"), 0600); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err = writeGuide(dir); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(path)
	if err != nil || !strings.HasSuffix(string(raw), "keep this") || strings.Count(string(raw), markerBegin) != 1 || !strings.Contains(string(raw), "show_message") {
		t.Fatal(string(raw), err)
	}
	if !strings.Contains(string(raw), "left-center, center, right-center") {
		t.Fatal("missing middle positions")
	}
	other := t.TempDir()
	if err = writeGuide(other); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(other, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
