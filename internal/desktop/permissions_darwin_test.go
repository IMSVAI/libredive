package desktop

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPermissionRoutes(t *testing.T) {
	m := http.NewServeMux()
	registerPlatform(m)
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("GET", "/api/permissions", nil))
	var got map[string]any
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got["platform"] != "darwin" {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, k := range []string{"screenRecording", "accessibility", "inputMonitoring"} {
		if _, ok := got[k].(bool); !ok {
			t.Fatal(k, got)
		}
	}
	w = httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("POST", "/api/permissions/open", strings.NewReader(`{"kind":"camera"}`)))
	if w.Code != 400 {
		t.Fatal("unknown permission accepted", w.Code)
	}
}
