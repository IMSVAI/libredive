package paddock

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const HelperPrefix = "libredive-helper-"

// Routes binds a capability to a single managed instance, never to a tool argument.
type Routes struct {
	Pipe   string
	mu     sync.Mutex
	tokens map[string]string
}

func (r *Routes) Sender(token string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for name, t := range r.tokens {
		if t == token {
			return name
		}
	}
	return ""
}
func (r *Routes) bind(name string, server object) {
	r.mu.Lock()
	defer r.mu.Unlock()
	role := "main"
	if strings.HasPrefix(name, HelperPrefix) {
		role = strings.TrimPrefix(name, HelperPrefix)
	}
	token := rand.Text()
	r.tokens[name] = token
	env, _ := server["env"].([]any)
	for _, kv := range []object{{"name": "LIBREDIVE_ROLE", "value": role}, {"name": "LIBREDIVE_ROUTE", "value": token}, {"name": "LIBREDIVE_PIPE", "value": r.Pipe}} {
		env = append(env, kv)
	}
	server["env"] = env
}
func (c *Client) UseRoutes(r *Routes) { c.routes = r }

// PrepareRoutes runs under the GUI lock before daemon restore. Rotate the
// capabilities even for sessions created by an older release. Helpers have
// their own resume records and must never replay an abandoned desktop task.
func PrepareRoutes(path string) (*Routes, error) {
	r := &Routes{Pipe: rand.Text(), tokens: map[string]string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	var root map[string]json.RawMessage
	if err = json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	var rows []map[string]json.RawMessage
	if root["instances"] == nil {
		return r, nil
	}
	if err = json.Unmarshal(root["instances"], &rows); err != nil {
		return nil, err
	}
	keep := rows[:0]
	for _, row := range rows {
		var name string
		json.Unmarshal(row["name"], &name)
		if strings.HasPrefix(name, HelperPrefix) {
			continue
		}
		var servers []object
		if json.Unmarshal(row["mcpServers"], &servers) == nil {
			for _, s := range servers {
				if s["name"] != "libredive" {
					continue
				}
				env, _ := s["env"].([]any)
				filtered := env[:0]
				for _, item := range env {
					entry, _ := item.(object)
					switch entry["name"] {
					case "LIBREDIVE_ROLE", "LIBREDIVE_ROUTE", "LIBREDIVE_PIPE":
						continue
					}
					filtered = append(filtered, item)
				}
				s["env"] = filtered
				r.bind(name, s)
			}
			row["mcpServers"], _ = json.Marshal(servers)
		}
		keep = append(keep, row)
	}
	root["instances"], _ = json.Marshal(keep)
	data, err = json.Marshal(root)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".routes-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	err = errors.Join(err, f.Close())
	if err != nil {
		return nil, err
	}
	return r, os.Rename(f.Name(), path)
}
