// Adapted from imrs-base/internal/server for the authenticated desktop API.
package agents

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// antigravityToken is where Antigravity's ACP server keeps its sign-in.
func antigravityToken() string {
	home := os.Getenv("GEMINI_HOME")
	if home == "" {
		user, _ := os.UserHomeDir()
		home = filepath.Join(user, ".gemini")
	}
	return filepath.Join(home, "antigravity-acp", "acp_token.json")
}

// fileStatus is an agent with no status command: installed when its program
// is on PATH, signed in when its credentials file is there. The file is
// never opened.
func fileStatus(spec agentLoginSpec) agentAccountStatus {
	status := agentAccountStatus{}
	if _, err := exec.LookPath(spec.login[0]); err == nil {
		status.Installed = true
	}
	if info, err := os.Stat(spec.signedIn()); err == nil && !info.IsDir() && info.Size() > 0 {
		status.LoggedIn = true
		status.Detail = "signed in on this computer"
	}
	return status
}

// beginACP signs Antigravity in through its ACP server: initialize, then
// authenticate. The server prints a Google link on stderr and waits for the
// redirect on a 127.0.0.1 port; its answer to authenticate means it is done.
// BROWSER=true keeps it from opening a browser on this computer.
func (s *agentLogins) beginACP(image string, spec agentLoginSpec) (*agentLogin, error) {
	ctx, cancel := context.WithTimeout(context.Background(), agentLoginLifetime)
	cmd, err := agentCommand(ctx, spec.login)
	if err != nil {
		cancel()
		return nil, err
	}
	cmd.Env = append(cmd.Env, "BROWSER=true")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		cancel()
		return nil, err
	}
	cmd.Stderr = writer
	login := &agentLogin{pastes: true, redirect: true, cancel: cancel, printed: make(chan struct{}), finished: make(chan struct{}), state: "pending", stdin: stdin}
	if err := cmd.Start(); err != nil {
		cancel()
		reader.Close()
		writer.Close()
		return nil, err
	}
	writer.Close()
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"authenticate","params":{"methodId":"oauth-personal"}}`,
	} {
		_, _ = io.WriteString(stdin, line+"\n")
	}
	go func() {
		buffer := make([]byte, 4096)
		for {
			n, err := reader.Read(buffer)
			if n > 0 {
				login.read(buffer[:n])
				login.mu.Lock()
				if login.url != "" && login.redirectPort == "" {
					login.redirectPort = redirectPort(login.url)
				}
				login.mu.Unlock()
			}
			if err != nil {
				break
			}
		}
		reader.Close()
	}()
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64<<10), 4<<20)
		for scanner.Scan() {
			var answer struct {
				ID     *int            `json:"id"`
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(scanner.Bytes(), &answer) != nil || answer.ID == nil || *answer.ID != 2 {
				continue
			}
			login.mu.Lock()
			if answer.Error != nil {
				login.state = "failed"
				login.output = append(login.output, "\n"+answer.Error.Message+"\n"...)
			} else {
				login.state = "done"
				if s.signedIn != nil {
					go s.signedIn(image)
				}
			}
			login.mu.Unlock()
			login.markFinished()
			// Let the server finish answering the browser's redirect first.
			time.AfterFunc(2*time.Second, cancel)
			return
		}
	}()
	go func() {
		err := cmd.Wait()
		cancel()
		login.mu.Lock()
		if login.state == "pending" {
			login.state = "failed"
			if ctx.Err() == context.DeadlineExceeded {
				login.output = append(login.output, "\nThe sign-in was not finished in time.\n"...)
			} else if err != nil {
				login.output = append(login.output, "\n"+err.Error()+"\n"...)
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

// redirectPort is the port of the redirect_uri in a Google sign-in link.
func redirectPort(link string) string {
	parsed, err := url.Parse(link)
	if err != nil {
		return ""
	}
	redirect, err := url.Parse(parsed.Query().Get("redirect_uri"))
	if err != nil || !loopbackHost(redirect.Hostname()) {
		return ""
	}
	return redirect.Port()
}

// finishRedirect opens, on this computer, the address the person's browser
// could not: Google's redirect to the sign-in's own 127.0.0.1 port. Only that
// port is opened, never another address.
func (s *Server) finishRedirect(w http.ResponseWriter, r *http.Request, login *agentLogin, address string) {
	parsed, err := url.Parse(address)
	login.mu.Lock()
	port, pending := login.redirectPort, login.state == "pending"
	login.mu.Unlock()
	if !pending {
		writeJSON(w, http.StatusConflict, map[string]string{"message": "no sign-in is waiting"})
		return
	}
	if err != nil || parsed.Scheme != "http" || !loopbackHost(parsed.Hostname()) || port == "" || parsed.Port() != port || len(address) > 4096 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "paste the whole address the browser ended on after sign-in; it starts with http://127.0.0.1:" + port})
		return
	}
	if reason := parsed.Query().Get("error"); reason != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": fmt.Sprintf("Google answered %s; sign in again", reason)})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.String(), nil)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "that address cannot be opened"})
		return
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
		response.Body.Close()
	} else if login.view().State != "done" {
		// The server may have answered authenticate and gone before the
		// redirect's own answer; only a sign-in that did not finish failed.
		writeJSON(w, http.StatusBadGateway, map[string]string{"message": "the sign-in was no longer waiting on this computer; start again"})
		return
	}
	// Wait a moment for the server's answer, so the page sees it done.
	deadline := time.Now().Add(5 * time.Second)
	for login.view().State == "pending" && time.Now().Before(deadline) && r.Context().Err() == nil {
		time.Sleep(100 * time.Millisecond)
	}
	if login.view().State == "pending" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
