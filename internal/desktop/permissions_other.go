//go:build !darwin

package desktop

import "net/http"

// registerPlatform: no OS permission routes outside macOS.
func registerPlatform(*http.ServeMux) {}
