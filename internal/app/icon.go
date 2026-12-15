package app

import (
	"bytes"
	_ "embed"
	"errors"
	"os"
	"path/filepath"
)

//go:embed icon.ico
var shortcutIcon []byte

// refreshIcon also migrates installations updated through Settings > Updates,
// which replaces Libredive.exe without re-running the installer.
func refreshIcon(path string) error {
	current, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if bytes.Equal(current, shortcutIcon) {
		return nil
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".immerse-icon-*.ico")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(shortcutIcon)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), path)
}
