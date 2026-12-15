package app

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAppearanceAcrossLaunches(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	check := func(port, key, method, body string, want int, theme string) {
		t.Helper()
		host := "127.0.0.1:" + port
		h := handler(host, "secret", newMock())
		req := httptest.NewRequest(method, "http://"+host+"/api/settings/appearance", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+key)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want || want == 200 && strings.TrimSpace(rec.Body.String()) != `{"theme":"`+theme+`"}` {
			t.Fatalf("%s got %d %s", method, rec.Code, rec.Body.String())
		}
	}
	check("1234", "secret", "PUT", `{"theme":"dracula"}`, 200, "dracula")
	check("2345", "secret", "GET", "", 200, "dracula")
	check("2345", "secret", "PUT", `{"theme":"nord","ifUnset":true}`, 200, "dracula")
	check("2345", "bad", "PUT", `{"theme":"nord"}`, 401, "")
	check("2345", "secret", "PUT", `{"theme":"invalid"}`, 400, "")
	check("3456", "secret", "GET", "", 200, "dracula")
	check("3456", "secret", "PUT", `{"theme":"nord"}`, 200, "nord")
	check("4567", "secret", "GET", "", 200, "nord")
}
