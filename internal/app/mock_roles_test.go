package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMockRoleOff(t *testing.T) {
	mux := http.NewServeMux()
	registerMockRoles(mux)
	check := func(path, body, mode string, key, options bool) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest(method, "/api/settings/"+path, strings.NewReader(body)))
		var got struct {
			Mode          string
			Configured    bool
			ConfigOptions []option
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Mode != mode || got.Configured != key || (len(got.ConfigOptions) > 0) != options || strings.Contains(w.Body.String(), "synthetic") {
			t.Fatalf("invalid response for %s %s, expected %s", method, path, mode)
		}
	}
	for _, role := range []string{"advisor", "interface"} {
		check(role, "", "off", false, false)
		check(role, `{"mode":"harness","image":"codex"}`, "harness", false, true)
		check(role, `{"mode":"off","image":"codex"}`, "off", false, false)
		check(role, "", "off", false, false)
		check(role+"?image=codex", "", "off", false, true)
	}
	check("interface", `{"mode":"api","baseUrl":"https://example.org","apiKey":"synthetic"}`, "api", true, false)
	check("interface", `{"mode":"off","baseUrl":"https://example.org"}`, "off", true, false)
	check("interface", `{"mode":"off","baseUrl":"https://example.org","clearKey":true}`, "off", false, false)
}
