package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// As in imrs-base's paths.Home and crew.AgentDir, an explicit working
// directory wins. Installed application state stays under LOCALAPPDATA.
func ChatDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".libredive", "chats")
	return dir, os.MkdirAll(dir, 0700)
}

func workingDir(chats, channelID, explicit string) (string, error) {
	if explicit != "" {
		return explicit, nil
	}
	if channelID == "" {
		return chats, nil
	}
	if !filepath.IsLocal(channelID) || channelID == "." || strings.ContainsAny(channelID, "/\\:*?\"<>|") || strings.HasSuffix(channelID, ".") || strings.IndexFunc(channelID, func(r rune) bool { return r < 32 }) >= 0 {
		return "", errors.New("channel name must be a valid Windows folder name")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(home, ".libredive", "channels", channelID)
	return dir, os.MkdirAll(dir, 0700)
}
