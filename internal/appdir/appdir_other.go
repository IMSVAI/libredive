//go:build !windows

package appdir

import "os"

// base is os.UserConfigDir: ~/Library/Application Support on macOS,
// $XDG_CONFIG_HOME or ~/.config elsewhere.
func base() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "."
	}
	return dir
}
