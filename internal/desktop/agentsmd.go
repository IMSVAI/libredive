package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Adapted from imrs-base/internal/crew/agentsmd.go. Manage only Libredive's
// own workspaces. A user-selected repository keeps its existing instructions.
const markerBegin = "<!-- libredive:begin -->"
const markerEnd = "<!-- libredive:end -->"
const guide = markerBegin + `

## Libredive voice conversations

[STT] means voice mode. Assume the user is looking away from chat. You MUST call Libredive's show_message(text, position) at the start of work, at each major milestone, and before you finish, report a failure, or ask a question. Chat alone will leave the user waiting. For a simple question, one immediate answer via show_message is enough.

1. Take a screenshot first. Check all nine positions and choose the position covering the least readable content. Avoid text, controls, and the user's current work.
2. Pick one of top-left, top-center, top-right, left-center, center, right-center, bottom-left, bottom-center, or bottom-right. For example, if the lower left is clear, call show_message("The export is ready.", "bottom-left").
3. Use the user's language and one or two short sentences (160 characters maximum). Say what you are doing or what changed. Skip routine clicks and repeated updates. Recheck placement if the screen changes. Keep the final chat reply short too. If voice mode ends or the tool is unavailable, continue in chat.

` + markerEnd + "\n"

const ownSectionStart = "\n## My notes\n"

// Write to a fresh file, then replace the generated guide without following links.
func writeGeneratedGuide(dir, name, guide string) error {
	path := filepath.Join(dir, name)
	if existing, err := os.ReadFile(path); err == nil && string(existing) == guide {
		return nil
	}
	f, err := os.CreateTemp(dir, ".libredive-guide-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(guide)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// mergeAgentFile puts block where the old Libredive part was. A file without
// markers keeps all of its text, after the block.
func mergeAgentFile(existing, block, extra string) string {
	if existing == "" {
		return block + extra + ownSectionStart
	}
	begin := strings.Index(existing, markerBegin)
	end := strings.Index(existing, markerEnd)
	if begin >= 0 && end > begin {
		before := existing[:begin]
		after := existing[end+len(markerEnd):]
		after = strings.TrimPrefix(after, "\n")
		return before + block + after
	}
	return block + "\n" + existing
}

func writeGuide(dir string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	root := filepath.Join(home, ".libredive")
	dir = filepath.Clean(dir)
	if !strings.EqualFold(dir, filepath.Join(root, "chats")) && !strings.EqualFold(filepath.Dir(dir), filepath.Join(root, "channels")) {
		return nil
	}
	path := filepath.Join(dir, "AGENTS.md")
	if info, e := os.Lstat(path); e == nil && !info.Mode().IsRegular() {
		return nil
	}
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	content := mergeAgentFile(string(old), guide, "")
	if err := writeGeneratedGuide(dir, "AGENTS.md", content); err != nil {
		return err
	}
	link := filepath.Join(dir, "CLAUDE.md")
	if _, err := os.Lstat(link); errors.Is(err, os.ErrNotExist) {
		if os.Symlink("AGENTS.md", link) == nil {
			return nil
		}
	}
	// Claude supports @ imports on Windows without symlink privileges.
	f, err := os.OpenFile(link, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = f.WriteString("@AGENTS.md\n")
	return errors.Join(err, f.Close())
}
