package agentinstall

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/andybalholm/brotli"
)

func compressed(t *testing.T, text string) string {
	t.Helper()
	var out bytes.Buffer
	writer := brotli.NewWriter(&out)
	if _, err := writer.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestInstallPrograms(t *testing.T) {
	kept := artifacts
	t.Cleanup(func() { artifacts = kept })
	for _, goos := range []string{"windows", "linux", "darwin"} {
		if goos != "windows" && runtime.GOOS == "windows" {
			continue
		}
		exe, par := "", ".par"
		if goos == "windows" {
			exe, par = ".exe", ".exe"
		}
		for agent, test := range map[string]struct {
			archive []byte
			suffix  string
			program string
			botArgs []string
		}{
			"copilot":  {tarball(t, entry{name: "copilot" + exe, body: "program"}), ".tar.gz", "copilot" + exe, []string{"--acp", "--stdio"}},
			"kilo":     {zipball(t, entry{name: "kilo" + exe, body: "program"}), ".zip", "kilo" + exe, []string{"acp"}},
			"opencode": {tarball(t, entry{name: "package/package.json"}, entry{name: "package/bin/opencode" + exe, body: "program"}), ".tgz", "opencode" + exe, []string{"acp"}},
			"antigravity": {zipball(t, entry{name: "agy_acp_server" + par, body: "program"}, entry{name: "localharness_external" + exe}), ".zip",
				"agy_acp_server" + exe, AntigravityArgs(goos)},
			"grok": {tarball(t, entry{name: "package/bin/grok" + exe + ".br", body: compressed(t, "program")}), ".tgz", "grok" + exe, nil},
		} {
			t.Run(goos+"/"+agent, func(t *testing.T) {
				account := t.TempDir()
				t.Setenv("PATH", account)
				web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(test.archive) }))
				defer web.Close()
				sum := sha256.Sum256(test.archive)
				file := artifact{url: web.URL + "/file" + test.suffix, digest: "sha256:" + hex.EncodeToString(sum[:]), size: int64(len(test.archive))}
				artifacts = map[string]map[string]artifact{agent: {goos + "-x64": file}}
				r := newRig(t, goos)
				var bot []string
				probed := false
				r.probe = func(_ context.Context, _ string, _ []string, program string, args ...string) error {
					probed, bot = true, args
					return nil
				}
				if _, err := r.Start(agent); err != nil {
					t.Fatal(err)
				}
				if p := r.finish(t); p.State != Done {
					t.Fatalf("%+v", p)
				}
				if r.downloads.Load() != 0 || len(r.installed) != 0 {
					t.Error("it downloaded Node or ran npm")
				}
				if probed != (agent != "grok") || !slices.Equal(bot, test.botArgs) {
					t.Errorf("probed %t as a bot with %q", probed, bot)
				}
				found := ""
				for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
					if data, err := os.ReadFile(filepath.Join(dir, test.program)); err == nil {
						found = string(data)
					}
				}
				if found != "program" {
					t.Errorf("%s on PATH holds %q", test.program, found)
				}
			})
		}
	}
}

func TestAWrongOrLongerFileIsNotUsed(t *testing.T) {
	kept := artifacts
	t.Cleanup(func() { artifacts = kept })
	data := tarball(t, entry{name: "package/bin/opencode", body: "program"})
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(data) }))
	defer web.Close()
	sum := sha256.Sum256(data)
	for want, file := range map[string]artifact{
		"checksum":  {url: web.URL + "/o.tgz", digest: "sha512:" + strings.Repeat("0", 128), size: int64(len(data))},
		"too large": {url: web.URL + "/o.tgz", digest: "sha256:" + hex.EncodeToString(sum[:]), size: int64(len(data)) - 1},
	} {
		t.Setenv("PATH", t.TempDir())
		artifacts = map[string]map[string]artifact{"opencode": {"linux-x64": file}}
		r := newRig(t, "linux")
		if _, err := r.Start("opencode"); err != nil {
			t.Fatal(err)
		}
		if p := r.finish(t); !strings.Contains(p.Error, want) || r.current("opencode") != "" {
			t.Errorf("%s: %+v", want, p)
		}
	}
}

// Every agent that is a program has a pinned file on all six platforms,
// only from its own publisher.
func TestArtifacts(t *testing.T) {
	from := map[string]string{
		"kilo":        "https://github.com/Kilo-Org/kilocode/releases/download/",
		"copilot":     "https://github.com/github/copilot-cli/releases/download/",
		"opencode":    "https://registry.npmjs.org/opencode-",
		"grok":        "https://registry.npmjs.org/@xai-official/grok-",
		"antigravity": "https://dl.google.com/agy-extensions/releases/",
	}
	digest := regexp.MustCompile(`^(sha256:[0-9a-f]{64}|sha512:[0-9a-f]{128})$`)
	for agent, r := range recipes {
		if r.pkg != "" {
			continue
		}
		if _, found := programs[agent]; !found {
			t.Errorf("%s has no layout", agent)
		}
		for _, platform := range []string{"linux-x64", "linux-arm64", "darwin-x64", "darwin-arm64", "windows-x64", "windows-arm64"} {
			if _, found := artifacts[agent][platform]; !found {
				t.Errorf("%s has nothing for %s", agent, platform)
			}
		}
		for platform, file := range artifacts[agent] {
			if !strings.HasPrefix(file.url, from[agent]) || !strings.Contains(file.url, r.version) || !digest.MatchString(file.digest) || file.size < 10<<20 || file.size > 320<<20 {
				t.Errorf("%s %s: %+v", agent, platform, file)
			}
		}
	}
}

func TestOnlyLinuxAntigravityGetsUID(t *testing.T) {
	for goos, want := range map[string][]string{"linux": {"--uid="}, "windows": nil, "darwin": nil} {
		if got := AntigravityArgs(goos); !slices.Equal(got, want) {
			t.Errorf("%s: %q", goos, got)
		}
	}
}

func TestMuslGetsItsOwnBuild(t *testing.T) {
	r := newRig(t, "linux")
	r.platform.musl = true
	if file, found := r.artifactFor("opencode"); !found || !strings.Contains(file.url, "-musl") {
		t.Errorf("opencode %+v", file)
	}
	if file, found := r.artifactFor("grok"); !found || !strings.Contains(file.url, "grok-linux-x64") {
		t.Errorf("grok %+v", file)
	}
}
