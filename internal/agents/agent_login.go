// Adapted from imrs-base/internal/server for the authenticated desktop API.
package agents

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/IMSVAI/libredive/internal/agentinstall"
)

// Settings signs this account's Codex and Claude Code in again when their
// login has lapsed, without a terminal. Each agent's own CLI does the work,
// run as the daemon's account, so the credentials land where they always do
// (~/.codex, ~/.claude) and imrs-base never holds them. Nothing the CLI prints
// goes to the daemon's log.
//
// Codex shows a device code to enter at OpenAI's page. Claude Code has none:
// it prints an authorisation link and waits on stdin for the code
// Anthropic's page shows after sign-in, so that code is pasted back here and
// written to the login's stdin. The PKCE verifier lives only inside that
// process, so the link is useless once it exits.
//
// Only the page may start one, never the Unix socket: bots and the CLI talk
// over the socket, and signing the account's agents in is the person's call.
const (
	agentLoginLifetime = 15 * time.Minute
	agentLoginPrinted  = 20 * time.Second
	agentStatusTimeout = 10 * time.Second
	agentLoginOutput   = 64 << 10
)

type agentLoginSpec struct {
	login  []string
	status []string
	// pastes: the person brings a code back from the provider's page.
	// Otherwise the CLI prints a device code for the person to enter there.
	pastes bool
	// signedIn, for an agent with no status command, is the file its
	// sign-in leaves; it is only checked for, never read.
	signedIn func() string
	// program is an agent that has no sign-in of its own here, only this
	// program to have installed.
	program string
	// acp: the login is the agent's ACP server's authenticate, and what
	// the person brings back is the address Google's redirect ended on.
	acp bool
}

var defaultAgentLoginSpecs = map[string]agentLoginSpec{
	"codex":  {login: []string{"codex", "login", "--device-auth"}, status: []string{"codex", "login", "status"}},
	"claude": {login: []string{"claude", "auth", "login"}, status: []string{"claude", "auth", "status"}, pastes: true},
	// Antigravity's ACP server has no login command; its authenticate
	// prints a Google link and waits for the redirect on 127.0.0.1.
	"antigravity": {login: append([]string{"agy_acp_server"}, agentinstall.AntigravityArgs(runtime.GOOS)...), signedIn: antigravityToken, acp: true, pastes: true},
	"opencode":    {program: "opencode"},
}

var (
	ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	loginURL   = regexp.MustCompile(`https://[^\s\x1b]+`)
	deviceCode = regexp.MustCompile(`\b[A-Z0-9]{4,}-[A-Z0-9]{4,}\b`)
	// The code is written to the login's stdin as one line, so nothing that
	// could end or extend that line gets through.
	pastedCode = regexp.MustCompile(`^[A-Za-z0-9._~#-]+$`)
)

type agentLogin struct {
	pastes bool
	// redirect: what is pasted is the address Google's redirect ended on,
	// on the port in redirectPort, which the daemon then opens itself.
	redirect     bool
	redirectPort string
	cancel       context.CancelFunc
	printed      chan struct{}
	finished     chan struct{}

	mu         sync.Mutex
	state      string // pending, done, failed
	url        string
	code       string
	output     []byte
	stdin      io.WriteCloser
	once       sync.Once
	finishOnce sync.Once
}

type agentLoginView struct {
	State  string `json:"state"`
	URL    string `json:"url,omitempty"`
	Code   string `json:"code,omitempty"`
	Pastes bool   `json:"pastes"`
	// PasteAddress: the person pastes the address the browser ended on
	// rather than a code the page showed.
	PasteAddress bool   `json:"pasteAddress,omitempty"`
	Error        string `json:"error,omitempty"`
}

type agentLogins struct {
	installer *agentinstall.Installer
	specs     map[string]agentLoginSpec
	// signedIn hears of each sign-in that went through (harness_signin.go).
	signedIn func(image string)

	mu     sync.Mutex
	logins map[string]*agentLogin
}

