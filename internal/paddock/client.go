// Package paddock speaks the daemon's v1 HTTP API over a local Windows pipe.
package paddock

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/agentinstall"
	"github.com/Microsoft/go-winio"
)

type Client struct {
	routes             *Routes
	http               *http.Client
	cwd, exe, stateDir string
	managed            *agentinstall.Installer
}
type Instance struct {
	Name          string          `json:"name"`
	Image         string          `json:"image"`
	SessionID     string          `json:"sessionId"`
	CWD           string          `json:"cwd"`
	State         string          `json:"state"`
	CreatedAt     string          `json:"createdAt"`
	Turn          string          `json:"turn"`
	ConfigOptions json.RawMessage `json:"configOptions,omitempty"`
	Modes         json.RawMessage `json:"modes,omitempty"`
	AutoApprove   bool            `json:"autoApprove"`
	LoadSession   bool            `json:"loadSession"`
}
type Session struct {
	Image       string `json:"image"`
	SessionID   string `json:"sessionId"`
	CWD         string `json:"cwd"`
	Title       string `json:"title"`
	UpdatedAt   string `json:"updatedAt"`
	LoadSession *bool  `json:"loadSession,omitempty"`
}
type Snapshot struct {
	Name            string            `json:"name"`
	Turn            string            `json:"turn"`
	ActiveTurnID    string            `json:"activeTurnId,omitempty"`
	LastSequence    int64             `json:"lastSequence"`
	ConfigOptions   json.RawMessage   `json:"configOptions,omitempty"`
	Modes           json.RawMessage   `json:"modes,omitempty"`
	PendingRequests []json.RawMessage `json:"pendingRequests"`
	Queue           []json.RawMessage `json:"queue"`
	AutoApprove     bool              `json:"autoApprove"`
}
type Event struct {
	Sequence int64           `json:"sequence"`
	Instance string          `json:"instance"`
	Payload  json.RawMessage `json:"payload"`
}
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string { return fmt.Sprintf("paddock (%d): %s", e.Status, e.Message) }

type object = map[string]any

func New(endpoint, cwd, exe, stateDir string) (*Client, error) {
	name, ok := strings.CutPrefix(endpoint, "npipe:////./pipe/")
	if !ok || name == "" || strings.ContainsAny(name, "/\\") {
		return nil, errors.New("expected a local named pipe endpoint")
	}
	t := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return winio.DialPipeContext(ctx, "\\\\.\\pipe\\"+name)
	}, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: 2 * time.Minute}
	return &Client{http: &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, cwd: cwd, exe: exe, stateDir: stateDir, managed: agentinstall.New(filepath.Join(stateDir, "agents"), nil)}, nil
}
func (c *Client) UseInstaller(in *agentinstall.Installer) { c.managed = in }
func (c *Client) Close()                                  { c.http.CloseIdleConnections() }

