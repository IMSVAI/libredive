package agentinstall

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The bots' Claude Code and Codex keep their settings, sign-in and
// transcripts in folders of their own under this installer's root, not in
// the account's ~/.claude and ~/.codex. What the person set up for their own
// use there (MCP servers, plugins, memory) does not reach the bots, and the
// bots' conversations do not fill the person's history.
//
// Each agent's own override says where: CLAUDE_CONFIG_DIR and CODEX_HOME.
// Isolate puts them on this process's environment, as Activate does PATH, so
// sign-in, status and usage, which run the CLIs with it, see the same folder
// the bots do. ManagedCommand sets them on each bot as well.
type isolatedHome struct {
	env    string // the agent's own override
	folder string // under the installer's root
	dot    string // the account's folder it would otherwise use
}

var isolatedHomes = map[string]isolatedHome{
	"claude": {env: "CLAUDE_CONFIG_DIR", folder: "claude-config", dot: ".claude"},
	"codex":  {env: "CODEX_HOME", folder: "codex-config", dot: ".codex"},
}

// ClaudeConnectorsEnv keeps the connectors of the signed-in claude.ai account
// (Slack, Notion, ...) out of the bots' tools. Claude Code otherwise adds
// them to every session, wherever its configuration lives.
const ClaudeConnectorsEnv = "ENABLE_CLAUDEAI_MCP_SERVERS"

// codexConfig is written once into the bots' new CODEX_HOME. The apps of the
// signed-in ChatGPT account come with the account, not with config.toml's
// MCP servers, so only this turns them off. The person may edit the file
// afterwards; it is never written over.
const codexConfig = `# Codex for Libredive. Your own ~/.codex is not used here.
# Libredive wrote this file once and does not change it again.

[features]
# The apps connected to the ChatGPT account (Slack and others) stay out of
# the bots' tools. Set true to give them to every Codex bot.
apps = false
`

// agentHome is the bots' own folder for agent, made when missing.
func (in *Installer) agentHome(agent string) (string, error) {
	home, ok := isolatedHomes[agent]
	if !ok {
		return "", nil
	}
	dir := filepath.Join(in.root, home.folder)
	// Codex refuses a CODEX_HOME that does not exist.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("prepare the bots' %s folder: %w", agent, err)
	}
	if agent == "codex" {
		config := filepath.Join(dir, "config.toml")
		file, err := os.OpenFile(config, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, err = file.WriteString(codexConfig)
			err = errors.Join(err, file.Close())
		} else if errors.Is(err, fs.ErrExist) {
			err = nil
		}
		if err != nil {
			return "", fmt.Errorf("prepare the bots' Codex configuration: %w", err)
		}
	}
	return dir, nil
}

// isolate points one bot's environment at the bots' own folder for agent.
func (in *Installer) isolate(agent string, env map[string]string) error {
	dir, err := in.agentHome(agent)
	if err != nil || dir == "" {
		return err
	}
	env[isolatedHomes[agent].env] = dir
	if agent == "claude" {
		env[ClaudeConnectorsEnv] = "false"
	}
	return nil
}

// Isolate puts the bots' own folders on this process's environment, for
// what runs the CLIs here (sign-in, status, usage). It remembers where each
// agent kept its things before, for CarrySession.
func (in *Installer) Isolate() {
	if in == nil || !in.ok {
		return
	}
	in.pathMu.Lock()
	defer in.pathMu.Unlock()
	if in.before == nil {
		in.before = map[string]string{}
	}
	for agent, home := range isolatedHomes {
		dir, err := in.agentHome(agent)
		if err != nil {
			in.log.Printf("%v", err)
			continue
		}
		if _, seen := in.before[agent]; !seen {
			in.before[agent] = accountHome(home, dir)
		}
		if err := os.Setenv(home.env, dir); err != nil {
			in.log.Printf("the bots' %s folder: %v", agent, err)
		}
	}
	if err := os.Setenv(ClaudeConnectorsEnv, "false"); err != nil {
		in.log.Printf("claude.ai connectors: %v", err)
	}
}

