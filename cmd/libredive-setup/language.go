package main

import "github.com/IMSVAI/libredive/cmd/libredive-setup/internal/i18n"

// catalog is the installer's and the app's words (packages/go/i18n,
// locales/<language>/windows.json). The code holds English; what is shown
// is translated when it is drawn, so the language can change at any time.
// The console and the logs stay English.
var catalog = i18n.Load("windows")

// language is whose words a screen is in: the one chosen, or Windows'.
type language struct {
	// chosen is the person's choice; "" follows Windows.
	chosen string
	system []string
}

// newLanguage is the language to start in: the command line's (a copy this
// installer started), the one kept, or Windows'.
func newLanguage(sys system, opts options) language {
	l := language{chosen: i18n.Supported(opts.language), system: sys.systemLanguages()}
	if opts.language == "" {
		l.chosen = i18n.Supported(sys.savedLanguage())
	}
	return l
}

// tag is the language to show.
func (l language) tag() string {
	if l.chosen != "" {
		return l.chosen
	}
	return i18n.Match(l.system...)
}

func (l language) tr(english string, values ...string) string {
	return catalog.T(l.tag(), english, values...)
}

// text translates English that has its values in it already.
func (l language) text(english string) string {
	return catalog.Text(l.tag(), english)
}

// argument hands the choice to a copy of this installer.
func (l language) argument() []string {
	value := l.chosen
	if value == "" {
		value = "system"
	}
	return []string{"--language", value}
}
