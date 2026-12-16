package desktop

import (
	"encoding/json"
	"net/http"

	"github.com/IMSVAI/libredive/internal/macdesk"
)

// registerPlatform adds the macOS privacy permissions the desktop tools
// need (TCC: Screen Recording, Accessibility, Input Monitoring):
//
//	GET  /api/permissions         {"platform":"darwin","screenRecording":bool,"accessibility":bool,"inputMonitoring":bool}
//	POST /api/permissions/request  shows macOS's prompts for those still off; same reply
//	POST /api/permissions/open     {"kind":"screen-recording"|"accessibility"|"input-monitoring"} opens System Settings there
//
// The grants belong to Libredive.app (it starts paddock and `libredive mcp`
// itself). Input Monitoring and Screen Recording take effect after a relaunch.
func registerPlatform(m *http.ServeMux) {
	reply := func(w http.ResponseWriter, s macdesk.Status, err error) {
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"platform": "darwin", "screenRecording": s.ScreenRecording, "accessibility": s.Accessibility, "inputMonitoring": s.InputMonitoring})
	}
	m.HandleFunc("GET /api/permissions", func(w http.ResponseWriter, r *http.Request) {
		s, err := macdesk.Permissions()
		reply(w, s, err)
	})
	m.HandleFunc("POST /api/permissions/request", func(w http.ResponseWriter, r *http.Request) {
		s, err := macdesk.RequestPermissions()
		reply(w, s, err)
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
