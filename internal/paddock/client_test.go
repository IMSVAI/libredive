package paddock

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

type route func(*http.Request) (*http.Response, error)

func (r route) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }
func TestProtocol(t *testing.T) {
	dir := t.TempDir()
	for rel, data := range map[string]string{"agents/opencode/current": "1.0.0-test", "agents/opencode/1.0.0-test/bin/opencode.exe": ""} {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err := New("npipe:////./pipe/libredive-test", "C:/work", "C:/program/libredive.exe", dir)
	if err != nil {
		t.Fatal(err)
	}
	c.http.Transport = route(func(r *http.Request) (*http.Response, error) {
		w := httptest.NewRecorder()
		switch r.URL.Path {
		case "/v1/managed-instances/load":
			var req struct {
				ManagedCommand []string
				Environment    map[string]string
				SessionID      string
				MCPServers     []struct {
					Command string
					Args    []string
					Env     []struct{ Name, Value string }
				}
			}
			if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.ManagedCommand) != 2 || !filepath.IsAbs(req.ManagedCommand[0]) || req.Environment["OPENCODE_AUTH_CONTENT"] != "{}" || req.SessionID != "s" || len(req.MCPServers) != 1 {
				t.Fatal("load body")
			}
			m := req.MCPServers[0]
			if m.Command != c.exe || m.Args[0] != "mcp" || m.Env[0].Name != "LIBREDIVE_STATE" || m.Env[0].Value != c.stateDir {
				t.Fatal(m)
			}
			fmt.Fprintln(w, `{"instance":"a","payload":{"method":"session/update"}}`)
			fmt.Fprintln(w, `{"instance":"a","payload":{"method":"paddock/instance","params":{"name":"a","sessionId":"s"}}}`)
		case "/v1/instances/a/events":
			if r.URL.Query().Get("since") != "7" || r.URL.Query().Get("follow") != "true" {
				t.Fatal(r.URL)
			}
			for _, n := range []int{7, 8, 8, 9} {
				fmt.Fprintf(w, "{\"sequence\":%d}\n", n)
			}
		case "/v1/instances/a/turns":
			w.WriteHeader(409)
			fmt.Fprint(w, `{"message":"busy"}`)
		default:
			t.Fatal(r.URL)
		}
		return w.Result(), nil
	})
	ctx := context.Background()
	if _, err := c.Open(ctx, "a", "codex", "", "s"); err == nil {
		t.Fatal("accepted missing managed agent")
	}
	i, err := c.Open(ctx, "a", "opencode", "", "s")
	if err != nil || i.Name != "a" || i.SessionID != "s" {
		t.Fatal(i, err)
	}
	n := int64(7)
	err = c.Events(ctx, "a", 7, true, func(e Event) error {
		n++
		if n != e.Sequence {
			t.Fatal(e)
		}
		return nil
	})
	if n != 9 || err != nil {
		t.Fatal(n, err)
	}
	_, err = c.Turn(ctx, "a", nil, false)
	var api *Error
	if !errors.As(err, &api) || api.Status != 409 || api.Message != "busy" {
		t.Fatal(err)
	}
}
