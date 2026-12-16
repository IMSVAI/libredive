// Package desktop connects the embedded UI to the private Paddock daemon.
package desktop

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/IMSVAI/libredive/internal/agents"
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"github.com/IMSVAI/libredive/internal/whisper"
)

func (b *Backend) ReadyAgents() []string {
	if b.Agents == nil {
		return nil
	}
	return b.Agents.ReadyAgents()
}
func (b *Backend) StateDir() string { return filepath.Dir(b.file) }
func (b *Backend) RegisterAgentRoutes(m *http.ServeMux) {
	if b.Agents == nil {
		b.Agents = agents.New(filepath.Dir(b.file))
	}
	b.Agents.Register(m)
	registerPlatform(m)
	if b.helpers != nil {
		b.helpers.register(m)
	}
}

type Backend struct {
	helpers      *helpers
	overlay      callbacks
	closeVoice   context.CancelFunc
	closeUpdates func()
	Agents       *agents.Server
	client       *paddock.Client
	cwd, file    string
	approvals    map[string]approval
	usage        usageCache
	lifecycle    sync.Mutex
	mu           sync.RWMutex
	rooms        map[string]app.Instance
	history      []app.Instance
}

var _ app.DesktopSettings = (*Backend)(nil)
var _ app.Backend = (*Backend)(nil)

