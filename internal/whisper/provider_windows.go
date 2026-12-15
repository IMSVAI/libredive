package whisper

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

type providerConfig struct {
	Provider string            `json:"provider"`
	Region   string            `json:"region"`
	Language string            `json:"languageCode"`
	Keys     map[string][]byte `json:"keys"`
}

var regionPattern = regexp.MustCompile("^[a-z][a-z0-9]{1,48}$")
var languagePattern = regexp.MustCompile("^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{2,8}){0,3}$")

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

func (s *Store) loadProvider() {
	var p providerConfig
	data, err := os.ReadFile(filepath.Join(s.dir, "provider.json"))
	if err != nil || json.Unmarshal(data, &p) != nil || !p.valid() {
		p = providerConfig{Provider: "local"}
	}
	s.provider = p
}
func (p providerConfig) valid() bool {
	switch p.Provider {
	case "local":
		return true
	case "azure":
		if !regionPattern.MatchString(p.Region) {
			return false
		}
	case "openai", "google":
	default:
		return false
	}
	return len(p.Keys[p.Provider]) > 0 && (languagePattern.MatchString(p.Language) || p.Provider == "openai" && p.Language == "")
}
func (p providerConfig) public() frame {
	configured := map[string]bool{}
	for _, k := range []string{"openai", "google", "azure"} {
		configured[k] = len(p.Keys[k]) > 0
	}
	return frame{"provider": p.Provider, "region": p.Region, "languageCode": p.Language, "configured": configured}
}
func (s *Store) providerSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Provider, Region, APIKey string
		LanguageCode             *string
		ClearKey                 bool
	}
	if r.Method == "POST" && json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&in) != nil {
		http.Error(w, "Invalid provider settings.", 400)
		return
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
	p.Keys = map[string][]byte{}
	for k, v := range s.provider.Keys {
		p.Keys[k] = v
	}
	switch in.Provider {
	case "local":
		if in.ClearKey || in.APIKey != "" {
			http.Error(w, "Select a cloud provider first.", 400)
			return
		}
	case "azure", "google", "openai":
	default:
		http.Error(w, "Unknown speech provider.", 400)
		return
	}
	if in.ClearKey {
		delete(p.Keys, in.Provider)
		if p.Provider == in.Provider {
			p.Provider = "local"
		}
	} else {
		p.Provider = in.Provider
		if in.LanguageCode != nil {
			p.Language = strings.TrimSpace(*in.LanguageCode)
		}
		if in.Provider == "azure" && in.Region != "" {
			p.Region = strings.ToLower(strings.TrimSpace(in.Region))
		}
		if key := strings.TrimSpace(in.APIKey); key != "" {
			if strings.IndexFunc(key, func(c rune) bool { return c < 33 || c > 126 }) >= 0 {
				http.Error(w, "Invalid API key format.", 400)
				return
			}
			v, err := protect([]byte(key), false)
			if err != nil {
				http.Error(w, "Windows could not protect the API key.", 500)
				return
			}
			p.Keys[in.Provider] = v
		}
	}
	if !p.valid() {
		http.Error(w, "Check the API key, language code and Azure region.", 400)
		return
	}
	if err := s.saveProvider(p); err != nil {
		http.Error(w, "Could not save provider settings.", 500)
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
