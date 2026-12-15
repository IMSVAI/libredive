package agentinstall

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type entry struct {
	name, body, link string
}

func tarball(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	packed := gzip.NewWriter(&out)
	writer := tar.NewWriter(packed)
	for _, e := range entries {
		header := &tar.Header{Name: e.name, Mode: 0o755, Size: int64(len(e.body)), Typeflag: tar.TypeReg}
		if e.link != "" {
			header.Typeflag, header.Linkname, header.Size = tar.TypeSymlink, e.link, 0
		}
		if err := writer.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if writer.Close() != nil || packed.Close() != nil {
		t.Fatal("tar")
	}
	return out.Bytes()
}

func zipball(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var out bytes.Buffer
	writer := zip.NewWriter(&out)
	for _, e := range entries {
		file, err := writer.Create(e.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

type rig struct {
	*Installer
	downloads atomic.Int32
	installed []string
	npmError  string
	nodeError string
	hold      chan struct{}
	own       string // the account's node --version
}

// newRig is an installer for goos whose Node comes from a local server and
// whose npm is played.
func newRig(t *testing.T, goos string) *rig {
	t.Helper()
	p, ok := platformOf(goos, "amd64")
	if !ok {
		t.Fatal(goos)
	}
	top := "node-" + nodeVersion + "-" + p.node + "-x64/"
	var archive []byte
	if goos == "windows" {
		archive = zipball(t, entry{name: top + "node.exe"}, entry{name: top + "node_modules/npm/bin/npm-cli.js"})
	} else {
		archive = tarball(t, entry{name: top + "bin/node"}, entry{name: top + "lib/node_modules/npm/bin/npm-cli.js"}, entry{name: top + "bin/npx", link: "../lib/node_modules/npm/bin/npm-cli.js"})
	}
	r := &rig{}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		r.downloads.Add(1)
		_, _ = w.Write(archive)
	}))
	t.Cleanup(web.Close)
	sum := sha256.Sum256(archive)
	r.Installer = New(filepath.Join(t.TempDir(), "agents"), nil)
	r.platform, r.ok, r.dist = p, true, web.URL
	r.sums = map[string]string{p.archive(): hex.EncodeToString(sum[:])}
	r.probe = func(context.Context, string, []string, string, ...string) error { return nil }
	r.run = func(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
		if slices.Contains(args, "--version") {
			if strings.HasPrefix(name, r.root) {
				if r.nodeError != "" && filepath.Base(name) == r.platform.program(nodeName) {
					return []byte(r.nodeError), errors.New("exit status 127")
				}
				return []byte("1.0.0"), nil
			}
			return []byte(r.own), nil
		}
		if r.hold != nil {
			select {
			case <-r.hold:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		if r.npmError != "" {
			return []byte(r.npmError), errors.New("exit status 1")
		}
		for _, want := range []string{"--ignore-scripts", "--global=false", "--prefix"} {
			if !slices.Contains(args, want) {
				t.Errorf("npm without %s", want)
			}
		}
		if !strings.HasPrefix(name, r.root) || !strings.HasPrefix(args[0], r.root) {
			t.Errorf("not the private node and npm: %s %s", name, args[0])
		}
		if args[1] != "ci" {
			t.Errorf("not npm ci: %v", args)
		}
		var manifest struct {
			Dependencies map[string]string `json:"dependencies"`
		}
		data, err := os.ReadFile(filepath.Join(dir, "package.json"))
		if err != nil || json.Unmarshal(data, &manifest) != nil || len(manifest.Dependencies) != 1 {
			t.Errorf("package.json %s %v", data, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "package-lock.json")); err != nil {
			t.Errorf("no lockfile: %v", err)
		}
		pkg := ""
		for name, version := range manifest.Dependencies {
			pkg = name + "@" + version
		}
		r.installed = append(r.installed, pkg)
		bin := filepath.Join(dir, "node_modules", ".bin")
		if err := os.MkdirAll(bin, 0o755); err != nil {
			return nil, err
		}
		link := func(name string) {
			if goos == "windows" {
				for _, ext := range []string{"", ".cmd"} {
					if err := os.WriteFile(filepath.Join(bin, name+ext), []byte("shim of "+name), 0o755); err != nil {
						t.Error(err)
					}
				}
			} else if err := os.Symlink("../pkg/"+name+".js", filepath.Join(bin, name)); err != nil {
				t.Error(err)
			} else if err := os.MkdirAll(filepath.Join(dir, "node_modules", "pkg"), 0o755); err != nil {
				t.Error(err)
			} else if err := os.WriteFile(filepath.Join(dir, "node_modules", "pkg", name+".js"), nil, 0o755); err != nil {
				t.Error(err)
			}
		}
		if strings.Contains(pkg, "codex-acp") {
			link("codex-acp")
			link("codex")
		} else {
			link("claude-agent-acp")
			sdk := filepath.Join(dir, "node_modules", "@anthropic-ai", "claude-agent-sdk-"+p.npm+"-x64")
			if err := os.MkdirAll(sdk, 0o755); err != nil {
				return nil, err
			}
			if err := os.WriteFile(filepath.Join(sdk, p.program("claude")), nil, 0o755); err != nil {
				return nil, err
			}
		}
		return nil, nil
	}
	t.Cleanup(r.Close)
	return r
}

func (r *rig) finish(t *testing.T) Progress {
	t.Helper()
	select {
	case <-r.finished:
	case <-time.After(20 * time.Second):
		t.Fatal("the install did not end")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range r.progress {
		if p.State == Failed {
			return p
		}
	}
	return Progress{State: Done}
}

func TestInstall(t *testing.T) {
	for _, goos := range []string{"windows", "linux", "darwin"} {
		t.Run(goos, func(t *testing.T) {
			account := t.TempDir()
			t.Setenv("PATH", account)
			r := newRig(t, goos)
			for _, agent := range []string{"claude", "codex"} {
				if _, err := r.Start(agent); err != nil {
					t.Fatal(err)
				}
				if p := r.finish(t); p.State != Done {
					t.Fatalf("%s: %+v", agent, p)
				}
			}
			if r.downloads.Load() != 1 {
				t.Errorf("Node was downloaded %d times", r.downloads.Load())
			}
			if want := []string{"@agentclientprotocol/claude-agent-acp@0.109.1", "@agentclientprotocol/codex-acp@2.14.1"}; !slices.Equal(r.installed, want) {
				t.Errorf("installed %q", r.installed)
			}
			onPath := func(name string) string {
				for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
					if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
						return dir
					}
				}
				return ""
			}
			// What sign-in runs, and the names paddock looks for.
			for _, name := range []string{r.platform.program("node"), r.platform.program("claude"), r.platform.shim("codex"), "claude-agent-acp", "codex-agent-acp", r.platform.shim("codex-agent-acp")} {
				if onPath(name) == "" {
					t.Errorf("%s is not on PATH", name)
				}
			}
			if left, _ := filepath.Glob(filepath.Join(r.root, ".staging")); len(left) != 0 {
				t.Errorf("left %q", left)
			}

			before := os.Getenv("PATH")
			r.Activate()
			if os.Getenv("PATH") != before {
				t.Error("activating again changed PATH")
			}
			// Again, over one a bot may be running from.
			old := r.current("codex")
			if _, err := r.Start("codex"); err != nil {
				t.Fatal(err)
			}
			if p := r.finish(t); p.State != Done {
				t.Fatalf("again: %+v", p)
			}
			if _, err := os.Stat(old); err != nil || r.current("codex") == old {
				t.Error("the second install took the first's folder")
			}
			if strings.Contains(os.Getenv("PATH"), old) {
				t.Error("the old one stayed on PATH")
			}
		})
	}
}

func TestTheAccountsOwnKeepsPriority(t *testing.T) {
	for own, privateFirst := range map[string]bool{"": true, "v18.19.0": true, "v22.1.0": false} {
		account := t.TempDir()
		if own != "" {
			if err := os.WriteFile(filepath.Join(account, testProgram("node")), nil, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", account)
		r := newRig(t, runtime.GOOS)
		r.own = own
		if _, err := r.Start("codex"); err != nil {
			t.Fatal(err)
		}
		if p := r.finish(t); p.State != Done {
			t.Fatalf("%+v", p)
		}
		dirs := filepath.SplitList(os.Getenv("PATH"))
		if first := dirs[0] != account; first != privateFirst {
			t.Errorf("own node %q: PATH %q", own, dirs)
		}
		if slices.Index(dirs, account) > slices.IndexFunc(dirs, func(d string) bool { return strings.HasSuffix(d, ".bin") }) {
			t.Errorf("own node %q: the account's programs lost priority: %q", own, dirs)
		}
	}
}

func TestFailuresLeaveNothingInUse(t *testing.T) {
	account := t.TempDir()
	t.Setenv("PATH", account)
	r := newRig(t, "linux")
	good := r.sums
	r.sums = map[string]string{r.platform.archive(): strings.Repeat("0", 64)}
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if p := r.finish(t); !strings.Contains(p.Error, "checksum") || r.current("node") != "" {
		t.Fatalf("a bad download: %+v", p)
	}
	r.sums = good
	r.npmError = "npm error code ENOTFOUND\nnpm error network request failed"
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if p := r.finish(t); !strings.Contains(p.Error, "ENOTFOUND") || r.current("codex") != "" || os.Getenv("PATH") != account {
		t.Fatalf("npm failed: %+v", p)
	}
	// Retry.
	r.npmError = ""
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if p := r.finish(t); p.State != Done || r.Progress("codex") != nil {
		t.Fatalf("retry: %+v", p)
	}
}

func TestOneAtATimeAndCloseEndsIt(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	r := newRig(t, "linux")
	r.hold = make(chan struct{})
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Start("codex"); err != nil {
		t.Errorf("pressing twice: %v", err)
	}
	if p, err := r.Start("claude"); err != nil || p.State != Queued {
		t.Errorf("expected queued install: %+v %v", p, err)
	}
	if _, err := r.Start("nothing"); !errors.Is(err, ErrUnknown) {
		t.Errorf("no recipe: %v", err)
	}
	r.Close()
	if r.current("codex") != "" {
		t.Error("a cancelled install is in use")
	}
}

func TestUnpackStaysInside(t *testing.T) {
	for name, data := range map[string][]byte{
		"up.tar.gz":   tarball(t, entry{name: "top/../../escaped"}),
		"link.tar.gz": tarball(t, entry{name: "top/l", link: "../../elsewhere"}),
		"abs.tar.gz":  tarball(t, entry{name: "top/l", link: "/etc/passwd"}),
		"up.zip":      zipball(t, entry{name: "top/../../escaped"}),
	} {
		base := t.TempDir()
		file := filepath.Join(base, name)
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
		if unpack(file, filepath.Join(base, "a", "b"), false) == nil {
			t.Errorf("%s was unpacked", name)
		}
		if _, err := os.Stat(filepath.Join(base, "escaped")); err == nil {
			t.Errorf("%s wrote outside", name)
		}
	}
}

// A CLI beside no Node, or one too old for the adapters, still needs Install.
func TestCanRunNeedsANewEnoughNode(t *testing.T) {
	for own, want := range map[string]bool{"": false, "v18.19.0": false, "v22.1.0": true} {
		account := t.TempDir()
		names := []string{"claude", "npx"}
		if own != "" {
			names = append(names, "node")
		}
		for _, name := range names {
			if err := os.WriteFile(filepath.Join(account, testProgram(name)), nil, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		t.Setenv("PATH", account)
		r := newRig(t, runtime.GOOS)
		r.own = own
		if got := r.CanRun("claude"); got != want {
			t.Errorf("own node %q: CanRun = %t", own, got)
		}
	}
}

func TestCodexNeedsAdapterOrNpx(t *testing.T) {
	for _, tc := range []struct {
		name   string
		runner string
	}{
		{name: "Node and npm only"},
		{name: "npx fallback", runner: "npx"},
		{name: "installed adapter", runner: "codex-agent-acp"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bin := t.TempDir()
			t.Setenv("PATH", bin)
			for _, name := range []string{"codex", "node", "npm", tc.runner} {
				if name == "" {
					continue
				}
				if err := os.WriteFile(filepath.Join(bin, testProgram(name)), nil, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			r := newRig(t, runtime.GOOS)
			r.own = "v22.1.0"
			if got := r.CanRun("codex"); got != (tc.runner != "") {
				t.Fatalf("CanRun = %t with runner %q", got, tc.runner)
			}
		})
	}
}

func TestANodeThatCannotRunIsNotKept(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	r := newRig(t, "linux")
	r.nodeError = "node: /lib/libc.so.6: version `GLIBC_2.28' not found"
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if p := r.finish(t); !strings.Contains(p.Error, "does not run on this computer") || !strings.Contains(p.Error, "GLIBC_2.28") || r.current("node") != "" {
		t.Fatalf("%+v, node %q", p, r.current("node"))
	}
}

func TestErrorsShowNoProxyPassword(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, secret := range []string{"hunter2", "p@ss"} {
		r := newRig(t, "linux")
		r.npmError = "npm error connect ECONNREFUSED http://ada:" + secret + "@proxy.example:8080/"
		if _, err := r.Start("codex"); err != nil {
			t.Fatal(err)
		}
		if p := r.finish(t); strings.Contains(p.Error, "ada") || strings.Contains(p.Error, secret) || !strings.Contains(p.Error, "proxy.example:8080") {
			t.Fatalf("%q", p.Error)
		}
	}
}

func TestQueuedInstallRunsAfterFailure(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	r := newRig(t, "linux")
	t.Cleanup(r.Close)
	r.hold = make(chan struct{})
	r.npmError = "synthetic npm failure"

	for _, agent := range []string{"codex", "claude", "claude"} {
		p, err := r.Start(agent)
		if err != nil || (agent == "claude" && p.State != Queued) {
			t.Fatalf("%s: %+v %v", agent, p, err)
		}
	}
	r.mu.Lock()
	queued := slices.Clone(r.queue)
	r.mu.Unlock()
	if !slices.Equal(queued, []string{"claude"}) {
		t.Fatalf("queue: %v", queued)
	}
	close(r.hold)
	deadline := time.After(5 * time.Second)
	for {
		first, second := r.Progress("codex"), r.Progress("claude")
		if second != nil && second.State == Failed {
			if first == nil || first.State != Failed {
				t.Fatal("queued job ran before the first job ended")
			}
			return
		}
		select {
		case <-deadline:
			t.Fatalf("queue did not advance: %+v %+v", first, second)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestManualManagedUpdate(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	r := newRig(t, "linux")
	target := recipes["codex"].version
	for agent, recipe := range recipes {
		if numericVersion(recipe.version) == nil {
			t.Fatalf("%s pin not comparable", agent)
		}
	}
	for _, tc := range []struct{ dir, installed, update string }{
		{"unknown", "", ""},
		{"99.0.0-newer", "99.0.0", ""},
		{target + "-same", target, ""},
		{"2.9.0-old", "2.9.0", target},
	} {
		if err := r.publish("codex", tc.dir, t.TempDir()); err != nil {
			t.Fatal(err)
		}
		if current, update := r.ManagedVersions("codex"); current != tc.installed || update != tc.update {
			t.Fatalf("%s: got %q → %q", tc.dir, current, update)
		}
	}
	old := r.current("codex")
	if r.downloads.Load() != 0 {
		t.Fatal("checking downloaded files")
	}
	r.npmError = "fixture failure"
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if r.finish(t).State != Failed || r.current("codex") != old {
		t.Fatal("failed install replaced current")
	}
	r.npmError = ""
	if _, err := r.Start("codex"); err != nil {
		t.Fatal(err)
	}
	if p := r.finish(t); p.State != Done {
		t.Fatalf("retry: %+v", p)
	}
	if current, update := r.ManagedVersions("codex"); current != target || update != "" {
		t.Fatalf("after update %q → %q", current, update)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("old session lost its directory", err)
	}
}

func testProgram(name string) string {
	p, _ := platformOf(runtime.GOOS, "amd64")
	return p.program(name)
}
