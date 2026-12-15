// Package agentinstall installs the agents' programs for this account when
// the operator presses Install: for Claude Code and Codex a private Node and
// the ACP adapter, which brings the agent's own CLI with it, and for the
// others their one program (program.go). No administrator is needed, the
// account's PATH and its own installs are left as they are, and nothing is
// downloaded until asked.
package agentinstall

import (
	"embed"
	"runtime"
)

// locks pin every package of each install, and the integrity npm ci checks.
// To move an adapter, set its version here and in locks/<agent>/package.json,
// then in an empty folder with that file:
//
//	npm install --package-lock-only --ignore-scripts
//
//go:embed locks
var locks embed.FS

// nodeVersion is pinned with the checksums nodejs.org published for it. To
// move it, replace both from https://nodejs.org/dist/<version>/SHASUMS256.txt.
const nodeVersion = "v26.13.1"

// oldestNode is what the adapters run on.
const oldestNode = 22

var nodeSums = map[string]string{
	"darwin-arm64.tar.gz": "aec2514ea1ceb2ba52455e9ec65986f6749a06dd759e5db2a72e6889668c9735",
	"darwin-x64.tar.gz":   "82bb96078a24ca50b9c9a38f2379e6be6d87171fcd400fc14c8934b3bce96e2f",
	"linux-arm64.tar.gz":  "80a330b35415382878df18d41afbd106ea89bfb3be0087d6608e289a14c5cc7d",
	"linux-x64.tar.gz":    "518674de2b621728a5e4486f5fb3b7d2900bb3cc4aa97969edaa463db99f9778",
	"win-arm64.zip":       "181ebe431b90787113a9e4fc80d38ce86d37888a353a0386de44d2872e48cb97",
	"win-x64.zip":         "e2edda75bfb089654705cf65a13b58933bfd5f57148e8ebda916f58a2474f1f7",
}

// recipe is one agent. Its adapter and all that brings are pinned in locks.
type recipe struct {
	// downloadMB is about what a first install of an npm one downloads, Node
	// with it. A program's is its file's size.
	downloadMB int
	// pkg is empty for an agent that is one program.
	pkg     string
	version string
	// cli is the agent's own program, for sign-in and status.
	cli string
	// adapter is the package's program, and preferred the name paddock looks
	// for before it falls back to npx (its internal/engine/images.go).
	adapter   string
	preferred string
	// cliPackage, when the package links no cli of its own, is the start of
	// the name of the platform package that holds the program.
	cliPackage string
}

var recipes = map[string]recipe{
	"claude": {
		pkg: "@agentclientprotocol/claude-agent-acp", version: "0.109.1",
		downloadMB: 220,
		cli:        "claude", adapter: "claude-agent-acp", preferred: "claude-agent-acp",
		// The Agent SDK carries Claude Code itself. Installing
		// @anthropic-ai/claude-code too would download it a second time.
		cliPackage: "@anthropic-ai/claude-agent-sdk-",
	},
	"codex": {
		pkg: "@agentclientprotocol/codex-acp", version: "2.14.1",
		downloadMB: 240,
		cli:        "codex", adapter: "codex-acp", preferred: "codex-agent-acp",
	},
	"kilo":        {version: "7.8.32", cli: "kilo"},
	"copilot":     {version: "1.0.116", cli: "copilot"},
	"opencode":    {version: "1.19.6", cli: "opencode"},
	"antigravity": {version: "1.5.2", cli: "agy_acp_server"},
	"grok":        {version: "1.0.92", cli: "grok"},
}

// platform is how Node and npm name a system and a CPU.
type platform struct {
	goos, node, npm, cpu string
	musl                 bool
}

func thisPlatform() (platform, bool) {
	p, ok := platformOf(runtime.GOOS, runtime.GOARCH)
	p.musl = muslOnly()
	return p, ok
}

func platformOf(goos, goarch string) (platform, bool) {
	p := platform{goos: goos, node: goos, npm: goos}
	switch goos {
	case "windows":
		p.node, p.npm = "win", "win32"
	case "linux", "darwin":
	default:
		return platform{}, false
	}
	switch goarch {
	case "amd64":
		p.cpu = "x64"
	case "arm64":
		p.cpu = "arm64"
	default:
		return platform{}, false
	}
	return p, true
}

func (p platform) archive() string {
	if p.goos == "windows" {
		return p.node + "-" + p.cpu + ".zip"
	}
	return p.node + "-" + p.cpu + ".tar.gz"
}

func (p platform) program(name string) string {
	if p.goos == "windows" {
		return name + ".exe"
	}
	return name
}

// shim is the file npm links in node_modules/.bin that this system runs.
func (p platform) shim(name string) string {
	if p.goos == "windows" {
		return name + ".cmd"
	}
	return name
}
