package app

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func (m *mock) StateDir() string {
	if dir := os.Getenv("LIBREDIVE_STATE"); dir != "" {
		return dir
	}
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "libredive", "demo")
}

func (m *mock) ReadyAgents() []string {
	if m.readyAgents == nil {
		return nil
	}
	return m.readyAgents()
}

// RegisterAgentRoutes simulates actions without running installers or signing in.
func (m *mock) RegisterAgentRoutes(mux *http.ServeMux) {
	registerMockRoles(mux)
	type row map[string]any
	accounts := map[string]row{
		"opencode":    {"installed": false, "canInstall": true, "downloadMB": 90, "noSignIn": true},
		"codex":       {"installed": true, "loggedIn": false, "canLogin": true, "version": "0.120.0"},
		"claude":      {"installed": true, "loggedIn": false, "canLogin": true, "managedVersion": "2.1.0", "updateVersion": "2.1.1", "downloadMB": 180},
		"antigravity": {"installed": true, "loggedIn": false, "canLogin": true, "version": "1.0.0"},
	}
	for image, a := range accounts {
		value, _ := loadAppearanceValue(filepath.Join(m.StateDir(), "mock-"+image))
		if value == "installed" || value == "signed-in" {
			a["installed"] = true
			a["canInstall"] = false
			a["loggedIn"] = value == "signed-in"
		}
	}
	var mu sync.Mutex
	update := func() []string {
		var ready []string
		for image, a := range accounts {
			installed := a["installed"] == true
			a["managedReady"] = installed
			a["ready"] = installed && (image == "opencode" || a["loggedIn"] == true)
			if a["ready"] == true {
				ready = append(ready, image)
			}
		}
		return ready
	}
	m.readyAgents = func() []string { mu.Lock(); defer mu.Unlock(); return update() }
	list := func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		update()
		json.NewEncoder(w).Encode(accounts)
	}
	mux.HandleFunc("GET /api/settings/agent-logins", list)
	mux.HandleFunc("GET /api/settings/agent-installs", list)
	action := func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		image := r.PathValue("image")
		a := accounts[image]
		if a == nil {
			http.NotFound(w, r)
			return
		}
		switch r.Pattern {
		case "POST /api/settings/agent-installs/{image}":
			a["install"] = row{"state": "running", "step": "download", "percent": 50}
			time.AfterFunc(1800*time.Millisecond, func() {
				mu.Lock()
				defer mu.Unlock()
				version, _ := a["updateVersion"].(string)
				if version == "" {
					version = "1.0.0"
				}
				a["managedVersion"] = version
				delete(a, "updateVersion")
				a["installed"] = true
				_ = writeAppearanceValue(filepath.Join(m.StateDir(), "mock-"+image), "installed")
				a["canInstall"] = false
				a["install"] = row{"state": "done"}
			})
			json.NewEncoder(w).Encode(a["install"])
		case "DELETE /api/settings/agent-logins/{image}":
			delete(a, "login")
			w.WriteHeader(http.StatusNoContent)
		case "POST /api/settings/agent-logins/{image}/code":
			a["login"] = row{"state": "done"}
			a["loggedIn"] = true
			_ = writeAppearanceValue(filepath.Join(m.StateDir(), "mock-"+image), "signed-in")
			w.WriteHeader(http.StatusNoContent)
		default:
			a["login"] = row{"state": "pending", "url": "https://example.invalid/mock", "code": "DEMO-ONLY", "pastes": image != "codex"}
			json.NewEncoder(w).Encode(a["login"])
		}
	}
	for _, pattern := range []string{"POST /api/settings/agent-installs/{image}", "POST /api/settings/agent-logins/{image}", "DELETE /api/settings/agent-logins/{image}", "POST /api/settings/agent-logins/{image}/code"} {
		mux.HandleFunc(pattern, action)
	}
}
