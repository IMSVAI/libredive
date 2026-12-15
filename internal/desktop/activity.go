package desktop

import (
	"maps"
	"slices"
	"strings"

	"github.com/IMSVAI/libredive/internal/app"
)

// ACP updates are sparse. Keep the command and paths from the original call
// when a later update contains only output or a terminal status.
func (t *timeline) toolActivity(e *app.Event, u object) {
	raw := child(u, "rawInput")
	title := strings.TrimSpace(e.Title)
	lower := strings.ToLower(title)
	// Claude names MCP tools mcp__server__tool. Codex uses Tool: server/tool
	// and serializes the MCP invocation as {server, tool, arguments}.
	if strings.HasPrefix(lower, "mcp__") || strings.HasPrefix(lower, "tool:") || strings.HasPrefix(lower, "mcp:") ||
		(str(raw, "server") != "" && str(raw, "tool") != "") || strings.HasPrefix(strings.ToLower(str(raw, "name")), "mcp__") {
		if t.mcpCalls == nil {
			t.mcpCalls = make(map[string]bool)
		}
		t.mcpCalls[e.ID] = true
	}
	if t.mcpCalls[e.ID] {
		e.Kind = "other"
		e.Command = ""
		e.Paths = nil
		return
	}
	cmd := str(raw, "command")
	if cmd == "" {
		cmd = str(raw, "cmd")
	}
	if argv, ok := raw["command"].([]any); ok {
		var args []string
		for _, arg := range argv {
			if s, ok := arg.(string); ok {
				args = append(args, s)
			}
		}
		cmd = strings.Join(args, " ")
		// Codex includes the shell launcher. Show the script itself.
		for i, arg := range args {
			if i+2 == len(args) {
				switch strings.ToLower(arg) {
				case "-command", "-c", "-lc", "/c":
					cmd = args[i+1]
				}
			}
		}
	}
	head, rest, _ := strings.Cut(title, " ")
	switch strings.ToLower(strings.TrimSuffix(head, ":")) {
	case "bash", "powershell", "shell", "exec_command":
		e.Kind = "execute"
		if cmd == "" && e.Command == "" {
			cmd = rest
		}
	case "edit", "multiedit", "write", "notebookedit", "apply_patch":
		e.Kind = "edit"
	}
	if cmd != "" && (e.Kind == "execute" || raw["parsed_cmd"] != nil || raw["parsedCmd"] != nil) {
		e.Kind = "execute"
		e.Command = cmd
	}
	if e.Kind == "execute" && e.Command == "" && (strings.Contains(lower, " -command ") || strings.Contains(lower, " -lc ") || strings.Contains(lower, " -c ")) {
		e.Command = title
	}
	changes := child(raw, "changes")
	if len(changes) > 0 || (str(raw, "file_path") != "" && (raw["new_string"] != nil || raw["content"] != nil || raw["edits"] != nil)) {
		e.Kind = "edit"
	}
	if e.Kind == "delete" || e.Kind == "move" {
		e.Kind = "edit"
	}
	if e.Kind == "" {
		e.Kind = "other"
	}
	if e.Kind != "edit" {
		return
	}
	var paths []string
	add := func(path string) {
		if path != "" && !slices.Contains(paths, path) {
			paths = append(paths, path)
		}
	}
	for _, key := range []string{"file_path", "filePath", "path", "notebook_path"} {
		add(str(raw, key))
	}
	for _, path := range slices.Sorted(maps.Keys(changes)) {
		add(path)
		add(str(child(changes, path), "move_path"))
	}
	for _, key := range []string{"locations", "content"} {
		entries, _ := u[key].([]any)
		for _, entry := range entries {
			item, _ := entry.(object)
			if key == "locations" || item["type"] == "diff" {
				add(str(item, "path"))
			}
		}
	}
	if len(paths) > 0 {
		e.Paths = paths
	}
}
