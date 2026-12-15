package main

import (
	"path/filepath"
	"strings"
)

// The setup wizard's pages, in order. What they say and do is here, apart
// from drawing them (gui_windows.go), so the tests can check it.
type wizardPage int

const (
	pageWelcome wizardPage = iota
	pageOptions
	pageProgress
	pageDone
	pageFirewall
)

// wizard is what the setup wizard knows and has chosen.
type wizard struct {
	page wizardPage
	// installedVersion is the version already installed, if any: then the
	// install is an update.
	installedVersion string
	version          string
	dir              string
	shortcut         bool
	desktop          bool
	open             bool
	result           installResult
	err              error
	language
}

func newWizard(in *installer, opts options) *wizard {
	_, installedVersion := in.sys.installed()
	dir := in.defaultDir()
	w := &wizard{
		version:          in.version,
		installedVersion: installedVersion,
		dir:              dir,
		shortcut:         !opts.noShortcut,
		desktop:          !opts.noDesktop,
		open:             !opts.noOpen,
		language:         newLanguage(in.sys, opts),
	}
	return w
}

// installOptions is what the wizard asks of the installer. It opens the
// page itself, from the last page.
func (w *wizard) installOptions() options {
	opts := options{dir: w.dir, quiet: true, noOpen: true, noShortcut: !w.shortcut, noDesktop: !w.desktop}
	return opts
}

const wizardTitle = "libredive Setup"

func (w *wizard) welcomeTitle() string {
	if w.installedVersion != "" {
		return w.tr("Update libredive")
	}
	return w.tr("Install libredive")
}

func (w *wizard) welcomeText() string {
	text := w.tr("Chat with AI agents and control this PC locally.") + "\n\n" + w.tr("No administrator needed. Your local data is kept.") + "\n\n" + w.tr("Version to install: {version}", "version", w.version)
	if w.installedVersion != "" {
		text += "\n" + w.tr("Installed version: {version} (installing again updates it; your data stays)", "version", w.installedVersion)
	}
	return text
}

const (
	optionsTitle   = "Options"
	dirLabel       = "Install location"
	shortcutLabel  = "Add libredive to the Start menu"
	desktopLabel   = "Add a libredive shortcut to the desktop"
	progressTitle  = "Installing"
	openLabel      = "Open libredive when I click Finish"
	cancelLabel    = "Cancel"
	backLabel      = "< Back"
	nextLabel      = "Next >"
	installLabel   = "Install"
	finishLabel    = "Finish"
	closeLabel     = "Close"
	removeQuestion = "Remove libredive? Your local data will be kept."
	removeDone     = "libredive was removed. Your local data was kept."
	firewallTitle  = "Windows Firewall"
	firewallNote   = "Next briefly starts UltraVNC Server. If Windows Firewall asks for network access, choose Cancel. Already chose Allow? That is okay. Screen control stays on this PC (127.0.0.1)."
	removeFailed   = "libredive could not be removed: {error}"
	windowFailed   = "The setup window could not be opened: {error}"
	languageLabel  = "Language"
	systemLanguage = "System language"
)

func (w *wizard) doneTitle() string {
	switch {
	case w.err != nil:
		return w.tr("libredive could not be installed")
	default:
		return w.tr("libredive is ready")
	}
}

// doneStep is one thing to know after installing.
type doneStep struct {
	Title string `json:"title"`
	Text  string `json:"text"`
}

func (w *wizard) doneSteps(_ string) []doneStep {
	if w.err != nil {
		return []doneStep{{w.tr("Error"), w.text(w.err.Error())}}
	}
	steps := []doneStep{{w.tr(firewallTitle), w.tr("Choose Cancel if asked. If no prompt appears, click Finish.")}}
	var places []string
	if w.shortcut {
		places = append(places, w.tr("Start menu > libredive"))
	}
	if w.desktop {
		places = append(places, w.tr("the desktop shortcut"))
	}
	if len(places) == 0 {
		places = append(places, filepath.Join(w.result.Dir, appName))
	}
	return append(steps, doneStep{w.tr("Open it again"), strings.Join(places, w.tr(", or "))})
}

// doneText is doneSteps for the plain wizard.
func (w *wizard) doneText(logDir string) string {
	var paragraphs []string
	for _, step := range w.doneSteps(logDir) {
		paragraphs = append(paragraphs, step.Title+": "+step.Text)
	}
	return strings.Join(paragraphs, "\n\n")
}

// plainWizardArgs starts this installer again as the plain wizard, with
// what it was started with.
func plainWizardArgs(opts options) []string {
	return append([]string{"--native"}, language{chosen: opts.language}.argument()...)
}