func New(c *paddock.Client, cwd, state string) (*Backend, error) {
	b := &Backend{client: c, cwd: cwd, rooms: make(map[string]app.Instance), file: filepath.Join(state, "channels.json")}
	return b, b.restore()
}
func (b *Backend) Health(ctx context.Context) (any, error) {
	_, err := b.client.List(ctx)
	if err != nil {
		return nil, err
	}
	return map[string]string{"paddock": "ok"}, nil
}
func (b *Backend) Usage(ctx context.Context, refresh bool) (any, error) {
	return b.readUsage(ctx, refresh), ctx.Err()
}
func state(turn string) string {
	if turn == "running" || turn == "cancelling" {
		return "running"
	}
	return "idle"
}
func asRoom(i paddock.Instance) app.Instance {
	room := app.Instance{Name: i.Name, Image: i.Image, Bot: i.Image, SessionID: i.SessionID, CWD: i.CWD, State: state(i.Turn), ConfigOptions: options(i.ConfigOptions, i.Modes), AutoApprove: i.AutoApprove, UpdatedAt: i.CreatedAt, Title: i.Image}
	if id, ok := strings.CutPrefix(i.Name, "channel-"); ok {
		if title, err := base64.RawURLEncoding.DecodeString(id); err == nil {
			room.Title = string(title)
			room.Channel = true
		}
	}
	return room
}
func (b *Backend) remember(r app.Instance) app.Instance {
	b.mu.Lock()
	defer b.mu.Unlock()
	if old, ok := b.rooms[r.Name]; ok && !r.Channel && old.Image == r.Image && old.SessionID == r.SessionID && later(old.UpdatedAt, r.UpdatedAt) {
		r.UpdatedAt = old.UpdatedAt
	}
	b.rooms[r.Name] = r
	return r
}
func (b *Backend) room(name string) (app.Instance, bool) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	r, ok := b.rooms[name]
	return r, ok
}
func (b *Backend) List(ctx context.Context, cursor string, limit int) (app.Catalog, error) {
	cat := app.Catalog{DefaultCWD: b.cwd, Images: []string{"claude", "codex", "opencode", "antigravity"}, Channels: []app.Instance{}, Sessions: []app.Instance{}}
	if limit < 1 || limit > 500 {
		return cat, errors.New("invalid page size")
	}
	start := 0
	if cursor != "" {
		var err error
		start, err = strconv.Atoi(cursor)
		if err != nil || start < 0 {
			return cat, errors.New("invalid cursor")
		}
	}
	live, err := b.client.List(ctx)
	if err != nil {
		return cat, err
	}
	seen := map[string]bool{}
	var chats []app.Instance
	for _, i := range live {
		if strings.HasPrefix(i.Name, paddock.HelperPrefix) {
			continue
		}
		r := asRoom(i)
		if old, ok := b.room(i.Name); ok && old.SessionID == r.SessionID && old.Image == r.Image {
			if !r.Channel {
				r.UpdatedAt = old.UpdatedAt
			}
			r.Title = old.Title
			r.Preview = old.Preview
		}
		r = b.remember(r)
		if !r.Channel {
			chats = append(chats, r)
		} else {
			cat.Channels = append(cat.Channels, r)
			seen[r.Image+"/"+r.SessionID] = true
		}
	}
	b.mu.RLock()
	for _, r := range b.rooms {
		if r.Channel && r.State == "stopped" && !seen[r.Image+"/"+r.SessionID] {
			cat.Channels = append(cat.Channels, r)
			seen[r.Image+"/"+r.SessionID] = true
		}
	}
	b.mu.RUnlock()
	// The daemon has a limit but no offset. Freeze one provider listing for subsequent pages.
	if start == 0 {
		sessions, err := b.client.Sessions(ctx, b.cwd, 500, cat.Images...)
		if err != nil {
			return cat, err
		}
		b.mu.Lock()
		// An event may have arrived while provider history was being scanned.
		// Merge the latest activity before sorting and freezing the page order.
		for idx, r := range chats {
			if cur, ok := b.rooms[r.Name]; ok && cur.Image == r.Image && cur.SessionID == r.SessionID {
				chats[idx] = cur
			}
		}
		history := mergeChats(chats, sessions, seen)
		for _, row := range history {
			if current, ok := b.rooms[row.Name]; ok && current.SessionID == row.SessionID && current.Image == row.Image {
				if current.Title == current.Image {
					current.Title = row.Title
				}
				current.UpdatedAt = row.UpdatedAt
				b.rooms[row.Name] = current
			}
		}
		b.history = history
		b.mu.Unlock()
	}
	b.mu.RLock()
	defer b.mu.RUnlock()
	start = min(start, len(b.history))
	end := min(start+limit, len(b.history))
	cat.Sessions = append(cat.Sessions, b.history[start:end]...)
	if end < len(b.history) {
		cat.Next = strconv.Itoa(end)
	}
	return cat, nil
}
func (b *Backend) open(ctx context.Context, action, name, image, cwd, session string) (app.Instance, error) {
	if err := b.mainGuide(cwd); err != nil {
		return app.Instance{}, err
	}
	i, err := b.client.Open(ctx, name, image, cwd, session)
	if err != nil {
		return app.Instance{}, err
	}
	applyMainDefaults(ctx, b.client, action, &i)
	r := asRoom(i)
	if !r.Channel && session != "" {
		// A replay starts a new adapter process, not a new conversation.
		r.UpdatedAt = ""
		b.mu.RLock()
		for _, s := range b.history {
			if s.SessionID == i.SessionID && s.Image == i.Image {
				if s.Title != "" {
					r.Title = s.Title
				}
				r.UpdatedAt = s.UpdatedAt
				break
			}
		}
		b.mu.RUnlock()
	}
	r = b.remember(r)
	if r.Channel {
		return r, b.save()
	}
	return r, nil
}
func (b *Backend) create(ctx context.Context, action string, q app.Request) (app.Instance, error) {
	name := "chat-" + rand.Text()
	var channelID string
	if q.Channel {
		title := strings.TrimSpace(q.Name)
		if title == "" || len(title) > 240 {
			return app.Instance{}, errors.New("enter a channel name up to 240 bytes")
		}
		channelID = title
		name = "channel-" + base64.RawURLEncoding.EncodeToString([]byte(title))
		if _, exists := b.room(name); exists {
			return app.Instance{}, errors.New("channel already exists")
		}
	}
	if action == "load" {
		if q.SessionID == "" {
			return app.Instance{}, errors.New("missing session ID")
		}
		b.mu.RLock()
		for _, r := range b.rooms {
			if r.SessionID == q.SessionID && r.Image == q.Image && r.State != "stopped" {
				b.mu.RUnlock()
				return r, nil
			}
		}
		b.mu.RUnlock()
	} else {
		q.SessionID = ""
	}
	cwd, err := workingDir(b.cwd, channelID, q.CWD)
	if err != nil {
		return app.Instance{}, err
	}
	return b.open(ctx, action, name, q.Image, cwd, q.SessionID)
}

type object = map[string]any

