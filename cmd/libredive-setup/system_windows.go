//go:build windows

package main

import (
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

type windowsSystem struct{}

func newSystem() system { return windowsSystem{} }

// uninstallKey is libredive's line in Settings > Apps, for this account only.
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\libredive`

const createNoWindow = 0x08000000

func (windowsSystem) check() error {
	info := windows.RtlGetVersion()
	if info.MajorVersion < 10 || (info.MajorVersion == 10 && info.BuildNumber < 17134) {
		return fmt.Errorf("libredive needs Windows 10 version 1803 or later (this is %d.%d build %d)", info.MajorVersion, info.MinorVersion, info.BuildNumber)
	}
	return nil
}

func (windowsSystem) localAppData() string {
	if dir := os.Getenv("LOCALAPPDATA"); dir != "" {
		return dir
	}
	dir, _ := os.UserCacheDir()
	return dir
}

func (windowsSystem) elevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func (windowsSystem) executable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		path = resolved
	}
	return path, nil
}
func (windowsSystem) start(name string, args ...string) error {
	return exec.Command(name, args...).Start()
}

// startAsUser hands path to Explorer, which runs as the signed-in account.
// Quoted always: Explorer splits its command line at commas too.
func (windowsSystem) startAsUser(path string) error {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	explorer := filepath.Join(root, "explorer.exe")
	cmd := exec.Command(explorer)
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `"` + explorer + `" "` + path + `"`}
	return cmd.Start()
}

// settingsKey keeps the language chosen in setup; the app reads it.
const settingsKey = `Software\libredive`

func (windowsSystem) systemLanguages() []string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return languages
}

func (windowsSystem) savedLanguage() string {
	key, err := registry.OpenKey(registry.CURRENT_USER, settingsKey, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	saved, _, err := key.GetStringValue("Language")
	if err != nil {
		return ""
	}
	return saved
}

func (windowsSystem) saveLanguage(tag string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, settingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	if tag == "" {
		if err := key.DeleteValue("Language"); err != nil && err != registry.ErrNotExist {
			return err
		}
		return nil
	}
	return key.SetStringValue("Language", tag)
}

func (windowsSystem) installed() (string, string) {
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return "", ""
	}
	defer key.Close()
	dir, _, _ := key.GetStringValue("InstallLocation")
	version, _, _ := key.GetStringValue("DisplayVersion")
	return dir, version
}
