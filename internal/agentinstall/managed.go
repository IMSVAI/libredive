package agentinstall

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ManagedCommand finds the command only in Base's current installed version.
// ACP adapters run with the managed Node and resolve their embedded CLI there.
// A nil env checks files without preparing configuration or creating homes.
func (in *Installer) ManagedCommand(agent string, env map[string]string) ([]string, error) {
	fail := func(part string) ([]string, error) {
		return nil, fmt.Errorf("managed %s %s is missing or cannot run; install or repair it in Settings > Agents > Harnesses", agent, part)
	}
	r, known := recipes[agent]
	if !known || !in.Offers(agent) {
		return fail("installation")
	}
	dir := in.current(agent)
	if dir == "" || !filepath.IsAbs(dir) {
		return fail("installation")
	}
	if r.pkg == "" {
		spec := programs[agent]
		name := in.platform.program(r.cli)
		if spec.file != nil {
			name = spec.file(in.platform)
		}
		executable := filepath.Join(dir, spec.bin, name)
		if !in.managedFile(executable, true) {
			return fail("executable")
		}
		if agent == "opencode" && env != nil {
			root := filepath.Join(in.root, "opencode-config")
			if err := os.MkdirAll(filepath.Join(root, "opencode"), 0o700); err != nil {
				return nil, fmt.Errorf("prepare managed OpenCode configuration: %w", err)
			}
			env["XDG_CONFIG_HOME"] = root
			env["OPENCODE_CONFIG_DIR"] = filepath.Join(root, "opencode")
			env["OPENCODE_CONFIG"] = ""
			// Keep OpenCode's native signed-out models without importing paid
			// credentials from the environment or the user's auth.json.
			env["OPENCODE_AUTH_CONTENT"] = "{}"
			env["OPENCODE_API_KEY"] = ""
			env["OPENCODE_CONFIG_CONTENT"] = `{"enabled_providers":["opencode"]}`
		}
		args := []string{executable}
		if spec.acp != nil {
			args = append(args, spec.acp(in.platform)...)
		} else if agent == "grok" {
			args = append(args, "agent", "stdio")
		}
		return args, nil
	}

	nodeDir := in.current(nodeName)
	if nodeDir == "" {
		return fail("Node.js")
	}
	node := filepath.Join(in.nodeBin(nodeDir), in.platform.program(nodeName))
	if !in.managedFile(node, true) {
		return fail("Node.js")
	}
	modules := filepath.Join(dir, "node_modules")
	adapter := filepath.Join(modules, filepath.FromSlash(r.pkg), "dist", "index.js")
	if !in.managedFile(adapter, false) {
		return fail("ACP adapter")
	}
	if agent == "claude" {
		dirs, err := in.agentDirs(dir, r)
		if err != nil || !in.managedFile(filepath.Join(dirs[len(dirs)-1], in.platform.program(r.cli)), true) {
			return fail("bundled CLI")
		}
	} else {
		codexJS := filepath.Join(modules, "@openai", "codex", "bin", "codex.js")
		if !in.managedFile(codexJS, false) || !in.managedFile(in.codexNative(modules), true) {
			return fail("bundled CLI")
		}
	}
	if env == nil {
		return []string{node, adapter}, nil
	}
	// Not the account's ~/.claude or ~/.codex (isolate.go).
	if err := in.isolate(agent, env); err != nil {
		return nil, err
	}
	if agent == "claude" {
		// The adapter resolves the SDK's platform package from its own tree.
		// Its bundled mode also preserves ACP initialize's MCP configuration.
		env["CLAUDE_CODE_EXECUTABLE"] = ""
	} else {
		// A blank override makes the adapter use the pinned npm dependency
		// and its launcher, which adds its bundled support tools to PATH.
		env["CODEX_PATH"] = ""
	}
	// Avoid resolving npm dependencies outside of the managed tree.
	env["NODE_PATH"] = ""
	env["NODE_OPTIONS"] = ""
	return []string{node, adapter}, nil
}

func (in *Installer) managedFile(path string, executable bool) bool {
	info, err := os.Stat(path)
	if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() {
		return false
	}
	return !executable || in.platform.goos == "windows" || info.Mode().Perm()&0o111 != 0
}

func (in *Installer) codexNative(modules string) string {
	arch := "x86_64"
	if in.platform.cpu == "arm64" {
		arch = "aarch64"
	}
	platform := map[string]string{"linux": "unknown-linux-musl", "darwin": "apple-darwin", "windows": "pc-windows-msvc"}
	triple := arch + "-" + platform[in.platform.goos]
	return filepath.Join(modules, "@openai", "codex-"+in.platform.npm+"-"+in.platform.cpu, "vendor", triple, "bin", in.platform.program("codex"))
}

// CommandVersion reads the version from the install directory in the exact
// launch command. current can change between command resolution and launch.
func (in *Installer) CommandVersion(agent string, command []string) string {
	r, known := recipes[agent]
	if !known || len(command) == 0 {
		return ""
	}
	executable := command[0]
	if r.pkg != "" {
		if len(command) < 2 {
			return ""
		}
		executable = command[1]
	}
	relative, err := filepath.Rel(filepath.Join(in.root, agent), executable)
	if err != nil || !filepath.IsLocal(relative) {
		return ""
	}
	directory, _, found := strings.Cut(relative, string(filepath.Separator))
	version, _, named := strings.Cut(directory, "-")
	if !found || !named || numericVersion(version) == nil {
		return ""
	}
	return version
}

// ManagedUpgrade reports a newer installed harness that Base can actually
// launch. Checking the files does not start the harness or change its config.
func (in *Installer) ManagedUpgrade(agent, running string) string {
	old := numericVersion(running)
	if old == nil {
		return ""
	}
	command, err := in.ManagedCommand(agent, nil)
	if err != nil {
		return ""
	}
	version := in.CommandVersion(agent, command)
	if next := numericVersion(version); next != nil && slices.Compare(old, next) < 0 {
		return version
	}
	return ""
}
