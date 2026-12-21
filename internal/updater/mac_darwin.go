package updater

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Mac checks GitHub Releases for a newer Libredive and, when asked, opens the
// release page in the browser; there is no download or install from the app
// (the notarized dmg is installed by hand). It reuses the Windows updater's
// release lookup, tags and channels.
type Mac struct {
	*Updater
	page string // the release page of the newer version
	auto bool   // check by itself, at most once a day
}

// MacEvery is how often the app looks for a newer release by itself.
const MacEvery = 24 * time.Hour

// macState is kept across launches so a start does not ask GitHub again
// within a day.
type macState struct {
	Status
	Page string `json:"page,omitempty"`
	// Manual turns off the automatic check (the zero value keeps it on).
	Manual bool `json:"manual,omitempty"`
}

func NewMac(stateDir string) *Mac {
	m := &Mac{Updater: New(stateDir, nil), auto: true}
	var saved macState
	if data, err := os.ReadFile(m.statePath()); err == nil && json.Unmarshal(data, &saved) == nil {
		m.auto = !saved.Manual
		if saved.Channel == m.status.Channel && saved.Current == Version {
			m.status = saved.Status
			m.status.Busy = false
			m.page = saved.Page
		}
	}
	return m
}

func (m *Mac) statePath() string { return filepath.Join(m.dir, "mac-check.json") }

func (m *Mac) save() {
	m.mu.Lock()
	s := macState{Status: m.status, Page: m.page, Manual: !m.auto}
	m.mu.Unlock()
	data, err := json.Marshal(s)
	if err != nil || os.MkdirAll(m.dir, 0700) != nil {
		return
	}
	f, err := os.CreateTemp(m.dir, "mac-check-*")
	if err != nil {
		return
	}
	_, err = f.Write(data)
	if errors.Join(err, f.Close()) != nil || os.Rename(f.Name(), m.statePath()) != nil {
		os.Remove(f.Name())
	}
}

// Run checks at start unless the last check is under a day old, then daily.
// Network failures are only recorded in the status.
func (m *Mac) Run(ctx context.Context) {
	for {
		m.mu.Lock()
		auto := m.auto
		last, _ := time.Parse(time.RFC3339, m.status.CheckedAt)
		m.mu.Unlock()
		wait := time.Until(last.Add(MacEvery))
		if auto && wait <= 0 {
			m.Check(ctx)
			wait = MacEvery
		}
		if wait <= 0 || !auto {
			wait = time.Hour // look again whether the check was turned on
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Check asks GitHub for the channel's latest release with a macOS dmg.
func (m *Mac) Check(ctx context.Context) (Status, error) {
	m.mu.Lock()
	status := m.status
	if status.Busy {
		m.mu.Unlock()
		return status, errors.New("check in progress")
	}
	m.status.Busy = true
	m.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, err := m.latest(ctx, status.Channel)
	status = Status{Current: Version, Channel: status.Channel, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	page := ""
	if err == nil && r.Tag != "" {
		page, err = macRelease(r, &status)
	}
	if err != nil {
		status.Error = err.Error()
	}
	m.mu.Lock()
	m.status, m.page = status, page
	m.mu.Unlock()
	m.save()
	return status, err
}

// macRelease validates r like the Windows check does (tag, channel, build
// time); only a release with its arm64 dmg is offered, by its page.
func macRelease(r release, s *Status) (string, error) {
	parts := tagPattern.FindStringSubmatch(r.Tag)
	if r.Draft || parts == nil || parts[1] != s.Channel || r.Prerelease != (s.Channel == ChannelNightly) {
		return "", errors.New("invalid release channel or tag")
	}
	dmg := "Libredive-" + parts[2] + "-arm64.dmg"
	found := false
	for _, a := range r.Assets {
		if a.Name == dmg && a.URL == assets+r.Tag+"/"+dmg && a.Size > 0 {
			found = true
		}
	}
	if !found {
		// A release can come out for Windows first: nothing to offer yet,
		// and not an error to show every day.
		return "", nil
	}
	// Built from the checked tag, not taken from the response.
	page := "https://github.com/IMSVAI/libredive/releases/tag/" + r.Tag
	s.Latest = parts[2]
	built, _ := strconv.ParseInt(BuiltAt, 10, 64)
	stamp, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(r.Body, "libredive-build: ")), 10, 64)
	if err != nil || stamp <= 0 {
		return "", errors.New("invalid release build time")
	}
	s.Available = s.Latest != Version && stamp > built
	return page, nil
}

// openPage is the default browser on the release page (a test replaces it).
var openPage = func(url string) error { return exec.Command("/usr/bin/open", url).Run() }

type macReply struct {
	Status
	Platform  string `json:"platform"`
	AutoCheck bool   `json:"autoCheck"`
}

// ServeHTTP is the same API as the Windows updater's, with "apply" opening
// the release page and POST /api/updates/auto {"autoCheck":bool}.
func (m *Mac) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var err error
	switch r.Method + " " + r.URL.Path {
	case "GET /api/updates":
	case "POST /api/updates/check":
		_, err = m.Check(r.Context())
	case "POST /api/updates/channel":
		var cfg struct {
			Channel string `json:"updateChannel"`
		}
		if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&cfg); err == nil {
			err = m.SetChannel(cfg.Channel)
		}
		if err == nil {
			m.mu.Lock()
			m.page = ""
			m.mu.Unlock()
			_, err = m.Check(r.Context())
		}
	case "POST /api/updates/auto":
		var cfg struct {
			AutoCheck bool `json:"autoCheck"`
		}
		if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&cfg); err == nil {
			m.mu.Lock()
			m.auto = cfg.AutoCheck
			m.mu.Unlock()
			m.save()
		}
	case "POST /api/updates/apply":
		m.mu.Lock()
		page, available := m.page, m.status.Available
		m.mu.Unlock()
		if !available || page == "" {
			err = errors.New("no newer version to download")
		} else {
			err = openPage(page)
		}
	default:
		http.NotFound(w, r)
		return
	}
	m.mu.Lock()
	out := macReply{Status: m.status, Platform: "darwin", AutoCheck: m.auto}
	m.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		out.Error = err.Error()
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = json.NewEncoder(w).Encode(out)
}
