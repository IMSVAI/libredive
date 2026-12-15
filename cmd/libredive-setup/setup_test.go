package main

import (
	"path/filepath"
	"strings"
	"testing"
)

type fakeSystem struct {
	windowsSystem
	root string
}

func (f fakeSystem) localAppData() string      { return filepath.Join(f.root, "Local") }
func (fakeSystem) installed() (string, string) { return "", "" }
func (fakeSystem) systemLanguages() []string   { return []string{"en"} }
func (fakeSystem) savedLanguage() string       { return "" }
func (fakeSystem) saveLanguage(string) error   { return nil }
func TestSetupScreen(t *testing.T) {
	f := fakeSystem{root: t.TempDir()}
	started, stopped := 0, 0
	in := &installer{sys: f, version: "test", probe: func() func() { started++; return func() { stopped++ } }}
	r := newSetup(in, newWizard(in, options{}), func() {}, func(bool) {})
	if v := r.view(); v.Page != "welcome" || v.Version == "" || !v.Shortcut || !v.Desktop || !v.Open {
		t.Fatalf("first page %+v", v)
	}
	r.begin(setupChoices{Dir: r.view().Dir})
	if r.view().Page != "welcome" {
		t.Fatal("installed from first page")
	}
	r.show("options")
	r.nextFirewall()
	if started != 0 {
		t.Fatal("early start")
	}
	r.w.page = pageFirewall
	r.nextFirewall()
	r.nextFirewall()
	if started != 1 || r.view().Page != "done" {
		t.Fatal("Next must start exactly once")
	}
	r.finish(false)
	if stopped != 1 {
		t.Fatal("server still running")
	}
	r.setLanguage("ko")
	if r.view().Lang != "ko" || strings.Contains(setupPage(in), "__WORDS__") {
		t.Fatal("catalog")
	}
}
