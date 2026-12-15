package desktop

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWorkingDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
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
	for _, id := range []string{".", "..", "../bad", "x\\y", "CON", "x.", "x:y"} {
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
