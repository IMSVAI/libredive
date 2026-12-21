package app

import (
	"context"
	"fmt"
	"github.com/ebitengine/purego/objc"
	"image"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain runs the WKWebView self-test on the main thread (AppKit needs
// it; test functions run elsewhere). It opens a real window, so it only
// runs with LIBREDIVE_TEST_WEBVIEW=1.
func TestMain(m *testing.M) {
	if os.Getenv("LIBREDIVE_TEST_WEBVIEW") == "1" {
		if err := webviewSelfTest(); err != nil {
			fmt.Fprintln(os.Stderr, "webview self-test:", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "webview self-test: ok")
	}
	if os.Getenv("LIBREDIVE_TEST_OVERLAY") == "1" {
		if err := overlaySelfTest(); err != nil {
			fmt.Fprintln(os.Stderr, "overlay self-test:", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "overlay self-test: ok")
	}
	if os.Getenv("LIBREDIVE_TEST_APPROVALKEYS") == "1" {
		if err := approvalKeysSelfTest(); err != nil {
			fmt.Fprintln(os.Stderr, "approval keys self-test:", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "approval keys self-test: ok")
	}
	if os.Getenv("LIBREDIVE_TEST_IMAGEPANEL") == "1" {
		if err := imagePanelSelfTest(); err != nil {
			fmt.Fprintln(os.Stderr, "image panel self-test:", err)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, "image panel self-test: ok")
	}
	if os.Getenv("LIBREDIVE_TEST_PERMHELPER") == "1" {
		// On the main thread, invisible: the window, its icon view and the
		// layout calls AppKit checks at run time.
		panelsHidden = true
		for _, kind := range []string{"accessibility", "screen-recording"} {
			showPermissionHelper(kind)
		}
		hidePermissionHelper()
		fmt.Fprintln(os.Stderr, "permission helper self-test: ok")
	}
	os.Exit(m.Run())
}

// webviewSelfTest loads the real UI (web/dist, demo backend) in the window
// and waits for the page, once it shows the Permissions setup step or the notice, to reach Go
// through the WebView2 bridge and the shared shim (window.immerseOpenExternal).
func webviewSelfTest() error {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer l.Close()
	host, token := l.Addr().String(), "selftest"
	// The demo backend plus a Mac reporting every permission off, so the
	// permission notice (MacPermissions.tsx) must show.
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/permissions", func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"platform":"darwin","screenRecording":false,"accessibility":false,"inputMonitoring":false}`))
	})
	mux.Handle("/", handler(host, token, newMock()))
	srv := http.Server{Handler: mux}
	go srv.Serve(l)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	got := make(chan string, 1)
	testHook = func(b map[string]func(string)) {
		b["immerseOpenExternal"] = func(v string) {
			select {
			case got <- v:
			default:
			}
			cancel()
		}
	}
	testScripts = []string{`(() => {
  // Onboarding (first run) lists a Permissions step on a Mac; the workspace
  // shows the notice.
  const steps = () => { const p = document.querySelector(".onboarding-progress"); return p ? p.innerText.replace(/\s+/g, " ").trim() : ""; };
  const ready = () => document.body && (/Permissions/.test(steps()) || /macOS has not allowed Libredive/.test(document.body.innerText));
  const t = setInterval(() => {
    if (!ready()) return;
    clearInterval(t);
    // Dictation needs getUserMedia, which WebKit offers only to a secure
    // context (127.0.0.1 counts).
    const mic = window.isSecureContext && !!(navigator.mediaDevices && navigator.mediaDevices.getUserMedia); const why = "secure=" + window.isSecureContext + ",md=" + !!navigator.mediaDevices;
    window.immerseOpenExternal("https://example.com/notice?mic=" + mic + "&card=" + /macOS permissions/.test(document.body.innerText) + "&" + why + "&" + encodeURIComponent(steps() || document.body.innerText.match(/macOS has not allowed[^\n]*/)[0]));
  }, 100);
})();`}
	defer func() { testHook, testScripts = nil, nil }()
	if err := window(ctx, "http://"+host+"/#"+token, nil); err != nil {
		return err
	}
	select {
	case v := <-got:
		fmt.Fprintln(os.Stderr, "webview self-test: page sent", v)
		// WebKit exposes navigator.mediaDevices only to an app whose
		// Info.plist has NSMicrophoneUsageDescription (Libredive.app does), so
		// the check applies when this test binary runs inside a bundle.
		// The agents page comes first; the permissions card has its own page.
		if strings.Contains(v, "&card=true&") && strings.Contains(v, "Permissions") {
			return fmt.Errorf("the permissions card is on the agents page")
		}
		if strings.Contains(os.Args[0], ".app/Contents/MacOS/") && !strings.Contains(v, "?mic=true&") {
			return fmt.Errorf("getUserMedia is unavailable in the page")
		}
		return nil
	default:
		return fmt.Errorf("no message from the page before %v", ctx.Err())
	}
}

// imagePanelSelfTest (main thread, invisible) checks that an image panel's
// picture fills exactly the panel at the agent arrow's and the voice
// badge's sizes, not an autoresized larger view cropped to its lower left.
func imagePanelSelfTest() error {
	if err := initPanels(); err != nil {
		return err
	}
	panelsHidden = true
	for _, size := range []float64{32, 64} {
		art := image.NewRGBA(image.Rect(0, 0, int(2*size), int(2*size)))
		drawAgentArrow(art)
		p := imagePanel(art, size)
		p.showAt(nsRect{nsPoint{200, 200}, nsSize{size, size}})
		view := p.box.Send(sel("subviews")).Send(sel("firstObject"))
		got := sendGetRect(view, sel("frame"))
		p.destroy()
		if got != (nsRect{Size: nsSize{size, size}}) {
			return fmt.Errorf("%v-point panel: image view %+v", size, got)
		}
	}
	return nil
}

// approvalKeysSelfTest (main thread, invisible, no key presses) shows an
// approval card and checks that Tab and Esc are registered as global hot
// keys with the hint line, that each answers with Windows' option (Tab the
// approve one, Esc the reject one), and that hiding the card frees them.
func approvalKeysSelfTest() error {
	if err := initPanels(); err != nil {
		return err
	}
	panelsHidden = true
	var got []string
	c := newMacApproval(func(key, option string) { got = append(got, key+"="+option) })
	defer c.destroy()
	prompt := approvalPrompt{Key: "k1", Title: "Allow the tool?", Approve: "allow", Reject: "reject"}
	prompt.Options = append(prompt.Options, struct{ OptionID, Name string }{"allow", "Allow"}, struct{ OptionID, Name string }{"reject", "Reject"})
	for _, key := range []string{"Tab", "Esc"} {
		c.show(prompt)
		if len(c.keys) != 2 || goString(c.hint.Send(sel("stringValue"))) != "Tab 승인 · Esc 취소" || objc.Send[bool](c.hint, sel("isHidden")) {
			return fmt.Errorf("card shows %d hot keys, hint %q", len(c.keys), goString(c.hint.Send(sel("stringValue"))))
		}
		hotMu.Lock()
		var press func()
		for id, fn := range hotFuncs {
			if (key == "Tab" && id == hotNext-1) || (key == "Esc" && id == hotNext) {
				press = fn
			}
		}
		hotMu.Unlock()
		if press == nil {
			return fmt.Errorf("no %s handler", key)
		}
		press()
		hotMu.Lock()
		left := len(hotFuncs)
		hotMu.Unlock()
		if left != 0 || len(c.keys) != 0 {
			return fmt.Errorf("%s left %d hot keys registered", key, left)
		}
		prompt.Key += "x" // a new request each round
	}
	if len(got) != 2 || got[0] != "k1=allow" || got[1] != "k1x=reject" {
		return fmt.Errorf("answers %v", got)
	}
	// Without an approve option there is no Tab.
	c.show(approvalPrompt{Key: "k3", Title: "Continue?", Reject: "reject"})
	if len(c.keys) != 1 || goString(c.hint.Send(sel("stringValue"))) != "Esc 취소" {
		return fmt.Errorf("reject-only card: %d keys", len(c.keys))
	}
	return nil
}
