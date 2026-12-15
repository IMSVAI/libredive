// Package updater is ported from imrs/apps/imrs-base/internal/updater
// at 1bc823e61074af910f49cd1ed2e6e3d0b0c369fa. The GitHub release
// replaces the hub manifest. Windows setup owns the complete transaction.
package updater

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const Every = 6 * time.Hour

const (
	ChannelStable    = "stable"
	ChannelNightly   = "nightly"
	WindowsInstaller = "libredive-setup-x64.exe"
	WindowsApp       = "libredive.exe"
	api              = "https://api.github.com/repos/IMSVAI/libredive/releases"
	assets           = "https://github.com/IMSVAI/libredive/releases/download/"
)

var Version = "dev"
var BuiltAt = "0"
var tagPattern = regexp.MustCompile("^(stable|nightly)-([0-9]{6}-[a-f0-9]{7,40})$")
var shaPattern = regexp.MustCompile("^sha256:[a-f0-9]{64}$")

type Status struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Channel   string `json:"updateChannel"`
	Available bool   `json:"available"`
	Busy      bool   `json:"busy"`
	Error     string `json:"error"`
	CheckedAt string `json:"checkedAt"`
}
type Program struct {
	Path, url, want string
	size            int64
}
type Updater struct {
	mu     sync.Mutex
	status Status
	item   Program
	http   *http.Client
	dir    string
	quit   func()
	launch func(string) error
}

func New(stateDir string, quit func()) *Updater {
	u := &Updater{dir: filepath.Join(stateDir, "updates"), quit: quit, http: &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || (r.URL.Host != "github.com" && r.URL.Host != "release-assets.githubusercontent.com" && r.URL.Host != "objects.githubusercontent.com") {
			return errors.New("unexpected release redirect")
		}
		return nil
	}}, status: Status{Current: Version, Channel: ChannelStable}}
	var cfg struct {
		Channel string `json:"updateChannel"`
	}
	if data, err := os.ReadFile(filepath.Join(u.dir, "channel.json")); err == nil && json.Unmarshal(data, &cfg) == nil && cfg.Channel == ChannelNightly {
		u.status.Channel = cfg.Channel
	}
	u.launch = func(path string) error {
		self, err := os.Executable()
		if err != nil {
			return err
		}
		local := os.Getenv("LOCALAPPDATA")
		if !filepath.IsAbs(local) || !strings.EqualFold(self, filepath.Join(local, "Programs", "libredive", WindowsApp)) {
			return errors.New("updates require the installed Windows app")
		}
		if _, err = os.Stat(filepath.Join(filepath.Dir(self), ".libredive-files.json")); err != nil {
			return err
		}
		return startSetup(exec.Command(path, "--update-ready", strconv.Itoa(os.Getpid())))
	}
	return u
}
func (u *Updater) SetChannel(channel string) error {
	if channel != ChannelStable && channel != ChannelNightly {
		return fmt.Errorf("channel %q is not stable or nightly", channel)
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.status.Busy {
		return errors.New("update in progress")
	}
	if err := os.MkdirAll(u.dir, 0700); err != nil {
		return err
	}
	data, _ := json.Marshal(map[string]string{"updateChannel": channel})
	f, err := os.CreateTemp(u.dir, "channel-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), filepath.Join(u.dir, "channel.json")); err != nil {
		return err
	}
	u.item = Program{}
	u.status = Status{Current: Version, Channel: channel}
	return nil
}
func (u *Updater) Run(ctx context.Context) {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return
	}
	// The setup process may still be exiting when it restarts the app.
	deferCleanup := func() {
		entries, _ := os.ReadDir(u.dir)
		for _, e := range entries {
			if e.Type().IsRegular() && strings.HasPrefix(e.Name(), ".libredive-update-") && strings.HasSuffix(e.Name(), ".exe") {
				if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
					_ = os.Remove(filepath.Join(u.dir, e.Name()))
				}
			}
		}
	}
	for {
		deferCleanup()
		checkCtx, cancel := context.WithTimeout(ctx, time.Minute)
		u.Check(checkCtx)
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-time.After(Every):
		}
	}
}

func (u *Updater) Status() Status {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.status
}

type asset struct {
	Name, Digest string
	Size         int64
	URL          string `json:"browser_download_url"`
}
type release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Published         time.Time `json:"published_at"`
	Assets            []asset
	Body              string
}

