//go:build !darwin

package desktop

import (
	"errors"
	"io"
	"net/http"
)

// registerPlatform: no OS permission routes outside macOS.
func registerPlatform(*http.ServeMux) {}

// PrintPermissions is macOS-only.
func PrintPermissions(io.Writer) error { return errors.New("permissions: macOS only") }
