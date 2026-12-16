package paddock

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrepareRoutes(t *testing.T) {
	file := filepath.Join(t.TempDir(), "paddock-managed.json")
	raw := `{"instances":[{"name":"chat-a","queue":[{"id":"preserved"}],"mcpServers":[{"name":"libredive","env":[{"name":"LIBREDIVE_STATE","value":"state"}]}]},{"name":"libredive-helper-interface","queue":[{"id":"stale"}]}]}`
	if err := os.WriteFile(file, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := PrepareRoutes(file)
	if err != nil {
		t.Fatal(err)
	}
	token := r.tokens["chat-a"]
	if token == "" || r.Sender(token) != "chat-a" {
		t.Fatal("not registered")
	}
	r, err = PrepareRoutes(file)
	if err != nil || r.Sender(token) != "" {
		t.Fatal("route did not rotate")
	}
	data, _ := os.ReadFile(file)
	s := string(data)
	if !strings.Contains(s, "preserved") || strings.Contains(s, "stale") || strings.Count(s, "LIBREDIVE_ROUTE") != 1 || !strings.Contains(s, "LIBREDIVE_STATE") {
		t.Fatal("invalid restore")
	}
}
