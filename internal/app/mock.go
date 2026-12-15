package app

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mock struct {
	readyAgents func() []string
	sync.Mutex
	rooms []*room
	cwd   string
}
type room struct {
	Instance
	log        []Event
	generation int
	pending    string
}

func (r *room) add(e Event) { e.Sequence = int64(len(r.log) + 1); r.log = append(r.log, e) }
func (r *room) state()      { i := r.Instance; r.add(Event{Type: "state", Instance: &i}) }

type option struct {
	ID          string              `json:"id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Current     any                 `json:"currentValue"`
	Options     []map[string]string `json:"options"`
}

func group(id, name, desc string, values ...string) option {
	o := option{id, name, desc, values[0], nil}
	for _, v := range values {
		o.Options = append(o.Options, map[string]string{"name": v, "value": v})
	}
	return o
}
func config(image string) []option {
	models := []string{"Default (recommended)", "Opus 5.5", "Fable 5.2", "Sonnet 5.5", "Haiku 5.5"}
	if image != "claude" {
		models = []string{"Default", image + " standard", image + " fast"}
	}
	opts := []option{group("model", "Model", "AI model to use", models...), group("effort", "Effort", "Available effort levels for this model", "Default", "Low", "Medium", "High", "Xhigh", "Max")}
	if image == "claude" {
		opts = append(opts, group("fast", "Fast mode", "Faster responses on supported models", "Off", "On"), group("ultra", "Ultracode", "Dynamic workflows on every task, at any effort level", "Off", "On"))
	}
	return append(opts, group("mode", "Mode", "Session permission mode", "Manual", "Accept edits", "Plan", "Auto", "Bypass permissions"))
}
func (m *mock) makeRoom(title, image, cwd string, channel bool) *room {
	id := fmt.Sprint("room-", len(m.rooms)+1)
	r := &room{Instance: Instance{Name: id, Title: title, Bot: "Libby", Channel: channel, Image: image, CWD: cwd, SessionID: id, State: "idle", UpdatedAt: time.Now().Format(time.RFC3339), ConfigOptions: config(image)}}
	m.rooms = append(m.rooms, r)
	return r
}
func newMock() *mock {
	cwd, _ := os.Getwd()
	m := &mock{cwd: cwd}
	r := m.makeRoom("libredive", "claude", cwd, true)
	r.Preview = "You: Review the desktop app design"
	r.State = "running"
	r.add(Event{Type: "user", Text: "Review the desktop app design and summarize the next steps."})
	for j, t := range [][4]string{{"read", "Read docs/DESIGN.md (1 – 152)", "completed", "Windows desktop app · WebView2 · Paddock"}, {"execute", "go test ./internal/app", "failed", "Exit code 1\nNo Go files in internal/app"}, {"search", "Find session and event endpoints in api/openapi.yaml", "completed", "GET /sessions\nGET /instances/{name}/events"}, {"read", "Read web/embed.go", "completed", "Embedded assets: index.html, style.css, app.js"}} {
		r.add(Event{Type: "tool", ID: fmt.Sprint(j), Kind: t[0], Title: t[1], Status: t[2], Details: t[3]})
	}
	r.add(Event{Type: "assistant", Text: "I reviewed **the desktop app design** and the Paddock API. I’ll connect the session list and stream tool updates into the conversation."})
	r.pending = "edit"
	r.add(Event{Type: "tool", ID: r.pending, Kind: "edit", Title: "Preparing file…", Status: "pending"})
	m.makeRoom("general", "codex", cwd, true).Preview = "Libby: The workspace is ready."
	for j := range 48 {
		title := []string{"Windows setup checklist", "Review the chat layout", "Test Korean input", "Session history and search", "Preview screenshots", "Local server lifecycle", "Compare harness settings", "Draft release notes"}[j%8]
		if j >= 8 {
			title += fmt.Sprint(" · ", j/8+1)
		}
		c := m.makeRoom(title, "codex", cwd, false)
		c.UpdatedAt = time.Now().Add(-time.Duration(j+1) * time.Hour).Format(time.RFC3339)
		c.add(Event{Type: "user", Text: title})
		c.add(Event{Type: "assistant", Text: "This is a **sample conversation**. Send a message to try the mock stream."})
	}
	return m
}
func (m *mock) List(_ context.Context, cursor string, limit int) (Catalog, error) {
	m.Lock()
	defer m.Unlock()
	c := Catalog{Images: []string{"claude", "codex", "opencode", "antigravity"}, DefaultCWD: m.cwd}
	start, _ := strconv.Atoi(cursor)
	for _, r := range m.rooms {
		if r.Channel {
			c.Channels = append(c.Channels, r.Instance)
		} else {
			c.Sessions = append(c.Sessions, r.Instance)
		}
	}
	if start < 0 || start > len(c.Sessions) {
		return c, fmt.Errorf("invalid cursor")
	}
	c.Sessions = c.Sessions[start:]
	if len(c.Sessions) > limit {
		c.Next = strconv.Itoa(start + limit)
		c.Sessions = c.Sessions[:limit]
	}
	return c, nil
}
func (m *mock) find(name string) *room {
	for _, r := range m.rooms {
		if r.Name == name {
			return r
		}
	}
	return nil
}
func (r *room) finish(status string) {
	r.generation++
	r.State = "idle"
	if r.pending != "" {
		r.add(Event{Type: "tool", ID: r.pending, Kind: "edit", Title: "Prepare file", Status: status, Details: "Mock operation"})
		r.pending = ""
	}
}
func (m *mock) Do(_ context.Context, name, a string, q Request) (Instance, error) {
	m.Lock()
	defer m.Unlock()
	if a == "create" {
		title := strings.TrimSpace(q.Name)
		if !q.Channel {
			title = "New chat"
		}
		if !q.Channel && q.CWD == "" {
			q.CWD = "~/.libredive/chats"
		}
		if q.Channel && q.CWD == "" {
			q.CWD = fmt.Sprintf("~/.libredive/channels/room-%d", len(m.rooms)+1)
		}
		if title == "" || q.CWD == "" || q.Image == "" {
			return Instance{}, fmt.Errorf("missing channel or working directory")
		}
		for _, r := range m.rooms {
			if q.Channel && r.Channel && strings.EqualFold(r.Title, title) {
				return Instance{}, fmt.Errorf("channel already exists")
			}
		}
		r := m.makeRoom(title, q.Image, q.CWD, q.Channel)
		copy(m.rooms[1:], m.rooms[:len(m.rooms)-1])
		m.rooms[0] = r
		return r.Instance, nil
	}
	if a == "load" {
		name = q.SessionID
	}
	r := m.find(name)
	if r == nil {
		return Instance{}, fmt.Errorf("unknown instance")
	}
	switch a {
	case "load":
		return r.Instance, nil
	case "config":
		opts := append([]option(nil), r.ConfigOptions.([]option)...)
		for j, o := range opts {
			if o.ID == q.ConfigID {
				opts[j].Current = q.Value
			}
		}
		r.ConfigOptions = opts
	case "auto-approve":
		r.AutoApprove = q.Enabled
	case "switch", "reset":
		r.finish("cancelled")
		r.log = nil
		r.Preview = ""
		if a == "switch" {
			r.Image = q.Image
			r.ConfigOptions = config(q.Image)
		}
	case "stop", "turns/cancel":
		r.finish("cancelled")
		if a == "stop" {
			r.State = "stopped"
		}
	case "turns":
		r.finish("cancelled")
		r.State = "running"
		r.UpdatedAt = time.Now().Format(time.RFC3339)
		for _, f := range q.Attachments {
			q.Text += "\n📎 " + f.Name
		}
		r.Preview = "You: " + q.Text
		if r.Title == "New chat" {
			r.Title = q.Text
		}
		r.add(Event{Type: "user", Text: q.Text})
		r.pending = fmt.Sprint("tool", len(r.log))
		r.add(Event{Type: "tool", ID: r.pending, Kind: "edit", Title: "Prepare file", Status: "pending"})
		gen := r.generation
		time.AfterFunc(2500*time.Millisecond, func() {
			m.Lock()
			defer m.Unlock()
			if gen == r.generation {
				r.finish("completed")
				r.add(Event{Type: "assistant", Text: "**Mock reply** — message received. No files were changed."})
				r.state()
			}
		})
	}
	r.state()
	return r.Instance, nil
}
func (m *mock) Events(ctx context.Context, name string, since int64, emit func(Event) error) error {
	replay := true
	t := time.NewTicker(100 * time.Millisecond)
	defer t.Stop()
	for {
		m.Lock()
		r := m.find(name)
		if r == nil || since > int64(len(r.log)) {
			m.Unlock()
			return fmt.Errorf("invalid stream")
		}
		batch := r.log[since:]
		m.Unlock()
		for _, e := range batch {
			e.Replay = replay
			if err := emit(e); err != nil {
				return err
			}
			since = e.Sequence
		}
		replay = false
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}