func (u *Updater) latest(ctx context.Context, channel string) (release, error) {
	url := api + "/latest"
	if channel == ChannelNightly {
		url = api + "?per_page=100"
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return release{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := u.http.Do(request)
	if err != nil {
		return release{}, err
	}
	defer response.Body.Close()
	if response.StatusCode == 404 && channel == ChannelStable {
		return release{}, nil
	}
	if response.StatusCode != http.StatusOK {
		return release{}, fmt.Errorf("GitHub Releases HTTP %d", response.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 8<<20))
	var latest release
	if channel == ChannelStable {
		err = decoder.Decode(&latest)
		return latest, err
	}
	var list []release
	if err = decoder.Decode(&list); err != nil {
		return release{}, err
	}
	for _, r := range list {
		if !r.Draft && r.Prerelease && strings.HasPrefix(r.Tag, "nightly-") && tagPattern.MatchString(r.Tag) && (latest.Tag == "" || r.Published.After(latest.Published)) {
			latest = r
		}
	}
	return latest, nil
}
func (u *Updater) Check(ctx context.Context) (Status, error) {
	u.mu.Lock()
	status := u.status
	if status.Busy {
		u.mu.Unlock()
		return status, errors.New("update in progress")
	}
	u.status.Busy = true
	u.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	r, err := u.latest(ctx, status.Channel)
	status = Status{Current: Version, Channel: status.Channel, CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	var item Program
	if err == nil && r.Tag != "" {
		item, err = u.check(r, &status)
	}
	if err != nil {
		status.Error = err.Error()
	}
	u.mu.Lock()
	u.status = status
	u.item = item
	u.mu.Unlock()
	return status, err
}
func (u *Updater) check(r release, s *Status) (Program, error) {
	parts := tagPattern.FindStringSubmatch(r.Tag)
	if r.Draft || parts == nil || parts[1] != s.Channel || r.Prerelease != (s.Channel == ChannelNightly) {
		return Program{}, errors.New("invalid release channel or tag")
	}
	var item Program
	for _, a := range r.Assets {
		if a.Name != WindowsInstaller {
			continue
		}
		if item.url != "" || a.URL != assets+r.Tag+"/"+WindowsInstaller || !shaPattern.MatchString(a.Digest) || a.Size <= 0 || a.Size > 512<<20 {
			return Program{}, errors.New("invalid installer metadata")
		}
		item = Program{filepath.Join(u.dir, WindowsInstaller), a.URL, strings.TrimPrefix(a.Digest, "sha256:"), a.Size}
	}
	if item.url == "" {
		return Program{}, errors.New("release has no Windows installer")
	}
	s.Latest = parts[2]
	built, _ := strconv.ParseInt(BuiltAt, 10, 64)
	stamp, err := strconv.ParseInt(strings.TrimSpace(strings.TrimPrefix(r.Body, "libredive-build: ")), 10, 64)
	if err != nil || stamp <= 0 {
		return Program{}, errors.New("invalid release build time")
	}
	s.Available = s.Latest != Version && stamp > built
	return item, nil
}
func (u *Updater) Apply(ctx context.Context) (restart func(), err error) {
	u.mu.Lock()
	if u.status.Busy || !u.status.Available || u.quit == nil {
		u.mu.Unlock()
		return nil, errors.New("no applicable update")
	}
	u.status.Busy = true
	u.status.Error = ""
	item := u.item
	u.mu.Unlock()
	defer func() {
		if err != nil {
			u.mu.Lock()
			u.status.Busy = false
			u.status.Error = err.Error()
			u.mu.Unlock()
		}
	}()
	if err = os.MkdirAll(u.dir, 0700); err != nil {
		return nil, err
	}
	path, err := u.fetch(ctx, "libredive", item)
	if err != nil {
		return nil, err
	}
	if err = u.launch(path); err != nil {
		os.Remove(path)
		return nil, err
	}
	return u.quit, nil
}
func (u *Updater) fetch(ctx context.Context, name string, item Program) (string, error) {
	dir := filepath.Dir(item.Path)
	file, err := os.CreateTemp(dir, "."+name+"-update-*.exe")
	if err != nil {
		return "", fmt.Errorf("cannot write next to %s (installed by hand? run the install command again): %w", item.Path, err)
	}
	cleanup := true
	defer func() {
		file.Close()
		if cleanup {
			_ = os.Remove(file.Name())
		}
	}()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, item.url, nil)
	if err != nil {
		return "", err
	}
	response, err := u.http.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download: HTTP %d", response.StatusCode)
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(response.Body, item.size+1))
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); n != item.size || got != item.want {
		return "", errors.New("checksum mismatch; the download was discarded")
	}
	if err := file.Chmod(0o755); err != nil {
		return "", err
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	cleanup = false
	return file.Name(), nil
}

// Mounted behind the desktop server's authenticated same-origin API.
func (u *Updater) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var err error
	var quit func()
	switch r.Method + " " + r.URL.Path {
	case "GET /api/updates":
	case "POST /api/updates/check":
		_, err = u.Check(r.Context())
	case "POST /api/updates/channel":
		var cfg struct {
			Channel string `json:"updateChannel"`
		}
		if err = json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&cfg); err == nil {
			err = u.SetChannel(cfg.Channel)
		}
		if err == nil {
			_, err = u.Check(r.Context())
		}
	case "POST /api/updates/apply":
		quit, err = u.Apply(r.Context())
	default:
		http.NotFound(w, r)
		return
	}
	s := u.Status()
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		s.Error = err.Error()
		w.WriteHeader(http.StatusBadRequest)
	}
	_ = json.NewEncoder(w).Encode(s)
	if quit != nil {
		_ = http.NewResponseController(w).Flush()
		go quit()
	}
}

// The setup must accept the request before the desktop exits. A closed pipe,
// malformed greeting or timeout leaves the running app intact.
func startSetup(cmd *exec.Cmd) error {
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	cmd.Stdout = writer
	err = cmd.Start()
	writer.Close()
	if err != nil {
		return err
	}
	ready := make(chan error, 1)
	go func() {
		var b [6]byte
		_, err := io.ReadFull(reader, b[:])
		if err == nil && string(b[:]) != "READY\n" {
			err = errors.New("invalid installer response")
		}
		ready <- err
	}()
	select {
	case err = <-ready:
	case <-time.After(30 * time.Second):
		err = errors.New("installer did not respond")
	}
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return fmt.Errorf("installer preflight failed, check the installation and Windows privileges: %w", err)
	}
	return cmd.Process.Release()
}
