package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenRotates(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := Dir()
	if dir != filepath.Join(home, "Library", "Logs", "Libredive") {
		t.Fatal(dir)
	}
	f := Open("libredive.log")
	if f == nil {
		t.Fatal("not opened")
	}
	f.WriteString("first\n")
	f.Close()
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatal("dir mode", info.Mode())
	}
	path := filepath.Join(dir, "libredive.log")
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatal("file mode", info.Mode())
	}
	// Past maxLog it moves to .old at the next open.
	if err := os.Truncate(path, maxLog+1); err != nil {
		t.Fatal(err)
	}
	f = Open("libredive.log")
	f.WriteString("second\n")
	f.Close()
	old, _ := os.Stat(path + ".old")
	data, _ := os.ReadFile(path)
	if old == nil || old.Size() != maxLog+1 || strings.TrimSpace(string(data)) != "second" {
		t.Fatal("not rotated", old, string(data))
	}
}
