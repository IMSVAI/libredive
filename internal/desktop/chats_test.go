package desktop

import (
	"github.com/IMSVAI/libredive/internal/app"
	"github.com/IMSVAI/libredive/internal/paddock"
	"testing"
)

func TestMergeChats(t *testing.T) {
	no := false
	live := []app.Instance{{Name: "chat-live", Image: "claude", Title: "claude", SessionID: "1", State: "running"}, {Name: "chat-new", Image: "claude", UpdatedAt: "2026-12-01T00:00:00Z"}}
	saved := []paddock.Session{{Image: "claude", SessionID: "1", Title: "일상적인 인사", UpdatedAt: "2026-11-01T00:00:00Z", LoadSession: &no}, {Image: "codex", SessionID: "1"}, {Image: "codex", SessionID: "1"}, {Image: "claude", SessionID: "2"}, {Image: "codex", SessionID: "3", LoadSession: &no}}
	rows := mergeChats(live, saved, map[string]bool{"claude/2": true})
	if len(rows) != 3 || rows[0].Name != "chat-new" || rows[1].Name != "chat-live" || rows[1].State != "running" || rows[1].Title != "일상적인 인사" || rows[2].Image != "codex" {
		t.Fatalf("merged rows: %+v", rows)
	}
}
