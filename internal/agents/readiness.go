package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// Prepare runs once before Paddock starts. Session discovery for OpenCode
// and Antigravity also invokes ACP, so pin their daemon commands too.
func (s *Server) Prepare(chats string) error {
	in := s.agentInstaller
	in.Isolate()
	if err := in.CarryChats(chats); err != nil {
		return err
	}
	for image := range s.agentLogins.specs {
		argv, err := in.ManagedCommand(image, nil)
		if err != nil {
			argv = []string{filepath.Join(os.Getenv("PADDOCK_MANAGED_AGENTS_DIR"), "uninstalled", image+".exe")}
		}
		raw, err := json.Marshal(argv)
		if err != nil {
			return err
		}
		if err = os.Setenv("PADDOCK_IMAGE_"+strings.ToUpper(image)+"_COMMAND", string(raw)); err != nil {
			return err
		}
	}
	return nil
}
func (status agentAccountStatus) ready() bool {
	return status.Installed && (status.NoSignIn || status.LoggedIn)
}
func (s *Server) ReadyAgents() []string {
	names := []string{"claude", "codex", "opencode", "antigravity"}
	ready := make([]bool, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		wg.Go(func() { ready[i] = s.agentLogins.status(name).ready() })
	}
	wg.Wait()
	result := []string{}
	for i, name := range names {
		if ready[i] {
			result = append(result, name)
		}
	}
	return result
}