func (c *Client) request(ctx context.Context, path string, body any, read func(*json.Decoder) error) error {
	var buf bytes.Buffer
	method := "GET"
	if body != nil {
		method = "POST"
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "http://paddock/v1"+path, &buf)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		var e Error
		e.Status = resp.StatusCode
		var data struct{ Message string }
		json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&data)
		e.Message = data.Message
		if e.Message == "" {
			e.Message = resp.Status
		}
		return &e
	}
	if read == nil {
		_, err = io.Copy(io.Discard, resp.Body)
		return err
	}
	return read(json.NewDecoder(resp.Body))
}
func decode(v any) func(*json.Decoder) error {
	return func(d *json.Decoder) error { return d.Decode(v) }
}
func (c *Client) List(ctx context.Context) (items []Instance, err error) {
	err = c.request(ctx, "/instances", nil, decode(&items))
	return
}
func (c *Client) Sessions(ctx context.Context, cwd string, limit int, images ...string) (items []Session, err error) {
	if cwd == "" {
		cwd = c.cwd
	}
	q := url.Values{"cwd": {cwd}, "limit": {strconv.Itoa(limit)}, "image": images}
	err = c.request(ctx, "/sessions?"+q.Encode(), nil, decode(&items))
	return
}
func path(name string) string { return "/instances/" + url.PathEscape(name) + "/" }
func (c *Client) Open(ctx context.Context, name, image, cwd, session string) (inst Instance, err error) {
	if cwd == "" {
		cwd = c.cwd
	}
	server := object{"name": "libredive", "command": c.exe, "args": []string{"mcp"}, "env": []any{object{"name": "LIBREDIVE_STATE", "value": c.stateDir}}}
	if c.routes != nil {
		c.routes.bind(name, server)
	}
	body := object{"name": name, "image": image, "cwd": cwd, "mcpServers": []object{server}}
	env := map[string]string{}
	argv, err := c.managed.ManagedCommand(image, env)
	if err != nil {
		return inst, err
	}
	if session != "" {
		if err = c.managed.CarrySession(image, session); err != nil {
			return inst, err
		}
	}
	body["managedCommand"] = argv
	body["environment"] = env
	if session == "" {
		err = c.request(ctx, "/managed-instances", body, decode(&inst))
		return
	}
	body["sessionId"] = session
	// History is already in /events. Only the last load frame identifies the instance.
	err = c.request(ctx, "/managed-instances/load", body, func(d *json.Decoder) error {
		for {
			var ev Event
			if e := d.Decode(&ev); e != nil {
				if e == io.EOF {
					return io.ErrUnexpectedEOF
				}
				return e
			}
			var msg struct {
				Method string
				Params json.RawMessage
			}
			if e := json.Unmarshal(ev.Payload, &msg); e != nil {
				return e
			}
			switch msg.Method {
			case "paddock/instance":
				return json.Unmarshal(msg.Params, &inst)
			case "paddock/error":
				return fmt.Errorf("load: %s", msg.Params)
			}
		}
	})
	return
}
func (c *Client) State(ctx context.Context, name string) (s Snapshot, err error) {
	err = c.request(ctx, path(name)+"state", nil, decode(&s))
	return
}
func (c *Client) Turn(ctx context.Context, name string, prompt any, interrupt bool) (s Snapshot, err error) {
	err = c.request(ctx, path(name)+"turns", object{"params": object{"prompt": prompt}, "interrupt": interrupt}, decode(&s))
	return
}
func (c *Client) Cancel(ctx context.Context, name string, clear bool) error {
	return c.request(ctx, path(name)+"turns/cancel", object{"clearQueue": clear}, nil)
}
func (c *Client) Stop(ctx context.Context, name string) error {
	return c.request(ctx, path(name)+"stop", object{}, nil)
}
func (c *Client) Config(ctx context.Context, name, id string, value any) (s Snapshot, err error) {
	err = c.request(ctx, path(name)+"config", object{"configId": id, "value": value}, decode(&s))
	return
}
func (c *Client) AutoApprove(ctx context.Context, name string, enabled bool) (s Snapshot, err error) {
	err = c.request(ctx, path(name)+"auto-approve", object{"enabled": enabled}, decode(&s))
	return
}
func (c *Client) Respond(ctx context.Context, name string, id, result any) error {
	return c.request(ctx, path(name)+"exec", object{"jsonrpc": "2.0", "id": id, "result": result}, nil)
}
func (c *Client) Events(ctx context.Context, name string, since int64, follow bool, emit func(Event) error) error {
	return c.request(ctx, fmt.Sprintf("%sevents?since=%d&follow=%t", path(name), since, follow), nil, func(d *json.Decoder) error {
		for {
			var ev Event
			err := d.Decode(&ev)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if ev.Sequence <= since {
				continue
			}
			if err = emit(ev); err != nil {
				return err
			}
			since = ev.Sequence
		}
	})
}
