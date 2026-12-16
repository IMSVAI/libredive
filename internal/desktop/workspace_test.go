package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWorkingDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home) // os.UserHomeDir outside Windows
	chats, err := ChatDir()
	if err != nil || chats != filepath.Join(home, ".libredive", "chats") {
		t.Fatal(chats, err)
	}
	for _, id := range []string{"", "general", "한글"} {
		got, err := workingDir(chats, id, "")
		want := chats
		if id != "" {
			want = filepath.Join(home, ".libredive", "channels", id)
		}
		if err != nil || got != want {
			t.Fatal(got, err)
		}
		if st, e := os.Stat(got); e != nil || !st.IsDir() {
			t.Fatal(got, e)
		}
	}
	invalid := []string{".", "..", "../bad", "x\\y", "x.", "x:y"}
	if runtime.GOOS == "windows" {
		invalid = append(invalid, "CON") // a reserved device name only there
	}
	for _, id := range invalid {
		if _, err := workingDir(chats, id, ""); err == nil {
			t.Fatal(id)
		}
	}
	explicit := filepath.Join(home, "My Folder")
	if got, e := workingDir(chats, "other", explicit); e != nil || got != explicit {
		t.Fatal(got, e)
	}
	if _, e := os.Stat(filepath.Join(home, ".libredive", "channels", "other")); !os.IsNotExist(e) {
		t.Fatal("created unwanted channel directory")
	}
}
