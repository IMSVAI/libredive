//go:build !windows

package desktop

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// uiLanguage maps the preferred language to a Windows LANGID, the form
// wakeLanguage reads: Korean 0x412, otherwise English 0x409. On macOS that
// is the first of AppleLanguages; LANG is the fallback.
func uiLanguage() uintptr {
	lang := os.Getenv("LANG")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "/usr/bin/defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
		for _, line := range strings.Split(string(out), "\n") {
			if v := strings.Trim(strings.TrimSpace(line), `",()`); v != "" {
				lang = v
				break
			}
		}
	}
	if strings.HasPrefix(strings.ToLower(lang), "ko") {
		return 0x412
	}
	return 0x409
}

// hideWindow: nothing to hide outside Windows.
func hideWindow(*exec.Cmd) {}