func newAgentLogins(specs map[string]agentLoginSpec) *agentLogins {
	return &agentLogins{specs: specs, logins: map[string]*agentLogin{}}
}

// agentCommand runs one of the agents' CLIs as this account. It gets its own
// process group so cancelling takes any helper it started with it, and no
// terminal: both CLIs then print their links instead of drawing a screen.
func agentCommand(ctx context.Context, args []string) (*exec.Cmd, error) {
	binary, err := exec.LookPath(args[0])
	if err != nil {
		return nil, exec.ErrNotFound
	}
	cmd := exec.CommandContext(ctx, binary, args[1:]...)
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home
	}
	env := []string{}
	for _, item := range os.Environ() {
		if !strings.HasPrefix(item, "TERM=") && !strings.HasPrefix(item, "NO_COLOR=") {
			env = append(env, item)
		}
	}
	cmd.Env = append(env, "TERM=dumb", "NO_COLOR=1")
	ownProcessGroup(cmd)
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}

func (l *agentLogin) markFinished() {
	l.markPrinted()
	l.finishOnce.Do(func() { close(l.finished) })
}

func (l *agentLogin) markPrinted() { l.once.Do(func() { close(l.printed) }) }

// read takes output in chunks rather than lines: Claude's prompt for the
// code ends without a newline.
func (l *agentLogin) read(chunk []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.output)+len(chunk) <= agentLoginOutput {
		l.output = append(l.output, chunk...)
	}
	text := ansiEscape.ReplaceAllString(string(l.output), "")
	if l.url == "" {
		l.url = loginURL.FindString(text)
	}
	if l.url == "" {
		return
	}
	if l.pastes {
		l.markPrinted()
		return
	}
	if l.code == "" {
		// The code comes after the link; anything before it is a banner.
		after := text[strings.Index(text, l.url)+len(l.url):]
		l.code = deviceCode.FindString(after)
	}
	if l.code != "" {
		l.markPrinted()
	}
}

func (l *agentLogin) view() agentLoginView {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := agentLoginView{State: l.state, URL: l.url, Code: l.code, Pastes: l.pastes, PasteAddress: l.redirect}
	if l.state == "failed" {
		v.Error = "Sign-in failed or expired. Please try again."
	}
	return v
}

func (s *agentLogins) managedSpec(image string) (agentLoginSpec, error) {
	spec := s.specs[image]
	binary, err := s.installer.CLI(image)
	if err != nil {
		return agentLoginSpec{}, err
	}
	if spec.program != "" {
		spec.program = binary
	}
	if len(spec.login) > 0 {
		spec.login = append([]string{binary}, spec.login[1:]...)
	}
	if len(spec.status) > 0 {
		spec.status = append([]string{binary}, spec.status[1:]...)
	}
	return spec, nil
}
func (s *agentLogins) begin(image string) (*agentLogin, error) {
	spec, err := s.managedSpec(image)
	if err != nil {
		return nil, exec.ErrNotFound
	}
	s.cancel(image)
	if spec.acp {
		return s.beginACP(image, spec)
	}
	ctx, cancel := context.WithTimeout(context.Background(), agentLoginLifetime)
	cmd, err := agentCommand(ctx, spec.login)
	if err != nil {
		cancel()
		return nil, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		cancel()
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = writer, writer
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		reader.Close()
		writer.Close()
		return nil, err
	}
	login := &agentLogin{pastes: spec.pastes, cancel: cancel, printed: make(chan struct{}), finished: make(chan struct{}), state: "pending", stdin: stdin}
	if err := cmd.Start(); err != nil {
		cancel()
		reader.Close()
		writer.Close()
		return nil, err
	}
	writer.Close()
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, err := reader.Read(buffer)
			if n > 0 {
				login.read(buffer[:n])
			}
			if err != nil {
				break
			}
		}
		reader.Close()
	}()
	go func() {
		err := cmd.Wait()
		cancel()
		login.mu.Lock()
		if err == nil {
			login.state = "done"
			if s.signedIn != nil {
				go s.signedIn(image)
			}
		} else {
			login.state = "failed"
			if ctx.Err() == context.DeadlineExceeded {
				login.output = append(login.output, "\nThe sign-in was not finished in time.\n"...)
			}
		}
		login.mu.Unlock()
		login.markFinished()
	}()
	s.mu.Lock()
	s.logins[image] = login
	s.mu.Unlock()
	return login, nil
}