const voiceReminder = "\n[Voice mode: short text appears automatically in bubbles. Keep progress and answers brief.]"

func prompt(q app.Request) ([]object, error) {
	var parts []object
	if q.STT {
		q.Text = whisper.SpeechText(q.Text)
	}
	if q.Text != "" {
		if q.STT {
			q.Text = "[STT] " + q.Text + voiceReminder
		}
		parts = append(parts, object{"type": "text", "text": q.Text})
	}
	for _, a := range q.Attachments {
		if _, err := base64.StdEncoding.DecodeString(a.Data); err != nil {
			return nil, fmt.Errorf("invalid attachment %s", a.Name)
		}
		kind, _, _ := strings.Cut(a.MimeType, "/")
		if kind == "image" || kind == "audio" {
			parts = append(parts, object{"type": kind, "mimeType": a.MimeType, "data": a.Data})
		} else {
			parts = append(parts, object{"type": "resource", "resource": object{"uri": "attachment:///" + url.PathEscape(filepath.Base(a.Name)), "mimeType": a.MimeType, "blob": a.Data}})
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("empty prompt")
	}
	return parts, nil
}
func (b *Backend) Do(ctx context.Context, name, action string, q app.Request) (app.Instance, error) {
	switch action {
	case "create", "load", "reset", "switch", "stop", "start":
		b.lifecycle.Lock()
		defer b.lifecycle.Unlock()
	}
	if action == "create" || action == "load" {
		r, err := b.create(ctx, action, q)
		if err != nil || action != "create" || q.Channel {
			return r, err
		}
		return b.greet(ctx, r, chatWake)
	}
	r, ok := b.room(name)
	if !ok {
		return r, errors.New("unknown instance")
	}
	var s paddock.Snapshot
	var err error
	switch action {
	case "turns":
		parts, e := prompt(q)
		if e != nil {
			return r, e
		}
		s, err = b.client.Turn(ctx, name, parts, q.Interrupt)
		if err == nil {
			if !r.Channel {
				r.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
			}
			if q.STT {
				q.Text = whisper.SpeechText(q.Text)
			}
			text := []rune(q.Text)
			r.Preview = string(text[:min(len(text), 100)])
		}
	case "turns/cancel":
		if b.helpers != nil {
			b.helpers.cancelChat(name)
		}
		err = b.client.Cancel(ctx, name, true)
		if err == nil {
			s, err = b.client.State(ctx, name)
		}
	case "config":
		s, err = b.client.Config(ctx, name, q.ConfigID, q.Value)
	case "auto-approve":
		s, err = b.client.AutoApprove(ctx, name, q.Enabled)
	case "permission":
		outcome := object{"outcome": "selected", "optionId": q.OptionID}
		if q.Cancel || q.OptionID == "" {
			outcome = object{"outcome": "cancelled"}
		} else if err = b.restoreFocus(name, q); err != nil {
			return r, err
		}
		err = b.client.Respond(ctx, name, q.RequestID, object{"outcome": outcome})
		if err == nil {
			b.mu.Lock()
			delete(b.approvals, name+"/"+requestKey(q.RequestID))
			b.mu.Unlock()
			s, err = b.client.State(ctx, name)
		}
	case "start":
		if r.State != "stopped" {
			return r, nil
		}
		return b.open(ctx, action, name, r.Image, r.CWD, r.SessionID)
	case "stop", "switch", "reset":
		image := r.Image
		if action == "switch" {
			switch q.Image {
			case "claude", "codex", "opencode", "antigravity":
				image = q.Image
			default:
				return r, errors.New("unsupported harness")
			}
		}
		if r.State != "stopped" {
			if b.helpers != nil {
				b.helpers.cancelChat(name)
			}
			if err = b.client.Stop(ctx, name); err != nil {
				return r, err
			}
			r.State = "stopped"
			b.remember(r)
		}
		if action == "stop" {
			return r, nil
		}
		return b.open(ctx, action, name, image, r.CWD, "")
	default:
		return r, fmt.Errorf("unknown action %q", action)
	}
	if err != nil {
		return r, err
	}
	r.State = state(s.Turn)
	r.AutoApprove = s.AutoApprove
	r.ConfigOptions = options(s.ConfigOptions, s.Modes)
	return b.remember(r), nil
}
