package main

import (
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/IMSVAI/libredive/cmd/libredive-setup/internal/bundle"
)

//go:embed payload.* shell.ps1 icon.png
var assets embed.FS

func shell(dir, action string, opts options) error {
	name := "shell.ps1"
	script, err := assets.ReadFile(name)
	if err != nil {
		return err
	}
	ps := filepath.Join(os.Getenv("SystemRoot"), `System32\WindowsPowerShell\v1.0\powershell.exe`)
	c := exec.Command(ps, "-STA", "-NoProfile", "-NonInteractive", "-Command", string(script))
	c.Env = append(os.Environ(), "LIBREDIVE_DIR="+dir, "LD_VERSION="+version, "LIBREDIVE_ACTION="+action, "LD_PID="+strconv.Itoa(os.Getpid()), "LD_NO_START="+strconv.FormatBool(opts.noShortcut), "LD_NO_DESKTOP="+strconv.FormatBool(opts.noDesktop))
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if b, e := c.CombinedOutput(); e != nil {
		return fmt.Errorf("Windows integration: %w\n%s", e, b)
	}
	return nil
}

type options struct {
	native, quiet, noOpen, noShortcut, noDesktop, uninstall bool
	dir, language                                           string
}
type system interface {
	localAppData() string
	systemLanguages() []string
	savedLanguage() string
	saveLanguage(string) error
	installed() (string, string)
	check() error
	executable() (string, error)
	start(string, ...string) error
	startAsUser(string) error
	elevated() bool
}

const appName = "libredive.exe"

type installer struct {
	sys     system
	version string
	// step reports progress to the wizard: percent done and what is
	// happening. nil in the console.
	step func(percent int, text string)
	// result is what the last install found, for the wizard's last page.
	result installResult
	probe  func() func()
	stop   func()
}

type installResult struct{ Dir string }

func (in *installer) progress(percent int, text string) {
	if in.step != nil {
		in.step(percent, text)
	}
}

// defaultDir is where libredive goes unless told otherwise.
func (in *installer) defaultDir() string {
	return filepath.Join(in.sys.localAppData(), "Programs", "libredive")
}

func (in *installer) file(name string) ([]byte, error) { return assets.ReadFile(name) }
func (in *installer) isRemover() bool {
	self, _ := in.sys.executable()
	return strings.EqualFold(self, filepath.Join(in.defaultDir(), remover))
}
func (in *installer) logDir() string { return in.defaultDir() }
func (in *installer) openPage() error {
	path := filepath.Join(in.defaultDir(), appName)
	if in.sys.elevated() {
		return in.sys.startAsUser(path)
	}
	return in.sys.start(path)
}
func (in *installer) install(opts options, _ []string) error {
	dir := in.defaultDir()
	if !filepath.IsAbs(dir) {
		return errors.New("invalid LOCALAPPDATA")
	}
	in.progress(10, "Checking installation files")
	self, err := in.sys.executable()
	if err != nil {
		return err
	}
	exe, err := os.ReadFile(self)
	if err != nil {
		return err
	}
	raw, err := assets.ReadFile("payload.zip")
	if err != nil {
		return errors.New("missing installation payload. Build with build.ps1")
	}
	files, err := bundle.Decode(raw)
	if err != nil {
		return err
	}
	files[remover] = exe
	in.progress(45, "Copying files")
	if err = os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err = place(root, files, func() error { in.progress(85, "Creating shortcuts"); return shell(dir, "install", opts) }); err != nil {
		return err
	}
	in.result.Dir = dir
	in.progress(100, "Installed")
	return nil
}
func (in *installer) uninstall(opts options, _ []string) error {
	if !in.isRemover() {
		return errors.New("use Settings > Apps to remove libredive")
	}
	dir := in.defaultDir()
	exe, err := os.ReadFile(filepath.Join(dir, remover))
	if err != nil {
		return err
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		return e
	}
	defer root.Close()
	h, e := inspect(root)
	if e != nil {
		return e
	}
	if h[remover] != sha256.Sum256(exe) {
		return errors.New("unrecognized uninstaller")
	}
	if e = removePayload(root); e != nil {
		return e
	}
	if e = shell(dir, "remove", opts); e != nil {
		return e
	}
	return nil
}
