package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func probe(t *testing.T) (map[string]agentAccountStatus, *http.ServeMux) {
	t.Helper()
	svc := New(t.TempDir())
	t.Cleanup(svc.Close)
	mux := http.NewServeMux()
	svc.Register(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/api/settings/agent-logins", nil))
	var statuses map[string]agentAccountStatus
	if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &statuses) != nil || len(statuses) != 4 {
		t.Fatalf("unexpected status response HTTP %d, %d agents", rec.Code, len(statuses))
	}
	return statuses, mux
}

func TestUnavailable(t *testing.T) {
	for _, key := range []string{"PATH", "USERPROFILE", "LOCALAPPDATA", "GEMINI_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	result, mux := probe(t)
	for name, s := range result {
		if s.Installed || s.CanLogin || s.LoggedIn || s.Version != "" {
			t.Errorf("incorrect status for missing %s", name)
		}
	}
	for _, path := range []string{"agent-logins/opencode", "agent-logins/unknown", "agent-installs/unknown"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("POST", "/api/settings/"+path, nil))
		if rec.Code != 404 {
			t.Errorf("%s: %d", path, rec.Code)
		}
	}
}
func TestLiveAgentStatus(t *testing.T) {
	if os.Getenv("LIBREDIVE_PROBE_LIVE") != "1" {
		t.Skip("opt in to read-only CLI probes")
	}
	var dirs []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !strings.Contains(strings.ToLower(dir), `\imrs\agents\`) {
			dirs = append(dirs, dir)
		}
	}
	t.Setenv("PATH", strings.Join(dirs, string(os.PathListSeparator)))
	result, _ := probe(t)
	for name, s := range result {
		t.Logf("%s installed=%t version=%s signedIn=%t noSignIn=%t canLogin=%t needsRuntime=%t canInstall=%t", name, s.Installed, s.Version, s.LoggedIn, s.NoSignIn, s.CanLogin, s.NeedsRuntime, s.CanInstall)
		if s.CanLogin != (s.Installed && !s.NoSignIn) {
			t.Errorf("incorrect action for %s", name)
		}
	}
}
