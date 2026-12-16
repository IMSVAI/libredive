package agentinstall

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func isolatedInstaller(t *testing.T) *Installer {
	t.Helper()
	platform, _ := platformOf("linux", "amd64")
	return &Installer{root: t.TempDir(), platform: platform, ok: true, log: log.New(io.Discard, "", 0)}
}

func writeFile(t *testing.T, path, contents string, at time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	if !at.IsZero() {
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestManagedClaudeAndCodexUseTheirOwnFolders(t *testing.T) {
	in := isolatedInstaller(t)
	for agent, key := range map[string]string{"claude": "CLAUDE_CONFIG_DIR", "codex": "CODEX_HOME"} {
		env := map[string]string{key: "/home/someone/." + agent}
		if err := in.isolate(agent, env); err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(in.root, agent+"-config")
		if env[key] != want {
			t.Fatalf("%s: %s=%q, want %q", agent, key, env[key], want)
		}
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Fatalf("%s folder: %v %v", agent, info, err)
		}
		if agent == "claude" && env[ClaudeConnectorsEnv] != "false" {
			t.Fatalf("claude.ai connectors left on: %v", env)
		}
		if agent == "codex" && env[ClaudeConnectorsEnv] != "" {
			t.Fatalf("codex was given Claude's setting: %v", env)
		}
	}
	config := filepath.Join(in.root, "codex-config", "config.toml")
	if text := readFile(t, config); !strings.Contains(text, "[features]\n") || !strings.Contains(text, "\napps = false\n") {
		t.Fatalf("codex config:\n%s", text)
	}
	// The person's edits stay.
	writeFile(t, config, "[features]\napps = true\n", time.Time{})
	if err := in.isolate("codex", map[string]string{}); err != nil {
		t.Fatal(err)
	}
	if text := readFile(t, config); text != "[features]\napps = true\n" {
		t.Fatalf("config.toml was written over:\n%s", text)
	}
	// Others are left alone.
	env := map[string]string{}
	if err := in.isolate("opencode", env); err != nil || len(env) != 0 {
		t.Fatalf("opencode: %v %v", env, err)
	}
}

func TestIsolateSetsTheProcessAndRemembersTheAccountsFolders(t *testing.T) {
	user := t.TempDir()
	t.Setenv("USERPROFILE", user)
	t.Setenv("HOME", user) // os.UserHomeDir outside Windows
	ownClaude := filepath.Join(t.TempDir(), "claude-elsewhere")
	t.Setenv("CLAUDE_CONFIG_DIR", ownClaude)
	t.Setenv("CODEX_HOME", "")
	t.Setenv(ClaudeConnectorsEnv, "")
	in := isolatedInstaller(t)
	in.Isolate()
	if got := os.Getenv("CLAUDE_CONFIG_DIR"); got != filepath.Join(in.root, "claude-config") {
		t.Fatalf("CLAUDE_CONFIG_DIR=%q", got)
	}
	if got := os.Getenv("CODEX_HOME"); got != filepath.Join(in.root, "codex-config") {
		t.Fatalf("CODEX_HOME=%q", got)
	}
	if os.Getenv(ClaudeConnectorsEnv) != "false" {
		t.Fatal("claude.ai connectors left on")
	}
	if in.before["claude"] != ownClaude || in.before["codex"] != filepath.Join(user, ".codex") {
		t.Fatalf("before: %v", in.before)
	}
	// Again (as after a restart that inherited it): still the account's.
	in.Isolate()
	if in.before["claude"] != ownClaude {
		t.Fatalf("before after a second Isolate: %v", in.before)
	}
	fresh := isolatedInstaller(t)
	fresh.root = in.root
	fresh.Isolate()
	if fresh.before["claude"] != filepath.Join(user, ".claude") {
		t.Fatalf("our own folder was taken for the account's: %v", fresh.before)
	}
}

func TestCarrySessionCopiesOnlyThatConversation(t *testing.T) {
	in := isolatedInstaller(t)
	old := t.TempDir()
	in.before = map[string]string{"claude": filepath.Join(old, ".claude"), "codex": filepath.Join(old, ".codex")}
	hour := time.Now().Add(-time.Hour).Truncate(time.Second)

	const id = "a314fbe9-e317-4504-890a-a0ddf21c51b8"
	project := filepath.Join(old, ".claude", "projects", "-home-u--imrs-bots-c-b")
	writeFile(t, filepath.Join(project, id+".jsonl"), "conversation\n", hour)
	writeFile(t, filepath.Join(project, id, "subagents", "agent-1.jsonl"), "sub\n", hour)
	writeFile(t, filepath.Join(project, "memory", "MEMORY.md"), "- note\n", hour)
	writeFile(t, filepath.Join(project, "other-session.jsonl"), "not this one\n", hour)
	writeFile(t, filepath.Join(old, ".claude", "settings.json"), `{"mcpServers":{}}`, hour)

	if err := in.CarrySession("claude", id); err != nil {
		t.Fatal(err)
	}
	ours := filepath.Join(in.root, "claude-config", "projects", "-home-u--imrs-bots-c-b")
	if readFile(t, filepath.Join(ours, id+".jsonl")) != "conversation\n" ||
		readFile(t, filepath.Join(ours, id, "subagents", "agent-1.jsonl")) != "sub\n" ||
		readFile(t, filepath.Join(ours, "memory", "MEMORY.md")) != "- note\n" {
		t.Fatal("the conversation was not carried whole")
	}
	for _, path := range []string{filepath.Join(ours, "other-session.jsonl"), filepath.Join(in.root, "claude-config", "settings.json")} {
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("carried more than the conversation: %s", path)
		}
	}
	if info, _ := os.Stat(filepath.Join(ours, id+".jsonl")); !info.ModTime().Equal(hour) {
		t.Fatalf("copy: %v %v", info.ModTime(), info.Mode())
	}

	// The bot went on in the copy: it stays.
	writeFile(t, filepath.Join(ours, id+".jsonl"), "conversation\nmore\n", time.Now())
	writeFile(t, filepath.Join(ours, "memory", "MEMORY.md"), "- newer\n", time.Time{})
	writeFile(t, filepath.Join(project, "memory", "MEMORY.md"), "- older\n", time.Now().Add(time.Hour))
	if err := in.CarrySession("claude", id); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(ours, id+".jsonl")) != "conversation\nmore\n" {
		t.Fatal("a newer copy was written over")
	}
	if readFile(t, filepath.Join(ours, "memory", "MEMORY.md")) != "- newer\n" {
		t.Fatal("the bots' memory was written over")
	}
	// The old process went on in the account's: that is newer.
	writeFile(t, filepath.Join(project, id+".jsonl"), "conversation\nmore\nlater\n", time.Now().Add(time.Hour))
	if err := in.CarrySession("claude", id); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(ours, id+".jsonl")) != "conversation\nmore\nlater\n" {
		t.Fatal("a newer original was not carried")
	}

	const thread = "01a259bd-5ca5-7ad0-97f3-e817a816f8f3"
	rollout := filepath.Join("sessions", "2026", "12", "09", "rollout-2026-12-09T07-38-31-"+thread+".jsonl")
	writeFile(t, filepath.Join(old, ".codex", rollout), "thread\n", hour)
	writeFile(t, filepath.Join(old, ".codex", "sessions", "2026", "12", "09", "rollout-2026-12-09T07-38-31-01a259bd-0000-7ad0-97f3-e817a816f8f3.jsonl"), "other\n", hour)
	if err := in.CarrySession("codex", thread); err != nil {
		t.Fatal(err)
	}
	if readFile(t, filepath.Join(in.root, "codex-config", rollout)) != "thread\n" {
		t.Fatal("the codex thread was not carried")
	}
	if matches, _ := filepath.Glob(filepath.Join(in.root, "codex-config", "sessions", "*", "*", "*", "*")); len(matches) != 1 {
		t.Fatalf("carried %v", matches)
	}

	// Nothing there, another agent, or no session: nothing happens.
	for _, c := range [][2]string{{"claude", "missing"}, {"opencode", id}, {"claude", ""}} {
		if err := in.CarrySession(c[0], c[1]); err != nil {
			t.Fatalf("%v: %v", c, err)
		}
	}
	for _, bad := range []string{"../x", "*", "a/b"} {
		if err := in.CarrySession("claude", bad); err == nil {
			t.Fatalf("%q was taken for a session ID", bad)
		}
	}
}