// accountHome is where the agent kept its things before Base moved its bots:
// its override if this process was given one, else the account's folder.
func accountHome(home isolatedHome, ours string) string {
	if dir := strings.TrimSpace(os.Getenv(home.env)); dir != "" && filepath.Clean(dir) != filepath.Clean(ours) {
		return dir
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, home.dot)
}

// CarrySession copies one bot conversation, and only that, from where the
// agent kept it before into the bots' own folder, so a bot stopped before
// the move reopens it there. A copy that is already there and at least as
// new stays: the bot may have gone on in it since.
//
// Claude Code keeps a conversation as projects/<folder for the cwd>/<id>.jsonl,
// with <id>/ beside it for what its subagents and long outputs wrote, and the
// project's memory/ in the same folder. Codex keeps it as
// sessions/<yyyy>/<mm>/<dd>/rollout-<time>-<id>.jsonl and finds it there by
// its ID with nothing else carried (codex 0.171, 2026-12-10).
func (in *Installer) CarrySession(agent, sessionID string) error {
	if _, ok := isolatedHomes[agent]; !ok || in == nil || !in.ok || sessionID == "" {
		return nil
	}
	if strings.ContainsAny(sessionID, `/\.*?[`) {
		return fmt.Errorf("not a session ID: %q", sessionID)
	}
	in.pathMu.Lock()
	from := in.before[agent]
	in.pathMu.Unlock()
	to, err := in.agentHome(agent)
	if err != nil || from == "" || filepath.Clean(from) == filepath.Clean(to) {
		return err
	}
	var found []string
	switch agent {
	case "claude":
		found, _ = filepath.Glob(filepath.Join(from, "projects", "*", sessionID+".jsonl"))
	case "codex":
		for _, pattern := range []string{
			filepath.Join(from, "sessions", "*", "*", "*", "rollout-*-"+sessionID+".jsonl"),
			filepath.Join(from, "archived_sessions", "rollout-*-"+sessionID+".jsonl"),
		} {
			matches, _ := filepath.Glob(pattern)
			found = append(found, matches...)
		}
	}
	var errs []error
	for _, transcript := range found {
		rel, err := filepath.Rel(from, transcript)
		if err != nil {
			continue
		}
		errs = append(errs, copyNewer(transcript, filepath.Join(to, rel)))
		if agent != "claude" {
			continue
		}
		project := filepath.Dir(rel)
		// What its subagents and long outputs wrote, which the transcript
		// refers to, and the bot's memory for that working directory.
		errs = append(errs, copyTree(filepath.Join(from, project, sessionID), filepath.Join(to, project, sessionID)))
		if _, err := os.Stat(filepath.Join(to, project, "memory")); errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, copyTree(filepath.Join(from, project, "memory"), filepath.Join(to, project, "memory")))
		}
	}
	return errors.Join(errs...)
}

// copyTree copies a folder's regular files with copyNewer. A missing folder
// is nothing to copy. Links are not followed.
func copyTree(from, to string) error {
	if info, err := os.Lstat(from); err != nil || !info.IsDir() {
		return nil
	}
	return filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		return copyNewer(path, filepath.Join(to, rel))
	})
}

// copyNewer copies one file unless the destination's is at least as new,
// keeping the source's time so the next look compares the same thing. The
// file appears whole or not at all.
func copyNewer(from, to string) error {
	source, err := os.Lstat(from)
	if err != nil || !source.Mode().IsRegular() {
		return err
	}
	if have, err := os.Stat(to); err == nil && !have.ModTime().Before(source.ModTime()) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(to), ".carry-*")
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	err = errors.Join(err, out.Chmod(0o600), out.Close())
	if err == nil {
		err = os.Chtimes(out.Name(), time.Now(), source.ModTime())
	}
	if err == nil {
		err = os.Rename(out.Name(), to)
	}
	if err != nil {
		os.Remove(out.Name())
	}
	return err
}
