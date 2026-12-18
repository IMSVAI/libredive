package desktop

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/macdesk"
)

// registerPlatform adds the macOS privacy permissions the desktop tools
// need (TCC: Screen Recording, Accessibility, Input Monitoring):
//
//	GET  /api/permissions          status, see permissionReply
//	POST /api/permissions/request  shows macOS's prompts for those still off; same reply
//	POST /api/permissions/open     {"kind":"screen-recording"|"accessibility"|"input-monitoring"} opens System Settings there
//
// The grants belong to Libredive.app: paddock and `libredive mcp` are its
// descendants. A process keeps the answer it started with, so a permission
// turned on while Libredive runs shows as granted (a fresh process sees it)
// but pending (this one does not) until Libredive is reopened.
func registerPlatform(m *http.ServeMux) {
	m.HandleFunc("GET /api/permissions", func(w http.ResponseWriter, r *http.Request) {
		active, err := macdesk.Permissions()
		reply(w, active, err)
	})
	m.HandleFunc("POST /api/permissions/request", func(w http.ResponseWriter, r *http.Request) {
		active, err := macdesk.RequestPermissions()
		reply(w, active, err)
	})
	m.HandleFunc("POST /api/permissions/open", func(w http.ResponseWriter, r *http.Request) {
		var in struct{ Kind string }
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		switch p := macdesk.Permission(in.Kind); p {
		case macdesk.ScreenRecording, macdesk.Accessibility, macdesk.InputMonitoring:
			if err := macdesk.OpenSettings(p); err != nil {
				http.Error(w, err.Error(), 500)
				return
			}
			w.Write([]byte("{}"))
		default:
			http.Error(w, "unknown permission", 400)
		}
	})
}

// permissionReply: screenRecording etc. are what a new process gets now;
// pending lists those granted but not yet in effect in this process (reopen
// Libredive). bundle is the app to drag into System Settings' list, empty
// when this binary is not inside an .app; adHoc means each build has a new
// code identity, so macOS forgets earlier grants.
type permissionReply struct {
	Platform        string   `json:"platform"`
	ScreenRecording bool     `json:"screenRecording"`
	Accessibility   bool     `json:"accessibility"`
	InputMonitoring bool     `json:"inputMonitoring"`
	Pending         []string `json:"pending"`
	Bundle          string   `json:"bundle"`
	AdHoc           bool     `json:"adHoc"`
}

func reply(w http.ResponseWriter, active macdesk.Status, err error) {
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	granted := freshPermissions(active)
	out := permissionReply{Platform: "darwin", ScreenRecording: granted.ScreenRecording, Accessibility: granted.Accessibility, InputMonitoring: granted.InputMonitoring, Pending: []string{}}
	for _, p := range []struct {
		kind            macdesk.Permission
		granted, active bool
	}{
		{macdesk.ScreenRecording, granted.ScreenRecording, active.ScreenRecording},
		{macdesk.Accessibility, granted.Accessibility, active.Accessibility},
		{macdesk.InputMonitoring, granted.InputMonitoring, active.InputMonitoring},
	} {
		if p.granted && !p.active {
			out.Pending = append(out.Pending, string(p.kind))
		}
	}
	out.Bundle, out.AdHoc = bundleInfo()
	json.NewEncoder(w).Encode(out)
}

// freshPermissions asks a new child process (`libredive permissions`), which
// macOS answers from the current settings, unlike this process. It falls
// back to this process's answer.
func freshPermissions(active macdesk.Status) macdesk.Status {
	exe, err := os.Executable()
	if err != nil || filepath.Base(exe) != "libredive" { // not a test binary
		return active
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, exe, "permissions").Output()
	if err != nil {
		return active
	}
	var s macdesk.Status
	if json.Unmarshal(out, &s) != nil {
		return active
	}
	s.ScreenRecording = s.ScreenRecording || active.ScreenRecording
	s.Accessibility = s.Accessibility || active.Accessibility
	s.InputMonitoring = s.InputMonitoring || active.InputMonitoring
	return s
}

// PrintPermissions is `libredive permissions`: this process's view of the
// three permissions as JSON, for freshPermissions.
func PrintPermissions(w io.Writer) error {
	s, err := macdesk.Permissions()
	if err != nil {
		return err
	}
	return json.NewEncoder(w).Encode(s)
}

// bundleInfo is the .app holding this binary, and whether it is signed ad hoc.
func bundleInfo() (string, bool) {
	exe, err := os.Executable()
	if err != nil {
		return "", false
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", false
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" || filepath.Base(filepath.Dir(exe)) != "MacOS" {
		return "", false
	}
	out, _ := exec.Command("/usr/bin/codesign", "-dv", app).CombinedOutput()
	return app, strings.Contains(string(out), "Signature=adhoc")
}
