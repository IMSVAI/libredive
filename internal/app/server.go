package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"github.com/IMSVAI/libredive/web"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func Run(args []string) error { return RunWithBackend(args, newMock()) }
func RunWithBackend(args []string, b Backend) error {
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	host := l.Addr().String()
	key := make([]byte, 32)
	rand.Read(key)
	token := hex.EncodeToString(key)
	s := http.Server{Handler: handler(host, token, b), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second}
	defer s.Close()
	go s.Serve(l)
	return window("http://" + host + "/#" + token)
}

type DesktopSettings interface {
	Health(context.Context) (any, error)
	Usage(context.Context, bool) (any, error)
}

func handler(host, token string, b Backend) http.Handler {
	mux := http.NewServeMux()
	path := ""
	if dir, err := os.UserCacheDir(); err == nil {
		path = filepath.Join(dir, "libredive", "appearance.theme")
	}
	appearance := loadAppearance(path)
	mux.HandleFunc("GET /api/settings/appearance", appearance.getAppearance)
	mux.HandleFunc("PUT /api/settings/appearance", appearance.putAppearance)
	mux.Handle("GET /", http.FileServerFS(web.Files))
	for _, route := range []string{"health", "usage"} {
		mux.HandleFunc("GET /api/"+route, func(w http.ResponseWriter, r *http.Request) {
			svc, ok := b.(DesktopSettings)
			if !ok {
				http.Error(w, "Unavailable in the demo", http.StatusNotImplemented)
				return
			}
			var result any
			var err error
			if route == "health" {
				result, err = svc.Health(r.Context())
			} else {
				result, err = svc.Usage(r.Context(), r.URL.Query().Get("refresh") == "1")
			}
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			json.NewEncoder(w).Encode(result)
		})
	}
	mux.HandleFunc("GET /api/sessions", func(w http.ResponseWriter, r *http.Request) {
		c, e := b.List(r.Context(), r.URL.Query().Get("cursor"), 20)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		json.NewEncoder(w).Encode(c)
	})
	mux.HandleFunc("GET /api/instances/{name}/events", func(w http.ResponseWriter, r *http.Request) {
		since, e := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
		if e != nil || since < 0 {
			http.Error(w, "invalid sequence", 400)
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		emit := func(ev Event) error {
			if err := enc.Encode(ev); err != nil {
				return err
			}
			return http.NewResponseController(w).Flush()
		}
		if err := b.Events(r.Context(), r.PathValue("name"), since, emit); err != nil && r.Context().Err() == nil {
			emit(Event{Type: "error", Text: err.Error()})
		}
	})
	post := func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		switch r.URL.Path {
		case "/api/instances":
			action = "create"
		case "/api/instances/load":
			action = "load"
		default:
			switch action {
			case "turns", "turns/cancel", "config", "auto-approve", "permission", "reset", "switch", "start", "stop":
			default:
				http.NotFound(w, r)
				return
			}
		}
		var req Request
		if e := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<20)).Decode(&req); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		i, e := b.Do(r.Context(), r.PathValue("name"), action, req)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		json.NewEncoder(w).Encode(i)
	}
	mux.HandleFunc("POST /api/instances", post)
	mux.HandleFunc("POST /api/instances/load", post)
	mux.HandleFunc("POST /api/instances/{name}/{action...}", post)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src data: blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'none'")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		origin := r.Header.Get("Origin")
		if r.Host != host || origin != "" && origin != "http://"+host {
			http.Error(w, "forbidden", 403)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			if r.Header.Get("Authorization") != "Bearer "+token {
				http.Error(w, "unauthorized", 401)
				return
			}
			w.Header().Set("Content-Type", "application/json")
		}
		mux.ServeHTTP(w, r)
	})
}
