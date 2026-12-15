package agentinstall

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// CLI resolves the native CLI paired with the published adapter. Never
// consult PATH, including when an install is missing or incomplete.
func (in *Installer) CLI(image string) (string, error) {
	argv, err := in.ManagedCommand(image, nil)
	if err != nil {
		return "", err
	}
	switch image {
	case "claude", "codex":
		dir := filepath.Clean(filepath.Join(filepath.Dir(argv[1]), "..", "..", "..", ".."))
		if image == "codex" {
			return in.codexNative(filepath.Join(dir, "node_modules")), nil
		}
		dirs, err := in.agentDirs(dir, recipes[image])
		if err != nil {
			return "", err
		}
		return filepath.Join(dirs[len(dirs)-1], in.platform.program("claude")), nil
	}
	return argv[0], nil
}

// CarryChats imports only the old shared chat project. Channel transcripts
// are carried individually on load. Never copy an account configuration.
func (in *Installer) CarryChats(cwd string) error {
	from := in.before["claude"]
	if from == "" || !filepath.IsAbs(cwd) {
		return nil
	}
	project := regexp.MustCompile("[^a-zA-Z0-9]").ReplaceAllString(filepath.Clean(cwd), "-")
	entries, err := os.ReadDir(filepath.Join(from, "projects", project))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	validID := regexp.MustCompile("^[a-zA-Z0-9_-]+$")
	for _, entry := range entries {
		if id, ok := strings.CutSuffix(entry.Name(), ".jsonl"); ok && entry.Type().IsRegular() && validID.MatchString(id) {
			if err := in.CarrySession("claude", id); err != nil {
				return err
			}
		}
	}
	return nil
}
