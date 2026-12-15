package main

// The setup screen's logic, apart from its window (setup_windows.go) and
// its looks (setup.html), so the tests drive it. The page only asks
// (setupStatus, several times a second) and tells (install, finish, cancel);
// nothing is pushed to it, since a message to the window's thread is lost
// while the window is being dragged.

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"strings"
	"sync"

	"github.com/IMSVAI/libredive/cmd/libredive-setup/internal/i18n"
)

//go:embed setup.html
var setupHTML string

// setupPage is the page, with libredive's logo and every language inline:
// it loads nothing.
func setupPage(in *installer) string {
	logo := ""
	if data, err := in.file("icon.png"); err == nil {
		if small, err := scaledPNG(data, 160); err == nil {
			logo = "data:image/png;base64," + base64.StdEncoding.EncodeToString(small)
		}
	}
	words := struct {
		Languages []i18n.Language              `json:"languages"`
		Messages  map[string]map[string]string `json:"messages"`
	}{i18n.Languages(), map[string]map[string]string{}}
	for _, language := range words.Languages {
		if language.Tag != i18n.English {
			words.Messages[language.Tag] = catalog.Messages(language.Tag)
		}
	}
	// Marshal escapes <, >, and &, so it can sit in the page's script.
	data, err := json.Marshal(words)
	if err != nil {
		data = []byte("{}")
	}
	return strings.NewReplacer("__LOGO__", logo, "__WORDS__", string(data)).Replace(setupHTML)
}

var pageNames = map[wizardPage]string{pageWelcome: "welcome", pageOptions: "options", pageProgress: "progress", pageDone: "done", pageFirewall: "firewall"}

// setupView is what the page draws.
type setupView struct {
	Models           []modelChoice `json:"models"`
	Downloading      bool          `json:"downloading"`
	Page             string        `json:"page"`
	Lang             string        `json:"lang"`
	LangChoice       string        `json:"langChoice"`
	Version          string        `json:"version"`
	InstalledVersion string        `json:"installedVersion"`
	Dir              string        `json:"dir"`
	DirPicks         int           `json:"dirPicks"`
	Shortcut         bool          `json:"shortcut"`
	Desktop          bool          `json:"desktop"`
	Open             bool          `json:"open"`
	Percent          int           `json:"percent"`
	Status           string        `json:"status"`
	Notice           string        `json:"notice"`
	Failed           bool          `json:"failed"`
	DoneTitle        string        `json:"doneTitle"`
	DoneSteps        []doneStep    `json:"doneSteps"`
}

// setupChoices is what the options page sends.
type setupChoices struct {
	Model    string `json:"model"`
	Dir      string `json:"dir"`
	Shortcut bool   `json:"shortcut"`
	Desktop  bool   `json:"desktop"`
}

type setup struct {
	store     modelStore
	stopModel context.CancelFunc
	in        *installer
	// closeWindow may be called on any goroutine; setBusy says when the
	// window must not be closed.
	closeWindow func()
	setBusy     func(bool)
	work        sync.WaitGroup

	mu       sync.Mutex
	w        *wizard
	dirPicks int
	percent  int
	status   string
	notice   string
}

func newSetup(in *installer, w *wizard, closeWindow func(), setBusy func(bool)) *setup {
	s := &setup{store: voiceStore(in), in: in, w: w, closeWindow: closeWindow, setBusy: setBusy}
	in.step = func(percent int, text string) {
		s.mu.Lock()
		s.percent, s.status = percent, text
		s.mu.Unlock()
	}
	return s
}

func (s *setup) view() setupView {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.w
	v := setupView{
		Page: pageNames[w.page], Version: w.version, InstalledVersion: w.installedVersion,
		Dir: w.dir, DirPicks: s.dirPicks, Shortcut: w.shortcut, Desktop: w.desktop, Open: w.open,
		Percent: s.percent, Status: w.text(s.status), Notice: w.text(s.notice),
		Lang: w.tag(), LangChoice: w.chosen,
	}
	if w.page == pageOptions {
		v.Models = modelOptions(w, s.store.List())
	}
	v.Downloading = s.stopModel != nil
	if w.page == pageDone {
		v.Failed, v.DoneTitle, v.DoneSteps = w.err != nil, w.doneTitle(), w.doneSteps(s.in.logDir())
	}
	return v
}

// setLanguage is the picker: a tag, or "" for Windows' language. It is
// kept, and returns the window's title in it.
func (s *setup) setLanguage(tag string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.w.chosen = i18n.Supported(tag)
	// Only kept for next time; this screen has it either way.
	_ = s.in.sys.saveLanguage(s.w.chosen)
	return s.w.tr(wizardTitle)
}

// show moves between the pages a person may move between.
func (s *setup) show(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case name == "welcome" && s.w.page == pageOptions:
		s.w.page = pageWelcome
	case name == "options" && (s.w.page == pageWelcome || (s.w.page == pageDone && s.w.err != nil)):
		s.w.page, s.w.err = pageOptions, nil
	default:
		return
	}
	s.notice = ""
}

func (s *setup) begin(choices setupChoices) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w.page != pageOptions {
		return
	}
	s.w.shortcut, s.w.desktop = choices.Shortcut, choices.Desktop
	s.run(choices.Model)
}

// Only the Next button on the firewall page may start the temporary server.
func (s *setup) nextFirewall() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.w.page != pageFirewall {
		return
	}
	s.in.startFirewall()
	s.w.page = pageDone
}

// run starts the work; s.mu is held.
func (s *setup) run(model string) {
	s.w.page, s.w.err, s.notice = pageProgress, nil, ""
	s.percent, s.status = 0, "Getting ready"
	opts := s.w.installOptions()
	s.setBusy(true)
	s.work.Add(1)
	go func() {
		defer s.work.Done()
		defer s.setBusy(false)
		err := s.in.install(opts, nil)
		warning := ""
		if err == nil && model != "" {
			ctx, cancel := context.WithCancel(context.Background())
			s.mu.Lock()
			s.stopModel = cancel
			s.mu.Unlock()
			warning = downloadModel(ctx, s.store, model, s.in.step)
			cancel()
		}
		s.mu.Lock()
		s.stopModel, s.notice = nil, warning
		s.w.page, s.w.err, s.w.result = pageDone, err, s.in.result
		if err == nil {
			s.w.page = pageFirewall
		}
		s.mu.Unlock()
	}()
}

func (s *setup) finish(open bool) {
	s.mu.Lock()
	if s.w.page != pageDone {
		s.mu.Unlock()
		return
	}
	open = open && s.w.err == nil
	s.in.stopFirewall()
	s.mu.Unlock()
	if open {
		_ = s.in.openPage()
	}
	s.closeWindow()
}

func (s *setup) cancel() {
	s.mu.Lock()
	if s.stopModel != nil {
		s.stopModel()
	}
	busy := s.w.page == pageProgress
	s.mu.Unlock()
	if !busy {
		s.closeWindow()
	}
}
