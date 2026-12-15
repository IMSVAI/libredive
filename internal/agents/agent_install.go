// Adapted from imrs-base/internal/server for the authenticated desktop API.
package agents

import (
	"net/http"

	"github.com/IMSVAI/libredive/internal/agentinstall"
)

// Settings installs an agent that is not on this computer (agentinstall).
// Like its sign-in, only the page may start one: putting programs on the
// account is the person's call, never a bot's.

// UseAgentInstaller turns the Install buttons on.
func (s *Server) UseAgentInstaller(installer *agentinstall.Installer) {
	s.agentInstaller = installer
}

// addInstall says whether the page offers Install, and how one is going. A
// CLI alone does not make a bot run: claude and codex bots also need Node.
func (s *Server) addInstall(image string, status *agentAccountStatus) {
	if s.agentInstaller == nil {
		return
	}
	_, err := s.agentInstaller.ManagedCommand(image, nil)
	ready := err == nil
	status.ManagedReady = &ready
	status.Installed = ready
	status.Install = s.agentInstaller.Progress(image)
	status.CanInstall = !ready && s.agentInstaller.Offers(image)
	if ready {
		status.ManagedVersion, status.UpdateVersion = s.agentInstaller.ManagedVersions(image)
	}
	if status.CanInstall || status.UpdateVersion != "" {
		status.DownloadMB = s.agentInstaller.DownloadMB(image)
	}
}

// General needs only installation state. Do not run CLI sign-in checks,
// consume login results or retry onboarding when polling for updates.
func (s *Server) getAgentInstalls(w http.ResponseWriter, r *http.Request) {
	if !fromWeb(r) {
		writeJSON(w, http.StatusForbidden, map[string]string{"message": "agent installs are only for the operator page"})
		return
	}
	result := map[string]agentAccountStatus{}
	for image := range s.agentLogins.specs {
		var status agentAccountStatus
		s.addInstall(image, &status)
		if status.ManagedVersion != "" {
			status.Installed = true
			result[image] = status
		}
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) startAgentInstall(w http.ResponseWriter, r *http.Request) {
	image, ok := s.agentLoginImage(w, r)
	if !ok {
		return
	}
	if !s.agentInstaller.Offers(image) {
		writeJSON(w, http.StatusNotFound, map[string]string{"message": agentLoginLabel(image) + " cannot be installed from here on this system"})
		return
	}
	progress, err := s.agentInstaller.Start(image)
	if err != nil {
		s.log.Printf("agent install %s: %v", image, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "could not start the install"})
		return
	}
	s.log.Printf("agent install started for %s", image)
	writeJSON(w, http.StatusAccepted, progress)
}