func (s *agentLogins) get(image string) *agentLogin {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.logins[image]
}

func (s *agentLogins) cancel(image string) {
	s.mu.Lock()
	login := s.logins[image]
	delete(s.logins, image)
	s.mu.Unlock()
	if login != nil {
		login.cancel()
	}
}

// report hands out a finished login once, then forgets it, so the next visit
// to Settings shows the agent's own status rather than an old attempt.
func (s *agentLogins) report(image string) *agentLoginView {
	s.mu.Lock()
	defer s.mu.Unlock()
	login := s.logins[image]
	if login == nil {
		return nil
	}
	v := login.view()
	if v.State != "pending" {
		delete(s.logins, image)
	}
	return &v
}

type agentAccountStatus struct {
	Ready     bool            `json:"ready"`
	Version   string          `json:"version,omitempty"`
	CanLogin  bool            `json:"canLogin"`
	Installed bool            `json:"installed"`
	LoggedIn  bool            `json:"loggedIn"`
	Detail    string          `json:"detail,omitempty"`
	Login     *agentLoginView `json:"login,omitempty"`
	// CanInstall offers the Install button (agent_install.go). NeedsRuntime
	// is a CLI whose bots cannot start for want of Node or the adapter.
	CanInstall     bool   `json:"canInstall,omitempty"`
	NeedsRuntime   bool   `json:"needsRuntime,omitempty"`
	ManagedReady   *bool  `json:"managedReady,omitempty"`
	ManagedVersion string `json:"managedVersion,omitempty"`
	UpdateVersion  string `json:"updateVersion,omitempty"`
	// DownloadMB is about what Install downloads.
	DownloadMB int `json:"downloadMB,omitempty"`
	// NoSignIn is an agent with nothing to sign in to.
	NoSignIn bool                   `json:"noSignIn,omitempty"`
	Install  *agentinstall.Progress `json:"install,omitempty"`
}

// status asks the CLI itself. Codex answers with its exit status; Claude
// Code exits non-zero when signed out too, but its JSON says so plainly.
func (s *agentLogins) status(image string) agentAccountStatus {
	spec, err := s.managedSpec(image)
	if err != nil {
		return agentAccountStatus{NoSignIn: s.specs[image].program != ""}
	}
	if spec.program != "" {
		// Ready as soon as it is installed.
		_, err := exec.LookPath(spec.program)
		return agentAccountStatus{Installed: err == nil, LoggedIn: err == nil, NoSignIn: true}
	} else if spec.signedIn != nil {
		return fileStatus(spec)
	}
	ctx, cancel := context.WithTimeout(context.Background(), agentStatusTimeout)
	defer cancel()
	cmd, err := agentCommand(ctx, spec.status)
	if err != nil {
		return agentAccountStatus{Installed: !errors.Is(err, exec.ErrNotFound)}
	}

	out, err := cmd.Output()
	status := agentAccountStatus{Installed: true}
	if image == "claude" {
		var answer struct {
			LoggedIn bool `json:"loggedIn"`

			SubscriptionType string `json:"subscriptionType"`
		}
		if err == nil && json.Unmarshal(out, &answer) == nil && answer.LoggedIn {
			status.LoggedIn = true
			status.Detail = strings.TrimSpace(answer.SubscriptionType)
		}
		return status
	}
	status.LoggedIn = err == nil

	return status
}

