package desktop

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"

	"github.com/IMSVAI/libredive/internal/app"
)

// Keep only the identity needed to reopen a stopped channel. History and
// pending requests stay with the agent and daemon.
type channelRecord struct{ Name, Image, CWD, SessionID, Title, UpdatedAt string }

func (b *Backend) restore() error {
	if b.file == "" {
		return nil
	}
	raw, err := os.ReadFile(b.file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var channels []channelRecord
	if err = json.Unmarshal(raw, &channels); err != nil {
		return err
	}
	for _, c := range channels {
		b.rooms[c.Name] = app.Instance{Name: c.Name, Image: c.Image, Bot: c.Image, Title: c.Title, Channel: true, CWD: c.CWD, SessionID: c.SessionID, UpdatedAt: c.UpdatedAt, State: "stopped"}
	}
	return nil
}

func (b *Backend) save() error {
	if b.file == "" {
		return nil
	}
	b.mu.RLock()
	var channels []channelRecord
	for _, r := range b.rooms {
		if r.Channel {
			channels = append(channels, channelRecord{r.Name, r.Image, r.CWD, r.SessionID, r.Title, r.UpdatedAt})
		}
	}
	b.mu.RUnlock()
	sort.Slice(channels, func(i, j int) bool { return channels[i].Name < channels[j].Name })
	raw, err := json.Marshal(channels)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(b.file), "channels-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), b.file)
}
