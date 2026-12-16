package mcp

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"testing"
)

func TestRoleAvailability(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LIBREDIVE_STATE", dir)
	if len(RoleTools("main")) != len(tools()) || len(RoleTools("advisor")) != 1 || len(RoleTools("interface")) != len(tools())+1 {
		t.Fatal("bad defaults")
	}
	if err := os.WriteFile(filepath.Join(dir, "advisor.json"), []byte(`{"mode":"harness"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if len(RoleTools("main")) != len(tools())+2 {
		t.Fatal("expected advisor and status")
	}
	for _, tool := range RoleTools("main") {
		if tool["name"] == "ask_interface" {
			t.Fatal("disabled tool")
		}
	}
	id := rand.Text()
	l, err := Listen(id, func(token, tool string, a object) (object, error) {
		return object{"ok": token == "route" && tool == "ask_advisor" && a["message"] == "help"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	t.Setenv("LIBREDIVE_PIPE", id)
	t.Setenv("LIBREDIVE_ROUTE", "route")
	out, err := new(desktop).invoke("ask_advisor", object{"message": "help"})
	if err != nil || out[0]["text"] != `{"ok":true}` {
		t.Fatal(out, err)
	}
}
