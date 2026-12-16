package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
)

// Trimmed from imrs-base/internal/server/onboarding.go. The desktop app has
// no Hub enrollment, coordinator or home channel to create.
type onboardingBackend interface {
	StateDir() string
	ReadyAgents() []string
}

type setupStatus struct {
	General   *Instance `json:"general,omitempty"`
	Completed bool      `json:"completed"`
	Ready     []string  `json:"ready"`
}

func registerOnboarding(mux *http.ServeMux, b onboardingBackend) {
	marker := filepath.Join(b.StateDir(), "onboarding.complete")
	mux.HandleFunc("GET /api/onboarding", func(w http.ResponseWriter, r *http.Request) {
		value, err := os.ReadFile(marker)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			http.Error(w, "Could not read setup status", 500)
			return
		}
		status := setupStatus{Ready: []string{}}
		if string(value) == "done\n" {
			status.Ready = append(status.Ready, b.ReadyAgents()...)
			// Losing a login does not invalidate completed setup. Agents can reconnect in Settings.
			status.Completed = true
		}
		json.NewEncoder(w).Encode(status)
	})
	mux.HandleFunc("POST /api/onboarding/finish", func(w http.ResponseWriter, r *http.Request) {
		ready := b.ReadyAgents()
		if len(ready) == 0 {
			http.Error(w, "Sign in to a working agent or install OpenCode, then try again.", http.StatusConflict)
			return
		}
		status := setupStatus{Completed: true, Ready: ready}
		if creator, ok := b.(interface {
			EnsureGeneral(context.Context, string) (Instance, error)
		}); ok {
			var req struct {
				Preferred   string `json:"preferred"`
				SkipGeneral bool   `json:"skipGeneral"`
			}
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil && err != io.EOF {
				http.Error(w, "Invalid agent", 400)
				return
			}
			if !req.SkipGeneral {
				if !slices.Contains(ready, req.Preferred) {
					req.Preferred = ""
				}
				instance, err := creator.EnsureGeneral(r.Context(), req.Preferred)
				if err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				if instance.Name != "" {
					status.General = &instance
				}
			}
		}
		if b.StateDir() == "" || writeAppearanceValue(marker, "done") != nil {
			http.Error(w, "Could not save setup status", 500)
			return
		}
		json.NewEncoder(w).Encode(status)
	})
}
