package app

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type appearance struct {
	mu       sync.Mutex
	path     string
	settings appearanceSettings
}

type appearanceSettings struct {
	Theme string `json:"theme"`
}

func validTheme(theme string) bool {
	switch theme {
	case "github-light", "light-plus", "solarized-light", "github-dark", "dark-plus",
		"one-dark-pro", "dracula", "monokai", "solarized-dark", "nord":
		return true
	}
	return false
}

func loadAppearance(path string) *appearance {
	a := &appearance{path: path}
	if theme, err := loadAppearanceValue(path); err == nil && validTheme(theme) {
		a.settings.Theme = theme
	}
	return a
}

func loadAppearanceValue(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(data)), err
}

func (a *appearance) get() appearanceSettings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.settings
}

func (a *appearance) set(theme string, ifUnset bool) (appearanceSettings, bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ifUnset && a.settings.Theme != "" {
		return a.settings, false, nil
	}
	next := appearanceSettings{Theme: theme}
	if next == a.settings {
		return a.settings, false, nil
	}
	if a.path == "" {
		return a.settings, false, errors.New("no appearance file configured")
	}
	if err := writeAppearanceValue(a.path, theme); err != nil {
		return a.settings, false, err
	}
	a.settings = next
	return next, true, nil
}

func writeAppearanceValue(path, value string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".appearance-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.WriteString(value + "\n")
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}

func (a *appearance) getAppearance(w http.ResponseWriter, _ *http.Request) {
	json.NewEncoder(w).Encode(a.get())
}

func (a *appearance) putAppearance(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Theme   string `json:"theme"`
		IfUnset bool   `json:"ifUnset"`
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1024))
	if err != nil || json.Unmarshal(data, &body) != nil || !validTheme(body.Theme) {
		http.Error(w, "Unknown theme", 400)
		return
	}
	settings, _, err := a.set(body.Theme, body.IfUnset)
	if err != nil {
		http.Error(w, "Could not save the preference", 500)
		return
	}
	json.NewEncoder(w).Encode(settings)
}
