package app

import (
	"encoding/json"
	"net/http"
	"sync"
)

// Only simulate whether a key exists. Never retain or return the submitted key.
func registerMockRoles(mux *http.ServeMux) {
	type settings struct {
		Mode       string   `json:"mode"`
		Image      string   `json:"image"`
		Model      string   `json:"model"`
		Effort     string   `json:"effort"`
		BaseURL    string   `json:"baseUrl"`
		APIModel   string   `json:"apiModel"`
		Configured bool     `json:"configured"`
		Options    []option `json:"configOptions"`
	}
	for _, role := range []string{"advisor", "interface"} {
		var mu sync.Mutex
		saved := settings{Mode: "off"}
		handle := func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			if r.Method == http.MethodPost {
				var in struct {
					settings
					APIKey   string
					ClearKey bool
				}
				if json.NewDecoder(r.Body).Decode(&in) != nil || (in.Mode != "off" && in.Mode != "harness" && (role != "interface" || in.Mode != "api")) {
					http.Error(w, "Invalid mode", 400)
					return
				}
				in.Configured = saved.Configured && in.BaseURL == saved.BaseURL || in.APIKey != ""
				if in.ClearKey {
					in.Configured = false
					if in.Mode != "off" {
						in.Mode = "harness"
					}
				}
				saved = in.settings
			}
			result := saved
			image := r.URL.Query().Get("image")
			if image == "" && saved.Mode != "off" {
				image = saved.Image
			}
			result.Options = []option{}
			if image != "" {
				result.Options = config(image)[:2]
				if image == "codex" {
					result.Options[0] = group("model", "Model", "", "Astra", "Luna")
				}
				if image == "claude" {
					result.Options[0] = group("model", "Model", "", "Auto", "Haiku")
				}
				result.Options[1] = group("reasoning_effort", "Effort", "", "None", "Low", "Medium", "High")
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(result)
		}
		mux.HandleFunc("GET /api/settings/"+role, handle)
		mux.HandleFunc("POST /api/settings/"+role, handle)
	}
}
