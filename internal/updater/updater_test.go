package updater

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type mockHTTP func(*http.Request) (*http.Response, error)

func (f mockHTTP) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestReleaseFlow(t *testing.T) {
	dir := t.TempDir()
	done := make(chan struct{})
	w := httptest.NewRecorder()
	u := New(dir, func() { close(done) })
	if u.Status().Channel != "stable" || u.SetChannel("other") == nil {
		t.Fatal("channel validation")
	}
	if err := u.SetChannel("nightly"); err != nil || New(dir, nil).Status().Channel != "nightly" {
		t.Fatal(err)
	}
	data := "test"
	u.http.Transport = mockHTTP(func(r *http.Request) (*http.Response, error) {
		body := data
		switch r.URL.String() {
		case api + "?per_page=100":
			body = fmt.Sprintf(`[{"tag_name":"nightly-261215-1234567","draft":true,"prerelease":true},{"tag_name":"nightly-261215-abcdef0","prerelease":true,"body":"libredive-build: 123","assets":[{"name":"%s","size":4,"digest":"sha256:%x","browser_download_url":"%snightly-261215-abcdef0/%s"}]}]`, WindowsInstaller, sha256.Sum256([]byte("good")), assets, WindowsInstaller)
		case assets + "nightly-261215-abcdef0/" + WindowsInstaller:
		default:
			t.Fatalf("unexpected url %s", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	if s, err := u.Check(context.Background()); err != nil || !s.Available {
		t.Fatal(s, err)
	}
	launched := false
	u.launch = func(p string) error {
		b, err := os.ReadFile(p)
		if string(b) != "good" {
			t.Fatal("unverified bytes")
		}
		launched = true
		return err
	}
	if _, err := u.Apply(context.Background()); err == nil || launched || u.Status().Busy {
		t.Fatal("bad download accepted")
	}
	data = "good"
	u.ServeHTTP(w, httptest.NewRequest("POST", "/api/updates/apply", nil))
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("no quit")
	}
	if !w.Flushed || !launched || w.Code != 200 {
		t.Fatal(w)
	}
}
func TestStable(t *testing.T) {
	u := New(t.TempDir(), nil)
	old := BuiltAt
	defer func() { BuiltAt = old }()
	BuiltAt = "101"
	r := release{Tag: "stable-261215-abcdef0", Body: "libredive-build: 100", Assets: []asset{{Name: WindowsInstaller, Size: 5, Digest: "sha256:" + strings.Repeat("a", 64), URL: assets + "stable-261215-abcdef0/" + WindowsInstaller}}}
	s := u.Status()
	if _, err := u.check(r, &s); err != nil || s.Available {
		t.Fatal("downgrade", err)
	}
	r.Body = "libredive-build: 102"
	if _, err := u.check(r, &s); err != nil || !s.Available {
		t.Fatal("new build", err)
	}
	r.Prerelease = true
	if _, err := u.check(r, &s); err == nil {
		t.Fatal("prerelease on stable")
	}
	r.Prerelease = false
	r.Assets[0].URL = "https://example.org/file"
	if _, err := u.check(r, &s); err == nil {
		t.Fatal("foreign url")
	}
}

func TestSetupGreeting(t *testing.T) {
	if marker := os.Getenv("LIBREDIVE_TEST_GREETING"); marker != "" {
		if marker == "ok" {
			fmt.Print("READY\n")
		} else if marker == "bad" {
			fmt.Print("WRONG\n")
		}
		os.Exit(0)
	}
	for _, marker := range []string{"ok", "bad", "closed"} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSetupGreeting$")
		cmd.Env = append(os.Environ(), "LIBREDIVE_TEST_GREETING="+marker)
		if err := startSetup(cmd); (err == nil) != (marker == "ok") {
			t.Fatalf("%s: %v", marker, err)
		}
	}
}

// Windows never picks a macOS-only prerelease: stable reads only
// /releases/latest (which skips prereleases), and nightly ignores tags that
// do not start with "nightly-".
func TestWindowsIgnoresMacOnly(t *testing.T) {
	r := release{Tag: "macos-nightly-261224-eeeeeee", Prerelease: true}
	if tagPattern.MatchString(r.Tag) || strings.HasPrefix(r.Tag, "nightly-") {
		t.Fatal("a macOS-only tag would pass the Windows nightly filter")
	}
	s := Status{Channel: ChannelNightly}
	if _, err := (&Updater{}).check(r, &s); err == nil {
		t.Fatal("Windows accepted a macOS-only release")
	}
}
