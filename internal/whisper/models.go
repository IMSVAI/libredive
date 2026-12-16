package whisper

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type Model struct {
	ID              string `json:"id"`
	Label           string `json:"label"`
	SizeBytes       int64  `json:"sizeBytes"`
	RAMBytes        int64  `json:"ramBytes"`
	Installed       bool   `json:"installed"`
	Downloading     bool   `json:"downloading,omitempty"`
	DownloadedBytes int64  `json:"downloadedBytes,omitempty"`
	Error           string `json:"error,omitempty"`
	digest          string
}
type Catalog struct {
	Active      string  `json:"active"`
	Recommended string  `json:"recommended"`
	Reason      string  `json:"reason"`
	Models      []Model `json:"models"`
}

const gib = 1 << 30

// Multilingual ggml files pinned to the LFS SHA256 in ggerganov/whisper.cpp.
var models = []Model{
	{ID: "tiny", Label: "Tiny", SizeBytes: 77691713, RAMBytes: 1 * gib, digest: "be07e048e1e599ad46341c8d2a135645097a538221678b7acdd1b1919c6e1b21"},
	{ID: "base", Label: "Base", SizeBytes: 147951465, RAMBytes: 1 * gib, digest: "60ed5bc3dd14eea856493d334349b405782ddcaf0028d4b5df4088345fba2efe"},
	{ID: "small", Label: "Small", SizeBytes: 487601967, RAMBytes: 2 * gib, digest: "1be3a9b2063867b937e64e2ec7483364a79917e157fa98c5d94b5c1fffea987b"},
	{ID: "medium", Label: "Medium", SizeBytes: 1533763059, RAMBytes: 4 * gib, digest: "6c14d5adee5f86394037b4e4e8b59f1673b6cee10e3cf0b11bbdbee79c156208"},
	{ID: "large-v3-turbo", Label: "Large v3 Turbo", SizeBytes: 1624555275, RAMBytes: 4 * gib, digest: "1fc70f774d38eb169993ac391eea357ef47c88757ef72ee5943879b7e8e2bc69"},
	{ID: "large-v3", Label: "Large v3", SizeBytes: 3095033483, RAMBytes: 6 * gib, digest: "64d182b440b98d5203c4f9bd541544d84c605196c4f7b845dfa11fb23594d1e2"},
}

type Store struct {
	provider    providerConfig
	realtimeURL string // Test fixtures may substitute a loopback server.
	mu          sync.Mutex
	dir, url    string
	cat         Catalog
	busy        bool
	recording   bool
	life        context.Context
	idle        time.Duration
	warm        *warmSlot
	inUse       *warmSlot
	startGPU    func(context.Context, string, bool) (decoder, error)
}

func New(stateDir string) *Store {
	return newStore(stateDir, hardware())
}

// NewForSetup estimates acceleration before the embedded runtime is unpacked.
// The installed application probes the actual ggml device in a child process.
func NewForSetup(stateDir string, vulkanBundled bool) *Store {
	h := systemSpecs()
	h.gpu = vulkanBundled && h.vram >= 2*gib && hasVulkanLoader()
	return newStore(stateDir, h)
}

func newStore(stateDir string, h specs) *Store {
	id, why := recommend(h)
	s := &Store{dir: filepath.Join(stateDir, "whisper"), url: "https://huggingface.co/ggerganov/whisper.cpp/resolve/main/", cat: Catalog{Recommended: id, Reason: why, Models: append([]Model(nil), models...)}}
	s.loadProvider()
	data, _ := os.ReadFile(filepath.Join(s.dir, "active"))
	if m := s.find(strings.TrimSpace(string(data))); m != nil && s.installed(m) {
		s.cat.Active = m.ID
	}
	return s
}
func (s *Store) find(id string) *Model {
	for i := range s.cat.Models {
		if s.cat.Models[i].ID == id {
			return &s.cat.Models[i]
		}
	}
	return nil
}
func (s *Store) path(m *Model) string { return filepath.Join(s.dir, "ggml-"+m.ID+".bin") }
func (s *Store) installed(m *Model) bool {
	f, err := os.Stat(s.path(m))
	return err == nil && f.Mode().IsRegular() && f.Size() == m.SizeBytes
}
func (s *Store) List() Catalog {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.cat
	c.Models = append([]Model(nil), c.Models...)
	for i := range c.Models {
		m := &c.Models[i]
		m.Installed = s.installed(m)
		if !m.Installed && m.ID == c.Active {
			c.Active = ""
		}
	}
	return c
}
func (s *Store) Select(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.find(id)
	if m == nil || !s.installed(m) {
		return errors.New("download the model before selecting it")
	}
	f, err := os.CreateTemp(s.dir, "active-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(id)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(s.dir, "active")); err == nil {
		if s.cat.Active != id {
			s.dropLocked()
			s.cat.Active = id
			s.prepareLocked()
		}
	}
	return err
}
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.find(id)
	if m == nil {
		return errors.New("unknown model")
	}
	if m.Downloading || s.recording {
		return errors.New("finish dictation or downloading before deleting")
	}
	if id == s.cat.Active {
		s.dropLocked()
	}
	if err := os.Remove(s.path(m)); err != nil && !os.IsNotExist(err) {
		return err
	}
	if id == s.cat.Active {
		s.cat.Active = ""
		if err := os.Remove(filepath.Join(s.dir, "active")); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	m.Error = ""
	m.DownloadedBytes = 0
	return nil
}
func (s *Store) begin(id string) (*Model, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.find(id)
	if m == nil {
		return nil, errors.New("unknown model")
	}
	if s.busy {
		return nil, errors.New("another model is downloading")
	}
	if s.installed(m) {
		return nil, nil
	}
	s.busy = true
	m.Downloading = true
	m.DownloadedBytes = 0
	m.Error = ""
	return m, nil
}
func (s *Store) Download(ctx context.Context, id string, progress func(int64)) error {
	m, err := s.begin(id)
	if err != nil || m == nil {
		return err
	}
	return s.fetch(ctx, m, progress)
}
func (s *Store) fetch(ctx context.Context, m *Model, progress func(int64)) (err error) {
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		m.Downloading = false
		s.busy = false
		if err != nil {
			m.Error = err.Error()
		}
	}()
	if err = os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Hour)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", s.url+filepath.Base(s.path(m)), nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return errors.New("cannot reach Whisper model host")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("model download returned HTTP %d", resp.StatusCode)
	}
	f, err := os.CreateTemp(s.dir, "model-*.part")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	h := sha256.New()
	out := io.MultiWriter(f, h)
	reader := io.LimitReader(resp.Body, m.SizeBytes+1)
	buf := make([]byte, 128<<10)
	var total int64
	for {
		n, e := reader.Read(buf)
		if n > 0 {
			if _, err = out.Write(buf[:n]); err != nil {
				return err
			}
			total += int64(n)
			s.mu.Lock()
			m.DownloadedBytes = total
			s.mu.Unlock()
			if progress != nil {
				progress(total)
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return errors.New("model download interrupted")
		}
	}
	if total != m.SizeBytes || fmt.Sprintf("%x", h.Sum(nil)) != m.digest {
		return errors.New("Whisper model size or SHA-256 mismatch")
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path(m))
}
