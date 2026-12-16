package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"
)

func (m *mock) RegisterDictationRoutes(mux *http.ServeMux) {
	m.registerMockDictation(mux, time.Now)
}
func (m *mock) registerMockDictation(mux *http.ServeMux, now func() time.Time) {
	type model struct {
		ID          string `json:"id"`
		Label       string `json:"label"`
		Size        int64  `json:"sizeBytes"`
		RAM         int64  `json:"ramBytes"`
		Installed   bool   `json:"installed"`
		Downloading bool   `json:"downloading"`
		Bytes       int64  `json:"downloadedBytes"`
		start       time.Time
	}
	var mu sync.Mutex
	models := []model{
		{ID: "tiny", Label: "Tiny", Size: 75000000, RAM: 1 << 30},
		{ID: "base", Label: "Base", Size: 142000000, RAM: 1 << 30},
		{ID: "small", Label: "Small", Size: 466000000, RAM: 2 << 30},
		{ID: "medium", Label: "Medium", Size: 1500000000, RAM: 5 << 30},
		{ID: "large", Label: "Large", Size: 2900000000, RAM: 10 << 30},
	}
	active := ""
	provider, configured := "local", false
	providerSettings := func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPost {
			var in struct {
				Provider, APIKey string
				ClearKey         bool
			}
			if json.NewDecoder(r.Body).Decode(&in) != nil || (in.Provider != "local" && in.Provider != "openai-realtime") {
				http.Error(w, "Invalid provider", 400)
				return
			}
			switch {
			case in.ClearKey:
				provider, configured = "local", false
			case in.Provider == "local":
				provider = "local"
			case strings.TrimSpace(in.APIKey) != "" || configured:
				provider, configured = in.Provider, true
			default:
				http.Error(w, "API key required", 400)
				return
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"provider": provider, "configured": configured})
	}
	mux.HandleFunc("GET /api/settings/whisper/provider", providerSettings)
	mux.HandleFunc("POST /api/settings/whisper/provider", providerSettings)

	const path = "/api/settings/whisper/models"
	mux.HandleFunc("GET /api/dictation", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		json.NewEncoder(w).Encode(map[string]bool{"available": active != "" || provider == "openai-realtime", "mock": true})
	})
	mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		for i := range models {
			x := &models[i]
			if x.Downloading {
				x.Bytes = min(x.Size, x.Size*now().Sub(x.start).Milliseconds()/4000)
				x.Installed = x.Bytes == x.Size
				x.Downloading = !x.Installed
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"models": models, "active": active, "recommended": "small", "reason": "Demo hardware · 16 GB RAM"})
	})
	mutate := func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		for i := range models {
			x := &models[i]
			if x.ID != r.PathValue("id") {
				continue
			}
			switch {
			case r.Method == "DELETE":
				x.Installed = false
				x.Downloading = false
				x.Bytes = 0
				if active == x.ID {
					active = ""
				}
			case r.PathValue("action") == "select" && x.Installed:
				active = x.ID
			case r.PathValue("action") == "download" && !x.Installed && !x.Downloading:
				x.Downloading = true
				x.start = now()
			default:
				http.Error(w, "Invalid model action", 409)
				return
			}
			w.WriteHeader(204)
			return
		}
		http.NotFound(w, r)
	}
	mux.HandleFunc("POST "+path+"/{id}/{action}", mutate)
	mux.HandleFunc("DELETE "+path+"/{id}", mutate)
}
