package agentinstall

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"log"
	"maps"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	installTimeout = 30 * time.Minute
	checkTimeout   = 2 * time.Minute
	probeTimeout   = 5 * time.Second
	maxDownload    = 200 << 20
	currentFile    = "current"
	nodeName       = "node"
)

// The steps of an install, as the page names them.
const (
	StepDownload = "node"
	StepPackage  = "package"
	StepFiles    = "download"
	StepUnpack   = "unpack"
	StepCheck    = "check"
)

// The states of an install.
const (
	Queued  = "queued"
	Running = "running"
	Done    = "done"
	Failed  = "failed"
)

var (
	// ErrUnknown is an agent there is no install for.
	ErrUnknown = errors.New("there is no install for this agent on this system")
)

// Progress is one install as the page shows it.
type Progress struct {
	State string `json:"state"`
	Step  string `json:"step,omitempty"`
	// Percent is present for a download with a known byte count.
	Percent *int   `json:"percent,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Installer installs under one folder and puts that on this process's PATH,
// which is what sign-in, status and the bots it starts are given.
type Installer struct {
	root     string
	log      *log.Logger
	platform platform
	ok       bool
	client   *http.Client
	dist     string
	sums     map[string]string
	run      func(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error)
	probe    func(ctx context.Context, dir string, env []string, program string, args ...string) error

	before map[string]string
	pathMu sync.Mutex
	added  []string

	mu       sync.Mutex
	busy     string
	queue    []string
	progress map[string]Progress
	cancel   context.CancelFunc
	finished chan struct{}
	closed   bool
}

// New installs under root. It touches nothing until asked.
func New(root string, logger *log.Logger) *Installer {
	if logger == nil {
		logger = log.New(io.Discard, "", 0)
	}
	p, ok := thisPlatform()
	return &Installer{
		root: root, log: logger, platform: p, ok: ok,
		client:   &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment, TLSHandshakeTimeout: 20 * time.Second, ResponseHeaderTimeout: 30 * time.Second}},
		dist:     "https://nodejs.org/dist",
		sums:     nodeSums,
		run:      runProgram,
		probe:    probeACP,
		progress: map[string]Progress{},
	}
}

func runProgram(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, env
	hideWindow(cmd)
	cmd.WaitDelay = 5 * time.Second
	return cmd.CombinedOutput()
}

// Offers is whether agent has an install here.
func (in *Installer) Offers(agent string) bool {
	if in == nil || !in.ok {
		return false
	}
	r, known := recipes[agent]
	if known && r.pkg == "" {
		_, known = in.artifactFor(agent)
	}
	return known
}

// DownloadMB is about what installing agent downloads.
func (in *Installer) DownloadMB(agent string) int {
	if !in.Offers(agent) {
		return 0
	}
	if r := recipes[agent]; r.pkg != "" {
		return r.downloadMB
	}
	file, _ := in.artifactFor(agent)
	return int(file.size/1_000_000) + 1
}

// CanRun is whether a bot of agent could start with what is on PATH: a Node
// new enough, and its adapter or npx to fetch that.
func (in *Installer) CanRun(agent string) bool {
	r, known := recipes[agent]
	if !known {
		return true
	}
	if r.pkg == "" {
		_, err := exec.LookPath(r.cli)
		return err == nil
	}
	if in.nodeMajor(filepath.SplitList(os.Getenv("PATH"))) < oldestNode {
		return false
	}
	for _, name := range []string{r.preferred, "npx"} {
		if _, err := exec.LookPath(name); err == nil {
			return true
		}
	}
	return false
}

// ManagedVersions compares the version recorded by publish with this Base's
// pinned recipe. A channel switch must not offer an older pin as an update.
func (in *Installer) ManagedVersions(agent string) (installed, update string) {
	if !in.Offers(agent) {
		return "", ""
	}
	name, _, _ := strings.Cut(filepath.Base(in.current(agent)), "-")
	target := recipes[agent].version
	old, next := numericVersion(name), numericVersion(target)
	if old == nil || next == nil {
		return "", ""
	}
	if slices.Compare(old, next) < 0 {
		return name, target
	}
	return name, ""
}

// Managed recipes use three unsigned decimal components.
func numericVersion(version string) []uint64 {
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return nil
	}
	numbers := make([]uint64, 3)
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return nil
		}
		numbers[i] = n
	}
	return numbers
}

// Progress is agent's running or failed install.
func (in *Installer) Progress(agent string) *Progress {
	if in == nil {
		return nil
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	p, found := in.progress[agent]
	if !found || p.State == Done {
		return nil
	}
	return &p
}

// Start begins installing agent and returns at once. Starting the one that
// runs is not an error.
func (in *Installer) Start(agent string) (Progress, error) {
	if !in.Offers(agent) {
		return Progress{}, ErrUnknown
	}
	in.mu.Lock()
	defer in.mu.Unlock()
	if in.closed {
		return Progress{}, context.Canceled
	}
	if in.busy == agent || in.progress[agent].State == Queued {
		return in.progress[agent], nil
	}
	if in.busy != "" {
		in.queue = append(in.queue, agent)
		queued := Progress{State: Queued}
		in.progress[agent] = queued
		return queued, nil
	}
	return in.startLocked(agent), nil
}

func (in *Installer) startLocked(agent string) Progress {
	ctx, cancel := context.WithTimeout(context.Background(), installTimeout)
	finished := make(chan struct{})
	in.busy, in.cancel, in.finished = agent, cancel, finished
	step := StepDownload
	if recipes[agent].pkg == "" {
		step = StepFiles
	}
	started := Progress{State: Running, Step: step}
	if recipes[agent].pkg == "" {
		started.Step = StepFiles
	}
	in.progress[agent] = started
	go func() {
		defer close(finished)
		defer cancel()
		err := in.install(ctx, agent)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			err = fmt.Errorf("it was not done within %d minutes", int(installTimeout.Minutes()))
		}
		in.mu.Lock()
		defer in.mu.Unlock()
		in.busy = ""
		if err != nil {
			why := hideCredentials(err.Error())
			in.progress[agent] = Progress{State: Failed, Step: in.progress[agent].Step, Error: why}
			in.log.Printf("install %s: %s", agent, why)
		} else {
			in.progress[agent] = Progress{State: Done}
			in.log.Printf("installed %s %s in %s", agent, recipes[agent].version, in.root)
		}
		if !in.closed && len(in.queue) > 0 {
			next := in.queue[0]
			in.queue = in.queue[1:]
			in.startLocked(next)
		}
	}()
	return started
}

// Close ends a running install and waits for it. What it had staged is
// never taken for an install.
func (in *Installer) Close() {
	if in == nil {
		return
	}
	in.mu.Lock()
	in.closed = true
	for _, agent := range in.queue {
		delete(in.progress, agent)
	}
	in.queue = nil
	cancel, finished := in.cancel, in.finished
	in.mu.Unlock()
	if cancel != nil {
		cancel()
		<-finished
	}
}

func (in *Installer) step(agent, step string, percent int) {
	in.mu.Lock()
	defer in.mu.Unlock()
	progress := Progress{State: Running, Step: step}
	if percent >= 0 {
		progress.Percent = &percent
	}
	in.progress[agent] = progress
}

func (in *Installer) install(ctx context.Context, agent string) error {
	if err := os.MkdirAll(in.root, 0o700); err != nil {
		return err
	}
	staging := filepath.Join(in.root, ".staging")
	if err := os.RemoveAll(staging); err != nil {
		return fmt.Errorf("clear the last attempt: %w", err)
	}
	if err := os.Mkdir(staging, 0o700); err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	work := filepath.Join(staging, agent)
	var err error
	if recipes[agent].pkg == "" {
		err = in.installProgram(ctx, agent, staging, work)
	} else {
		err = in.installPackage(ctx, agent, staging, work)
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// A folder of its own each time: on Windows a running bot holds the one
	// it was started from.
	name := recipes[agent].version + "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := in.publish(agent, name, work); err != nil {
		return err
	}
	in.Activate()
	return nil
}

// installPackage puts an agent that is an npm adapter into work.
func (in *Installer) installPackage(ctx context.Context, agent, staging, work string) error {
	node, err := in.ensureNode(ctx, agent, staging)
	if err != nil {
		return fmt.Errorf("Node.js: %w", err)
	}

	in.step(agent, StepPackage, -1)
	r := recipes[agent]
	if err := os.Mkdir(work, 0o755); err != nil {
		return err
	}
	// A folder of its own, so npm climbs to no project above it.
	for _, name := range []string{"package.json", "package-lock.json"} {
		data, err := locks.ReadFile(path.Join("locks", agent, name))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(work, name), data, 0o644); err != nil {
			return err
		}
	}
	env := withPath(os.Environ(), in.nodeBin(node))
	args := []string{
		in.npmCLI(node), "ci",
		"--prefix", work,
		"--cache", filepath.Join(staging, "npm-cache"),
		"--global=false",
		// None of these packages needs a script to install.
		"--ignore-scripts",
		"--include=optional",
		"--omit=dev",
		"--no-audit", "--no-fund", "--no-update-notifier",
		"--loglevel=error",
	}
	if out, err := in.run(ctx, work, env, filepath.Join(in.nodeBin(node), in.platform.program(nodeName)), args...); err != nil {
		return fmt.Errorf("npm: %s", said(out, err))
	}

	in.step(agent, StepCheck, -1)
	dirs, err := in.agentDirs(work, r)
	if err != nil {
		return err
	}
	bin := dirs[0]
	if _, err := os.Stat(filepath.Join(bin, in.platform.shim(r.adapter))); err != nil {
		return fmt.Errorf("the package has no %s: %w", r.adapter, err)
	}
	if r.preferred != r.adapter {
		if err := in.alias(bin, r.adapter, r.preferred); err != nil {
			return err
		}
	}
	cli := filepath.Join(dirs[len(dirs)-1], in.platform.program(r.cli))
	if r.cliPackage == "" {
		cli = filepath.Join(bin, in.platform.shim(r.cli))
	}
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	if out, err := in.run(checkCtx, work, env, cli, "--version"); err != nil {
		return fmt.Errorf("%s was installed but does not run: %s", r.cli, said(out, err))
	}
	adapterCtx, cancelAdapter := context.WithTimeout(ctx, checkTimeout)
	defer cancelAdapter()
	if err := in.probe(adapterCtx, work, env, filepath.Join(bin, in.platform.shim(r.preferred))); err != nil {
		return fmt.Errorf("%s was installed but its bot adapter does not work, so it is not used: %w", r.cli, err)
	}
	return nil
}

// ensureNode is the private Node of this version, downloaded when missing.
func (in *Installer) ensureNode(ctx context.Context, agent, staging string) (string, error) {
	archive := "node-" + nodeVersion + "-" + in.platform.archive()
	name := strings.TrimSuffix(strings.TrimSuffix(archive, ".zip"), ".tar.gz")
	if dir := in.current(nodeName); dir != "" && strings.HasPrefix(filepath.Base(dir), name) {
		if _, err := os.Stat(in.npmCLI(dir)); err == nil {
			// It can have broken since: a file removed, or taken by a scanner.
			err := in.probeNode(ctx, dir)
			if err == nil {
				return dir, nil
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			in.log.Printf("the installed Node.js is replaced: %v", err)
		}
	}
	sum := in.sums[in.platform.archive()]
	if sum == "" {
		return "", ErrUnknown
	}
	file := filepath.Join(staging, archive)
	if err := in.download(ctx, agent, StepDownload, in.dist+"/"+nodeVersion+"/"+archive, file, "sha256:"+sum, maxDownload); err != nil {
		return "", err
	}
	work := filepath.Join(staging, nodeName)
	if err := unpack(file, work, false); err != nil {
		return "", fmt.Errorf("unpack: %w", err)
	}
	if _, err := os.Stat(in.npmCLI(work)); err != nil {
		return "", fmt.Errorf("the download has no npm: %w", err)
	}
	// Before it is the one in use: the official builds need glibc, and one
	// that cannot run here would be kept and used again at every retry.
	if err := in.probeNode(ctx, work); err != nil {
		return "", err
	}
	final := filepath.Join(in.root, nodeName, name)
	if _, err := os.Lstat(final); err == nil {
		// Never over one that is there: bots may be running from it.
		name += "-" + strconv.FormatInt(time.Now().UnixNano(), 36)
		final = filepath.Join(in.root, nodeName, name)
	}
	if err := in.publish(nodeName, name, work); err != nil {
		return "", err
	}
	return final, nil
}

func (in *Installer) probeNode(ctx context.Context, dir string) error {
	probeCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	defer cancel()
	program := filepath.Join(in.nodeBin(dir), in.platform.program(nodeName))
	out, err := in.run(probeCtx, dir, os.Environ(), program, "--version")
	if err == nil {
		return nil
	}
	why := said(out, err)
	if in.platform.goos == "linux" {
		// A missing loader is reported as the program itself not being found.
		_, statErr := os.Stat(program)
		noLoader := errors.Is(err, os.ErrNotExist) && statErr == nil
		if noLoader || strings.Contains(why, "GLIBC") || strings.Contains(why, "libatomic") || strings.Contains(why, "libstdc++") {
			why += ". " + linuxNeeds
		}
	}
	return fmt.Errorf("it does not run on this computer: %s", why)
}

// linuxNeeds is what the official Linux builds of Node.js 26 need.
const linuxNeeds = "Node.js needs glibc 2.34 or newer and libatomic; musl systems such as Alpine, and older distributions, are not supported"

func (in *Installer) download(ctx context.Context, agent, step, url, file, digest string, limit int64) error {
	algorithm, sum, _ := strings.Cut(digest, ":")
	var sumOf hash.Hash
	switch algorithm {
	case "sha256":
		sumOf = sha256.New()
	case "sha512":
		sumOf = sha512.New()
	default:
		return fmt.Errorf("no such checksum %q", algorithm)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	response, err := in.client.Do(request)
	if err != nil {
		return fmt.Errorf("download (is this computer online?): %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", url, response.Status)
	}
	out, err := os.Create(file)
	if err != nil {
		return err
	}
	defer out.Close()
	if response.ContentLength > 0 {
		in.step(agent, step, 0)
	} else {
		in.step(agent, step, -1)
	}
	counter := &counted{total: response.ContentLength, tell: func(percent int) { in.step(agent, step, percent) }}
	n, err := io.Copy(io.MultiWriter(out, sumOf, counter), io.LimitReader(response.Body, limit+1))
	if err != nil {
		return fmt.Errorf("download: %w", err)
	}
	if n > limit {
		return errors.New("the download is too large")
	}
	if got := hex.EncodeToString(sumOf.Sum(nil)); got != sum {
		return fmt.Errorf("the download's checksum is %s, not the published %s, so it was not used", got, sum)
	}
	return out.Close()
}

type counted struct {
	done, total int64
	shown       int
	tell        func(int)
}

func (c *counted) Write(p []byte) (int, error) {
	c.done += int64(len(p))
	if c.total > 0 {
		if percent := min(100, int(c.done*100/c.total)); percent != c.shown {
			c.shown = percent
			c.tell(percent)
		}
	}
	return len(p), nil
}

// publish moves work into place and only then names it the current one.
func (in *Installer) publish(what, name, work string) error {
	dir := filepath.Join(in.root, what)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := rename(work, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("put %s in place: %w", what, err)
	}
	next := filepath.Join(dir, currentFile+".new")
	if err := os.WriteFile(next, []byte(name), 0o644); err != nil {
		return err
	}
	return rename(next, filepath.Join(dir, currentFile))
}

// rename tries for a while: on Windows a virus scanner opens what was just
// written.
func rename(from, to string) error {
	var err error
	for try := 0; try < 20; try++ {
		if err = os.Rename(from, to); err == nil || errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(500 * time.Millisecond)
	}
	return err
}

func (in *Installer) current(what string) string {
	data, err := os.ReadFile(filepath.Join(in.root, what, currentFile))
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(string(data))
	if name == "" || name != filepath.Base(name) || !filepath.IsLocal(name) {
		return ""
	}
	dir := filepath.Join(in.root, what, name)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return ""
	}
	return dir
}

func (in *Installer) nodeBin(node string) string {
	if in.platform.goos == "windows" {
		return node
	}
	return filepath.Join(node, "bin")
}

func (in *Installer) npmCLI(node string) string {
	parts := []string{node, "node_modules", "npm", "bin", "npm-cli.js"}
	if in.platform.goos != "windows" {
		parts = slices.Insert(parts, 1, "lib")
	}
	return filepath.Join(parts...)
}

// agentDirs is what goes on PATH for one installed agent: the linked
// programs, and where the CLI itself is when that is not linked.
func (in *Installer) agentDirs(dir string, r recipe) ([]string, error) {
	if r.pkg == "" {
		for agent, spec := range programs {
			if recipes[agent].cli == r.cli {
				return []string{filepath.Join(dir, spec.bin)}, nil
			}
		}
		return nil, ErrUnknown
	}
	modules := filepath.Join(dir, "node_modules")
	dirs := []string{filepath.Join(modules, ".bin")}
	if r.cliPackage == "" {
		return dirs, nil
	}
	base := filepath.Join(modules, filepath.FromSlash(r.cliPackage+in.platform.npm+"-"+in.platform.cpu))
	for _, candidate := range []string{base, base + "-musl"} {
		if info, err := os.Stat(filepath.Join(candidate, in.platform.program(r.cli))); err == nil && info.Mode().IsRegular() {
			return append(dirs, candidate), nil
		}
	}
	return nil, fmt.Errorf("npm installed no %s for %s-%s", r.cli, in.platform.npm, in.platform.cpu)
}

// alias gives the adapter the name paddock looks for.
func (in *Installer) alias(bin, from, to string) error {
	if in.platform.goos != "windows" {
		target, err := os.Readlink(filepath.Join(bin, from))
		if err != nil {
			return err
		}
		return os.Symlink(target, filepath.Join(bin, to))
	}
	// paddock finds the name without an extension and Windows runs the .cmd,
	// so both are needed. Their paths are relative to themselves.
	for _, ext := range []string{"", ".cmd"} {
		data, err := os.ReadFile(filepath.Join(bin, from+ext))
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(bin, to+ext), data, 0o755); err != nil {
			return err
		}
	}
	return nil
}

// Activate puts what is installed on this process's PATH, after what the
// account has, which keeps priority. The private Node goes first only when
// the account's own is missing or too old for the adapters.
func (in *Installer) Activate() {
	if in == nil || !in.ok {
		return
	}
	in.pathMu.Lock()
	defer in.pathMu.Unlock()
	var own []string
	for _, part := range filepath.SplitList(os.Getenv("PATH")) {
		if part != "" && !slices.Contains(in.added, part) {
			own = append(own, part)
		}
	}
	var front, back []string
	for _, agent := range slices.Sorted(maps.Keys(recipes)) {
		if dir := in.current(agent); dir != "" {
			if dirs, err := in.agentDirs(dir, recipes[agent]); err == nil {
				back = append(back, dirs...)
			}
		}
	}
	if node := in.current(nodeName); node != "" {
		if major := in.nodeMajor(own); major < oldestNode {
			front = []string{in.nodeBin(node)}
		} else {
			back = append(back, in.nodeBin(node))
		}
	}
	if len(front)+len(back) == 0 && len(in.added) == 0 {
		return
	}
	in.added = slices.Concat(front, back)
	if err := os.Setenv("PATH", strings.Join(slices.Concat(front, own, back), string(os.PathListSeparator))); err != nil {
		in.log.Printf("agents' PATH: %v", err)
	}
}

// nodeMajor is the version of the first node in dirs, 0 for none.
func (in *Installer) nodeMajor(dirs []string) int {
	for _, dir := range dirs {
		program := filepath.Join(dir, in.platform.program(nodeName))
		info, err := os.Stat(program)
		if err != nil || info.IsDir() || (in.platform.goos != "windows" && info.Mode()&0o111 == 0) {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
		defer cancel()
		out, err := in.run(ctx, dir, os.Environ(), program, "--version")
		if err != nil {
			return 0
		}
		text, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(string(out)), "v"), ".")
		major, err := strconv.Atoi(text)
		if err != nil {
			return 0
		}
		return major
	}
	return 0
}

func withPath(env []string, first string) []string {
	out := slices.Clone(env)
	for i, entry := range out {
		// Windows spells it Path.
		if key, value, found := strings.Cut(entry, "="); found && strings.EqualFold(key, "PATH") {
			out[i] = key + "=" + first + string(os.PathListSeparator) + value
			return out
		}
	}
	return append(out, "PATH="+first)
}

// A proxy or registry address can carry a password, which npm prints.
var urlCredentials = regexp.MustCompile(`://[^/\s]+@`)

func hideCredentials(text string) string {
	return urlCredentials.ReplaceAllString(text, "://***@")
}

// said is the end of what a program printed, for the person who reads why.
func said(out []byte, err error) string {
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(out), "\r", "")), "\n")
	text := strings.TrimSpace(strings.Join(lines[max(0, len(lines)-4):], "\n"))
	text = hideCredentials(text) // before the cut, which could split one
	if len(text) > 600 {
		text = strings.ToValidUTF8(text[len(text)-600:], "")
	}
	if text == "" {
		return err.Error()
	}
	return text
}
