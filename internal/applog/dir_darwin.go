package applog

import (
	"os"
	"path/filepath"
)

// Dir is ~/Library/Logs/Libredive, where Console.app looks for app logs.
func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Library", "Logs", "Libredive")
}
