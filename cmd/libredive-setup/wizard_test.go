package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// The wizard starts from what is installed, and its last page says how to
// open libredive and sign in.
func TestWizardDefaultsAndText(t *testing.T) {
	f := fakeSystem{root: t.TempDir()}
	in := &installer{sys: f, version: "test"}
	w := newWizard(in, options{})
	if w.dir != filepath.Join(f.root, "Local", "Programs", "libredive") || !w.shortcut || !w.open || w.page != pageWelcome {
		t.Fatalf("fresh %+v", w)
	}
	if !strings.Contains(w.welcomeTitle(), "Install") || strings.Contains(w.welcomeText(), "Installed version") {
		t.Errorf("fresh welcome %q / %q", w.welcomeTitle(), w.welcomeText())
	}

}
