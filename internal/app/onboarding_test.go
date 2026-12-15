package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type setupFixture struct {
	dir   string
	ready []string
}

func (s *setupFixture) StateDir() string      { return s.dir }
func (s *setupFixture) ReadyAgents() []string { return s.ready }

func TestOnboarding(t *testing.T) {
	s := &setupFixture{dir: t.TempDir()}
	check := func(method, path string, want int, complete bool) {
		t.Helper()
		mux := http.NewServeMux()
		registerOnboarding(mux, s)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, "/api/onboarding"+path, nil))
		if rec.Code != want {
			t.Fatalf("%s %d: %s", method, rec.Code, rec.Body)
		}
		if want == 200 {
			var status setupStatus
			if json.Unmarshal(rec.Body.Bytes(), &status) != nil || status.Completed != complete {
				t.Fatalf("unexpected status %s", rec.Body)
			}
		}
	}
	check("GET", "", 200, false)
	check("POST", "/finish", 409, false)
	s.ready = []string{"opencode"}
	check("GET", "", 200, false)
	check("POST", "/finish", 200, true)
	check("GET", "", 200, true)
	s.ready = nil
	check("GET", "", 200, false)
	check("POST", "/finish", 409, false)
	s.ready = []string{"codex"}
	check("GET", "", 200, true)
}
