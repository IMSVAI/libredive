package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type setupWithChannels struct {
	setupFixture
	called bool
}

func (s *setupWithChannels) EnsureGeneral(_ context.Context, preferred string) (Instance, error) {
	s.called = true
	return Instance{Name: "general", Image: preferred, Channel: true}, nil
}

func TestOnboardingOptionalGeneral(t *testing.T) {
	for _, skip := range []bool{true, false} {
		s := &setupWithChannels{setupFixture: setupFixture{dir: t.TempDir(), ready: []string{"codex"}}}
		mux := http.NewServeMux()
		registerOnboarding(mux, s)
		body := `{"preferred":"codex"}`
		if skip {
			body = `{"preferred":"codex","skipGeneral":true}`
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/onboarding/finish", strings.NewReader(body)))
		var status setupStatus
		if json.Unmarshal(rec.Body.Bytes(), &status) != nil || !status.Completed || s.called == skip || (status.General == nil) != skip {
			t.Fatalf("skipGeneral=%v called=%v response=%s", skip, s.called, rec.Body)
		}
	}
}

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
	check("GET", "", 200, true)
	check("POST", "/finish", 409, false)
	s.ready = []string{"codex"}
	check("GET", "", 200, true)
}
