// Package appdir is where Libredive keeps its private state by default:
// %LOCALAPPDATA%\libredive on Windows, ~/Library/Application Support/libredive
// on macOS. It does not read LIBREDIVE_STATE; callers that honor the override
// check it first.
package appdir

import "path/filepath"

func Default() string { return filepath.Join(base(), "libredive") }
