package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateElevation(t *testing.T) {
	for _, tc := range []struct {
		e           bool
		k           uint32
		l           uint64
		valid, want bool
	}{
		{false, 3, 1, false, true}, {true, 1, 0, true, true}, {true, 2, 0, true, false}, {true, 1, 1, true, false}, {true, 1, 0, false, false}, {true, 0, 0, true, false},
	} {
		if allowUpdate(tc.e, tc.k, tc.l, tc.valid) != tc.want {
			t.Fatalf("%+v", tc)
		}
	}
}
func TestUpdatePreflight(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if verifyInstall(dir) == nil {
		t.Fatal("missing receipt")
	}
	if err = place(root, sample("release"), func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err = verifyInstall(dir); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, appName), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if verifyInstall(dir) == nil {
		t.Fatal("changed executable")
	}
}

func TestReadOnlyUpdateHost(t *testing.T) {
	if os.Getenv("LIBREDIVE_VERIFY_UPDATE_HOST") != "1" {
		t.Skip("explicit read-only integration test")
	}
	in := installer{sys: newSystem()}
	dir, _ := in.sys.installed()
	if dir != in.defaultDir() {
		t.Fatal("installation path mismatch")
	}
	if err := checkUpdateElevation(); err != nil {
		t.Fatal(err)
	}
	if err := verifyInstall(dir); err != nil {
		t.Fatal(err)
	}
}
