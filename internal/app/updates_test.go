package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

type updateFixture struct{ *mock }

func (u updateFixture) RegisterUpdateRoutes(m *http.ServeMux, quit func()) {
	m.HandleFunc("POST /api/updates/apply", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("{}"))
		quit()
	})
}
func TestUpdateAuthorization(t *testing.T) {
	called := 0
	h := handlerWithQuit("localhost", "key", updateFixture{newMock()}, func() { called++ })
	for _, tc := range []struct {
		token, origin string
		want          int
	}{
		{"", "", 401}, {"key", "https://example.org", 403}, {"key", "http://localhost", 200},
	} {
		r := httptest.NewRequest("POST", "http://localhost/api/updates/apply", nil)
		r.Header.Set("Authorization", "Bearer "+tc.token)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want || (called != 0) != (tc.want == 200) {
			t.Fatalf("status %d quit calls %d", w.Code, called)
		}
	}
}
