// Package agents exposes local harness settings through the authenticated app mux.
package agents

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"

	"path/filepath"
	"regexp"
	"strings"

	"github.com/IMSVAI/libredive/internal/agentinstall"
)

type Server struct {
	agentInstaller *agentinstall.Installer
	agentLogins    *agentLogins
	log            *log.Logger
}

func New(state string) *Server {
	in := agentinstall.New(filepath.Join(state, "agents"), nil)
	logins := newAgentLogins(defaultAgentLoginSpecs)
	logins.installer = in
	return &Server{in, logins, log.Default()}
}

func (s *Server) Installer() *agentinstall.Installer { return s.agentInstaller }

func (s *Server) Close() {
	for image := range s.agentLogins.specs {
		s.agentLogins.cancel(image)
	}
	s.agentInstaller.Close()
}

func (s *Server) Register(m *http.ServeMux) {
	for pattern, h := range map[string]http.HandlerFunc{
		"GET /api/settings/agent-logins":               s.getAgentLogins,
		"POST /api/settings/agent-logins/{image}":      s.startAgentLogin,
		"DELETE /api/settings/agent-logins/{image}":    s.cancelAgentLogin,
		"POST /api/settings/agent-logins/{image}/code": s.pasteAgentLoginCode,
		"GET /api/settings/agent-installs":             s.getAgentInstalls,
		"POST /api/settings/agent-installs/{image}":    s.startAgentInstall,
	} {
		m.Handle(pattern, markWeb(h))
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192))
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		writeJSON(w, 400, map[string]string{"message": "invalid request"})
		return false
	}
	return true
}
func loopbackHost(host string) bool {
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

var versionPattern = regexp.MustCompile(`\b[0-9]+\.[0-9]+\.[0-9]+\b`)

func cliVersion(parent context.Context, spec agentLoginSpec) string {
	name := spec.program
	if name == "" {
		name = spec.login[0]
	}
	ctx, cancel := context.WithTimeout(parent, agentStatusTimeout)
	defer cancel()
	cmd, err := agentCommand(ctx, []string{name, "--version"})
	if err != nil {
		return ""
	}
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return string(versionPattern.Find(out))
}
