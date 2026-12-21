package updater

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeGitHub struct {
	body  string
	calls int
}

func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	f.calls++
	if r.URL.String() != api+"/latest" {
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(f.body)), Header: http.Header{}, Request: r}, nil
}

func stableRelease(tag, dmg string, built int) string {
	b, _ := json.Marshal(map[string]any{
		"tag_name": tag, "body": "libredive-build: " + itoa(built),
		"assets": []map[string]any{{"name": dmg, "size": 1000, "browser_download_url": assets + tag + "/" + dmg}},
	})
	return string(b)
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestMacCheck(t *testing.T) {
	Version, BuiltAt = "261201-aaaaaaa", "100"
	defer func() { Version, BuiltAt = "dev", "0" }()
	dir := t.TempDir()
	gh := &fakeGitHub{body: stableRelease("stable-261220-bbbbbbb", "Libredive-261220-bbbbbbb-arm64.dmg", 200)}
	m := NewMac(dir)
	m.http.Transport = gh
	s, err := m.Check(context.Background())
	if err != nil || !s.Available || s.Latest != "261220-bbbbbbb" || m.page != "https://github.com/IMSVAI/libredive/releases/tag/stable-261220-bbbbbbb" {
		t.Fatal(s, err, m.page)
	}

	// Run does not ask again within a day: the saved check is reused.
	again := NewMac(dir)
	again.http.Transport = gh
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	again.Run(ctx)
	if gh.calls != 1 || !again.Status().Available || again.page == "" {
		t.Fatal("rechecked within a day", gh.calls, again.Status())
	}

	// Apply opens the release page in the browser, nothing else.
	var opened string
	openPage = func(u string) error { opened = u; return nil }
	w := httptest.NewRecorder()
	again.ServeHTTP(w, httptest.NewRequest("POST", "/api/updates/apply", nil))
	if w.Code != 200 || opened != again.page {
		t.Fatal(w.Code, w.Body.String(), opened)
	}

	// The automatic check can be turned off and stays off.
	w = httptest.NewRecorder()
	again.ServeHTTP(w, httptest.NewRequest("POST", "/api/updates/auto", strings.NewReader(`{"autoCheck":false}`)))
	var reply macReply
	if json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.AutoCheck || reply.Platform != "darwin" || NewMac(dir).auto {
		t.Fatal(w.Body.String())
	}
}

func TestMacRelease(t *testing.T) {
	Version, BuiltAt = "261220-bbbbbbb", "200"
	defer func() { Version, BuiltAt = "dev", "0" }()
	s := Status{Channel: ChannelStable}
	var r release
	json.Unmarshal([]byte(stableRelease("stable-261220-bbbbbbb", "Libredive-261220-bbbbbbb-arm64.dmg", 200)), &r)
	if _, err := macRelease(r, &s); err != nil || s.Available {
		t.Fatal("same version offered", s, err)
	}
	json.Unmarshal([]byte(stableRelease("stable-261221-ccccccc", "libredive-setup-x64.exe", 300)), &r)
	if page, err := macRelease(r, &s); err != nil || page != "" || s.Available {
		t.Fatal("a release without the dmg was offered", page, err)
	}
	json.Unmarshal([]byte(stableRelease("nightly-261221-ccccccc", "Libredive-261221-ccccccc-arm64.dmg", 300)), &r)
	if _, err := macRelease(r, &s); err == nil {
		t.Fatal("a nightly tag was accepted on stable")
	}
}
