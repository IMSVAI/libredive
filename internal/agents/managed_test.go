package agents

import (
	"context"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/IMSVAI/libredive/internal/agentinstall"
	"github.com/IMSVAI/libredive/internal/paddock"
)

func TestManagedGate(t *testing.T) {
	for _, tc := range []struct{ installed, login, noLogin, want bool }{
		{false, true, false, false}, {true, false, false, false}, {true, true, false, true}, {true, false, true, true}, {false, false, true, false},
	} {
		if (agentAccountStatus{Installed: tc.installed, LoggedIn: tc.login, NoSignIn: tc.noLogin}).ready() != tc.want {
			t.Fatal(tc)
		}
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, exe := range []string{"opencode.exe", "claude.exe", "codex.exe", "agy_acp_server.exe"} {
		if err := os.WriteFile(filepath.Join(dir, exe), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	svc := New(dir)
	defer svc.Close()
	if len(svc.ReadyAgents()) != 0 {
		t.Fatal("PATH satisfied onboarding")
	}
	for rel, data := range map[string]string{"agents/opencode/current": "1.19.6-test", "agents/opencode/1.19.6-test/bin/" + testProgram("opencode"): ""} {
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if ids := svc.ReadyAgents(); len(ids) != 1 || ids[0] != "opencode" {
		t.Fatal(ids)
	}
}

func TestDevManagedInstall(t *testing.T) {
	daemon := os.Getenv("LIBREDIVE_TEST_MANAGED_DAEMON")
	if daemon == "" || os.Getenv("LIBREDIVE_TEST_MANAGED_EXE") == "" {
		t.Skip("opt in to downloading OpenCode into disposable state")
	}
	dir := t.TempDir()
	for _, k := range []string{"USERPROFILE", "HOME", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "GEMINI_HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME"} {
		t.Setenv(k, dir)
	}
	for _, k := range []string{"PATH", "ENABLE_CLAUDEAI_MCP_SERVERS", "PADDOCK_IMAGE_CLAUDE_COMMAND", "PADDOCK_IMAGE_CODEX_COMMAND", "PADDOCK_IMAGE_OPENCODE_COMMAND", "PADDOCK_IMAGE_ANTIGRAVITY_COMMAND"} {
		t.Setenv(k, os.Getenv(k))
	}
	t.Setenv("PADDOCK_MANAGED_AGENTS_DIR", filepath.Join(dir, "agents"))
	svc := New(dir)
	defer svc.Close()
	if err := svc.Prepare(dir); err != nil {
		t.Fatal(err)
	}
	if len(svc.ReadyAgents()) != 0 {
		t.Fatal("external install detected")
	}
	mux := http.NewServeMux()
	svc.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings/agent-installs/opencode", nil))
	if rec.Code != 202 {
		t.Fatal(rec.Code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	for {
		p := svc.agentInstaller.Progress("opencode")
		if p != nil && p.State == agentinstall.Failed {
			t.Fatal(p.Error)
		}
		if p == nil {
			break
		}
		select {
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(250 * time.Millisecond):
		}
	}
	if ids := svc.ReadyAgents(); len(ids) != 1 || ids[0] != "opencode" {
		t.Fatal(ids)
	}
	t.Log("managed OpenCode installed, ACP probe and gate passed")
	endpoint := "npipe:////./pipe/libredive-dev-" + rand.Text()
	cmd := exec.CommandContext(ctx, daemon, "daemon", "--host", endpoint, "--state", filepath.Join(dir, "test.json"))
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); cmd.Wait() }()
	c, err := paddock.New(endpoint, dir, os.Getenv("LIBREDIVE_TEST_MANAGED_EXE"), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for i := 0; i < 50; i++ {
		if _, err = c.List(ctx); err == nil {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	room, err := c.Open(ctx, "managed-test", "opencode", dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(ctx, room.Name); err != nil {
		t.Fatal(err)
	}
	t.Log("private dev Paddock accepted managed OpenCode and stopped it")
}

// testProgram is name as the managed installer looks for it on this system.
func testProgram(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
