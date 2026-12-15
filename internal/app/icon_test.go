package app

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRefreshIconReplacesExistingShortcutIcon(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Libredive.ico")
	if err := os.WriteFile(path, []byte("previous icon"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := refreshIcon(path); err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(image, shortcutIcon) {
		t.Fatalf("refresh did not replace the old ICO: %v", err)
	}
	stamp := time.Unix(1000000000, 0)
	if err := os.Chtimes(path, stamp, stamp); err != nil {
		t.Fatal(err)
	}
	if err := refreshIcon(path); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(stamp) {
		t.Fatal("an unchanged icon was rewritten")
	}
}
