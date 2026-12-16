package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/winsecret"
)

type roleFields struct {
	Mode     string `json:"mode"`
	Image    string `json:"image"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
	BaseURL  string `json:"baseUrl"`
	APIModel string `json:"apiModel"`
}
type roleConfig struct {
	roleFields
	Key     []byte `json:"protectedKey,omitempty"`
	Session string `json:"session,omitempty"`
}

func validImage(image string) bool {
	switch image {
	case "claude", "codex", "antigravity", "opencode":
		return true
	}
	return false
}
func endpoint(raw string) (bool, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(raw, "#") {
		return false, false
	}
	local := strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
	return local, u.Scheme == "https" || local && u.Scheme == "http"
}
func (c roleConfig) valid(role string) bool {
	if c.BaseURL != "" {
		if _, ok := endpoint(c.BaseURL); !ok {
			return false
		}
	}
	if c.Image != "" && !validImage(c.Image) {
		return false
	}
	switch c.Mode {
	case "off":
		return true
	case "harness":
		return validImage(c.Image)
	case "api":
		local, ok := endpoint(c.BaseURL)
		return role == "interface" && ok && (local || len(c.Key) > 0) && c.APIModel != ""
	}
	return false
}
func (l *lane) load() error {
	l.cfg.Mode = "off"
	raw, err := os.ReadFile(l.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var c roleConfig
	if json.Unmarshal(raw, &c) != nil || !c.valid(l.role) {
		return errors.New("invalid " + l.role + " settings")
	}
	l.cfg = c
	return nil
}
func (l *lane) save(c roleConfig) error {
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return writeGeneratedGuide(filepath.Dir(l.file), filepath.Base(l.file), string(data))
}
func (h *helpers) register(m *http.ServeMux) {
	for role, l := range h.roles {
		m.HandleFunc("GET /api/settings/"+role, l.settings)
		m.HandleFunc("POST /api/settings/"+role, l.settings)
	}
}
func (l *lane) settings(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	if r.Method == "POST" {
		var in struct {
			roleFields
			APIKey   string
			ClearKey bool
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		dec.DisallowUnknownFields()
		if dec.Decode(&in) != nil || dec.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid settings", 400)
			return
		}
		l.mu.Lock()
		if l.changing || len(l.jobs) > 0 {
			l.mu.Unlock()
			http.Error(w, "Role busy", 409)
			return
		}
		l.changing = true
		l.mu.Unlock()
		defer func() { l.mu.Lock(); l.changing = false; l.mu.Unlock() }()
		l.op.Lock()
		defer l.op.Unlock()
		c := roleConfig{roleFields: in.roleFields}
		c.BaseURL = strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
		c.APIModel = strings.TrimSpace(c.APIModel)
		if c.Image == l.cfg.Image {
			c.Session = l.cfg.Session
		}
		if c.BaseURL == l.cfg.BaseURL {
			c.Key = l.cfg.Key
		}
		if in.ClearKey {
			c.Key = nil
			if c.Mode != "off" {
				c.Mode = "harness"
				if c.Image == "" {
					c.Mode = "off"
				}
			}
		} else if key := strings.TrimSpace(in.APIKey); key != "" {
			if l.role != "interface" || c.Mode != "api" || strings.ContainsAny(key, "\r\n") {
				http.Error(w, "Invalid key settings", 400)
				return
			}
			var err error
			c.Key, err = winsecret.Protect([]byte(key), false)
			if err != nil {
				http.Error(w, "Could not protect key", 500)
				return
			}
		}
		if !c.valid(l.role) {
			http.Error(w, "Invalid role, harness or API endpoint", 400)
			return
		}
		if err := l.stop(); err != nil {
			http.Error(w, "Could not stop helper", 502)
			return
		}
		if err := l.save(c); err != nil {
			http.Error(w, "Could not save settings", 500)
			return
		}
		l.mu.Lock()
		l.cfg = c
		l.history = nil
		l.mu.Unlock()
		if l.h.refresh != nil {
			l.h.refresh()
		}
		l.signal()
	} else if !l.op.TryLock() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.public(w, []object{})
		return
	} else {
		defer l.op.Unlock()
	}
	image := r.URL.Query().Get("image")
	if image == "" && l.cfg.Mode == "harness" {
		image = l.cfg.Image
	}
	var opts any = []object{}
	if image != "" {
		if !validImage(image) {
			http.Error(w, "Invalid harness", 400)
			return
		}
		if l.live && l.cfg.Image == image {
			if snap, err := l.h.client.State(ctx, l.name()); err == nil {
				opts = options(snap.ConfigOptions, snap.Modes)
			}
		} else if r.URL.Query().Has("image") {
			name := l.name() + "-probe"
			dir, err := os.MkdirTemp(filepath.Dir(l.file), "role-options-*")
			if err != nil {
				http.Error(w, "Cannot inspect harness", 500)
				return
			}
			defer os.RemoveAll(dir)
			inst, err := l.h.client.Open(ctx, name, image, dir, "")
			if err != nil {
				http.Error(w, "Cannot inspect harness options", 502)
				return
			}
			defer l.stopName(name)
			opts = options(inst.ConfigOptions, inst.Modes)
		} else if l.ensure(ctx, false) == nil {
			if snap, err := l.h.client.State(ctx, l.name()); err == nil {
				opts = options(snap.ConfigOptions, snap.Modes)
			}
		}
	}
	l.public(w, opts)
}
func (l *lane) public(w http.ResponseWriter, opts any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		roleFields
		Configured bool `json:"configured"`
		Options    any  `json:"configOptions"`
	}{l.cfg.roleFields, len(l.cfg.Key) > 0, opts})
}
func (l *lane) name() string { return paddock.HelperPrefix + l.role }
func (l *lane) stopName(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	err := l.h.client.Stop(ctx, name)
	var e *paddock.Error
	if errors.As(err, &e) && e.Status == 404 {
		return nil
	}
	return err
}
func (l *lane) stop() error {
	if !l.live {
		return nil
	}
	if err := l.stopName(l.name()); err != nil {
		return err
	}
	l.live = false
	return nil
}
