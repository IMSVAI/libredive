package agentinstall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestManagedCommandUsesOnlyPinnedRuntime(t *testing.T) {
	for _, goos := range []string{runtime.GOOS} {
		t.Run(goos, func(t *testing.T) {
			platform, _ := platformOf(goos, "amd64")
			in := &Installer{root: t.TempDir(), platform: platform, ok: true}
			write := func(path, contents string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(contents), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			node := filepath.Join(in.nodeBin(filepath.Join(in.root, nodeName, "test")), platform.program(nodeName))
			write(filepath.Join(in.root, nodeName, currentFile), "test")
			write(node, "")
			for _, name := range []string{"claude", "codex"} {
				dir := filepath.Join(in.root, name, "test")
				write(filepath.Join(in.root, name, currentFile), "test")
				modules := filepath.Join(dir, "node_modules")
				r := recipes[name]
				adapter := filepath.Join(modules, filepath.FromSlash(r.pkg), "dist", "index.js")
				write(adapter, "")
				native := in.codexNative(modules)
				if name == "claude" {
					native = filepath.Join(modules, filepath.FromSlash(r.cliPackage+platform.npm+"-"+platform.cpu), platform.program(name))
				} else {
					write(filepath.Join(modules, "@openai", "codex", "bin", "codex.js"), "")
				}
				env := map[string]string{"PATH": t.TempDir(), "CODEX_PATH": "external", "CLAUDE_CODE_EXECUTABLE": "external"}
				if _, err := in.ManagedCommand(name, env); err == nil || !strings.Contains(err.Error(), "Settings") {
					t.Fatalf("missing child CLI was accepted: %v", err)
				}
				write(native, "")
				if _, err := in.ManagedCommand(name, nil); err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(in.root, name+"-config")); !os.IsNotExist(err) {
					t.Fatal("checking installation created a configuration directory")
				}
				cmd, err := in.ManagedCommand(name, env)
				if err != nil || len(cmd) != 2 || cmd[0] != node || cmd[1] != adapter {
					t.Fatalf("managed %s argv %q: %v", name, cmd, err)
				}
				if cli, err := in.CLI(name); err != nil || cli != native {
					t.Fatalf("wrong native CLI: %v %v", cli, err)
				}
				override := map[string]string{"codex": "CODEX_PATH", "claude": "CLAUDE_CODE_EXECUTABLE"}[name]
				if value := env[override]; value != "" {
					t.Fatalf("external CLI override remained: %q", value)
				}
			}
		})
	}
}

func TestManagedOpenCodeUsesSeparateConfig(t *testing.T) {
	platform, _ := platformOf(runtime.GOOS, "amd64")
	root := t.TempDir()
	in := &Installer{root: root, platform: platform, ok: true}
	dir := filepath.Join(root, "opencode", "test")
	executable := filepath.Join(dir, programs["opencode"].bin, platform.program("opencode"))
	if err := os.MkdirAll(filepath.Dir(executable), 0700); err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]string{
		filepath.Join(root, "opencode", currentFile): "test",
		executable: "",
	} {
		if err := os.WriteFile(path, []byte(value), 0700); err != nil {
			t.Fatal(err)
		}
	}
	userConfig := t.TempDir()
	env := map[string]string{"XDG_CONFIG_HOME": userConfig, "OPENCODE_CONFIG": filepath.Join(userConfig, "native.json")}
	if _, err := in.ManagedCommand("opencode", env); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "opencode-config")
	if env["XDG_CONFIG_HOME"] != want || env["OPENCODE_CONFIG_DIR"] != filepath.Join(want, "opencode") ||
		env["OPENCODE_CONFIG"] != "" || env["OPENCODE_AUTH_CONTENT"] != "{}" || env["OPENCODE_API_KEY"] != "" ||
		env["OPENCODE_CONFIG_CONTENT"] != `{"enabled_providers":["opencode"]}` {
		t.Fatalf("managed OpenCode retained an external config path: %v", env)
	}
}

func TestManagedUpgradeUsesPublishedRunnableVersion(t *testing.T) {
	platform, _ := platformOf(runtime.GOOS, "amd64")
	in := &Installer{root: t.TempDir(), platform: platform, ok: true}
	publish := func(directory string, runnable bool) {
		t.Helper()
		dir := filepath.Join(in.root, "opencode", directory)
		executable := filepath.Join(dir, programs["opencode"].bin, platform.program("opencode"))
		if err := os.MkdirAll(filepath.Dir(executable), 0700); err != nil {
			t.Fatal(err)
		}
		if runnable {
			if err := os.WriteFile(executable, nil, 0700); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(in.root, "opencode", currentFile), []byte(directory), 0600); err != nil {
			t.Fatal(err)
		}
	}
	publish("1.9.0-first", true)
	start, err := in.ManagedCommand("opencode", nil)
	if err != nil {
		t.Fatal(err)
	}
	publish("1.10.0-next", true)
	running := in.CommandVersion("opencode", start)
	if running != "1.9.0" || in.ManagedUpgrade("opencode", running) != "1.10.0" {
		t.Fatalf("wrong launch version or upgrade: %q", running)
	}
	for _, version := range []string{"", "1.10.0", "2.0.0"} {
		if got := in.ManagedUpgrade("opencode", version); got != "" {
			t.Fatalf("unexpected upgrade from %q to %q", version, got)
		}
	}
	publish("2.0.0-incomplete", false)
	if got := in.ManagedUpgrade("opencode", running); got != "" {
		t.Fatalf("incomplete installation advertised as %q", got)
	}
	adapter := filepath.Join(in.root, "codex", "0.1.2-launch", "node_modules", "codex", "dist", "index.js")
	if got := in.CommandVersion("codex", []string{"/node/22.0.0-runtime/bin/node", adapter}); got != "0.1.2" {
		t.Fatalf("adapter version = %q", got)
	}
	if got := in.CommandVersion("opencode", []string{filepath.Join(t.TempDir(), "1.9.0-fake", "opencode")}); got != "" {
		t.Fatalf("external command version = %q", got)
	}
}