type webRequestKey struct{}

// markWeb tags requests that came in on the HTTP listener, so a handler can
// refuse what only the page may do. The Unix socket never passes here.
func markWeb(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), webRequestKey{}, true)))
	})
}

func fromWeb(r *http.Request) bool {
	web, _ := r.Context().Value(webRequestKey{}).(bool)
	return web
}

// agentLoginImage checks that the request came from the page and names an
// agent there is a sign-in for.
func (s *Server) agentLoginImage(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !fromWeb(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "agent sign-in is only for the operator page"})
		return "", false
	}
	image := r.PathValue("image")
	if _, ok := s.agentLogins.specs[image]; !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "no sign-in for this agent"})
		return "", false
	}
	return image, true
}

func (s *Server) getAgentLogins(w http.ResponseWriter, r *http.Request) {
	if !fromWeb(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "agent sign-in is only for the operator page"})
		return
	}
	result := map[string]agentAccountStatus{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for image := range s.agentLogins.specs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status := s.agentLogins.status(image)
			spec, specErr := s.agentLogins.managedSpec(image)
			status.CanLogin = status.Installed && len(spec.login) > 0
			if status.Installed && specErr == nil && image != "antigravity" {
				status.Version = cliVersion(r.Context(), spec)
			}
			status.Login = s.agentLogins.report(image)
			s.addInstall(image, &status)
			if status.Version == "" {
				status.Version = status.ManagedVersion
			}
			status.Ready = status.ready()
			mu.Lock()
			result[image] = status
			mu.Unlock()
		}()
	}
	wg.Wait()

	writeJSON(w, http.StatusOK, result)
}

func (s *Server) startAgentLogin(w http.ResponseWriter, r *http.Request) {
	image, ok := s.agentLoginImage(w, r)
	if !ok {
		return
	}
	if s.agentLogins.specs[image].program != "" {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": agentLoginLabel(image) + " needs no sign-in here"})
		return
	}
	login, err := s.agentLogins.begin(image)
	if errors.Is(err, exec.ErrNotFound) {
		writeJSON(w, http.StatusConflict, map[string]string{"message": agentLoginLabel(image) + " is not installed for this account"})
		return
	}
	if err != nil {
		s.log.Printf("agent sign-in %s: %v", image, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "could not start the sign-in"})
		return
	}
	s.log.Printf("agent sign-in started for %s", image)
	select {
	case <-login.printed:
	case <-time.After(agentLoginPrinted):
	case <-r.Context().Done():
	}
	writeJSON(w, http.StatusOK, login.view())
}

func (s *Server) cancelAgentLogin(w http.ResponseWriter, r *http.Request) {
	image, ok := s.agentLoginImage(w, r)
	if !ok {
		return
	}
	s.agentLogins.cancel(image)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) pasteAgentLoginCode(w http.ResponseWriter, r *http.Request) {
	image, ok := s.agentLoginImage(w, r)
	if !ok {
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	code := strings.TrimSpace(body.Code)
	login := s.agentLogins.get(image)
	if login == nil || !login.pastes {
		writeJSON(w, http.StatusConflict, map[string]string{"message": "no sign-in is waiting for a code"})
		return
	}
	if login.redirect {
		s.finishRedirect(w, r, login, strings.TrimSpace(body.Code))
		return
	}
	if len(code) > 2048 || !pastedCode.MatchString(code) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "that does not look like a sign-in code"})
		return
	}
	login.mu.Lock()
	pending := login.state == "pending"
	var err error
	if pending {
		_, err = io.WriteString(login.stdin, code+"\n")
	}
	login.mu.Unlock()
	if !pending || err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"message": "no sign-in is waiting for a code"})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func agentLoginLabel(image string) string {
	switch image {
	case "claude":
		return "Claude Code"
	case "antigravity":
		return "Antigravity"
	case "opencode":
		return "OpenCode"
	}
	return "Codex"
}
