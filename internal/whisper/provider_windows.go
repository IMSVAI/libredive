package whisper

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

func protect(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("missing credential")
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if decrypt {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	defer clear(buf)
	return append([]byte(nil), buf...), nil
}

const realtimeProvider = "openai-realtime"

type providerConfig struct {
	Provider string `json:"provider"`
	Key      []byte `json:"protectedKey,omitempty"`
}

func (s *Store) loadProvider() {
	s.provider = providerConfig{Provider: "local"}
	data, err := os.ReadFile(filepath.Join(s.dir, "provider.json"))
	if err != nil {
		return
	}
	var saved struct {
		providerConfig
		Legacy json.RawMessage `json:"keys"`
	}
	if json.Unmarshal(data, &saved) != nil {
		return
	}
	// Never reuse legacy credentials or opt users into sending audio to a new service.
	if saved.Legacy != nil || !saved.valid() {
		// If the directory is read-only, keep using local and retry on next launch.
		_ = s.saveProvider(s.provider)
		return
	}
	s.provider = saved.providerConfig
}
func (p providerConfig) valid() bool {
	return p.Provider == "local" || p.Provider == realtimeProvider && len(p.Key) > 0
}
func (p providerConfig) public() frame {
	return frame{"provider": p.Provider, "configured": len(p.Key) > 0}
}
func (s *Store) providerSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider, APIKey string
		ClearKey         bool
	}
	if r.Method == "POST" {
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
		d.DisallowUnknownFields()
		if d.Decode(&in) != nil || d.Decode(new(any)) != io.EOF {
			http.Error(w, "Invalid speech settings.", 400)
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == "GET" {
		reply(w, s.provider.public())
		return
	}
	if s.recording {
		http.Error(w, "Stop dictation before changing providers.", 409)
		return
	}
	p := s.provider
	p.Provider = in.Provider
	switch in.Provider {
	case "local":
		if in.ClearKey || in.APIKey != "" {
			http.Error(w, "Select GPT Live Transcribe to manage its key.", 400)
			return
		}
	case realtimeProvider:
		if in.ClearKey && in.APIKey != "" {
			http.Error(w, "Choose either save or remove.", 400)
			return
		}
		if in.ClearKey {
			p = providerConfig{Provider: "local"}
		} else if key := strings.TrimSpace(in.APIKey); key != "" {
			if strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
				http.Error(w, "Invalid API key format.", 400)
				return
			}
			encrypted, err := protect([]byte(key), false)
			if err != nil {
				http.Error(w, "Windows could not protect the API key.", 500)
				return
			}
			p.Key = encrypted
		}
	default:
		http.Error(w, "Unknown speech provider.", 400)
		return
	}
	if !p.valid() {
		http.Error(w, "Enter an OpenAI API key.", 400)
		return
	}
	if err := s.saveProvider(p); err != nil {
		http.Error(w, "Could not save speech settings.", 500)
		return
	}
	s.provider = p
	if p.Provider == "local" {
		s.prepareLocked()
	} else {
		s.dropLocked()
	}
	reply(w, p.public())
}
func (s *Store) saveProvider(p providerConfig) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, "provider-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = errors.Join(json.NewEncoder(f).Encode(p), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, "provider.json"))
}
