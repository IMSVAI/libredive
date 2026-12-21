package app

import (
	"fmt"
	"log"
	"net/url"
	"strconv"
	"time"

	"github.com/ebitengine/purego/objc"
)

// Page recovery, as recovery_windows.go does it for WebView2: the page
// must report it mounted (immerseLocalPageReady) within 12 s of a load;
// a failed or silent load is retried once, then Libredive offers to open
// the page in the browser. Window › Open Libredive in Browser (⌥⌘B) does
// that at any time.

// readyTimeout and recoveryPrompt are variables for the self-test.
var (
	readyTimeout   = 12 * time.Second
	recoveryPrompt = func(text string) bool { return alert(text, true) }
)

type recovery struct {
	target  string // the page being loaded, "" once it reported ready
	attempt uint64
	timer   *time.Timer
	retried bool
	shown   bool
}

func (v *macView) installRecovery() {
	v.bindings["immerseLocalPageReady"] = func(value string) {
		r := &v.rec
		if r.target == "" || value != strconv.FormatUint(r.attempt, 10) {
			return
		}
		r.timer.Stop()
		r.target = ""
		log.Print("WebKit: local page mounted")
	}
}

// loadLocal loads target and starts the readiness deadline.
func (v *macView) loadLocal(target string) {
	r := &v.rec
	if r.target != target {
		r.retried = false
	}
	r.target = target
	if r.timer != nil {
		r.timer.Stop()
	}
	r.attempt++
	attempt := r.attempt
	r.timer = time.AfterFunc(readyTimeout, func() {
		v.dispatch(func() {
			if current == v && r.attempt == attempt && r.target != "" {
				v.pageFailed("local page readiness timeout")
			}
		})
	})
	log.Print("WebKit: requesting local page navigation")
	u := cls("NSURL").Send(sel("URLWithString:"), nsString(target))
	v.web.Send(sel("loadRequest:"), cls("NSURLRequest").Send(sel("requestWithURL:"), u))
}

// pageFinished asks the page to report when the app has mounted.
func (v *macView) pageFinished() {
	r := &v.rec
	if r.target == "" {
		return
	}
	target, err := url.Parse(r.target)
	if err != nil {
		return
	}
	v.web.Send(sel("evaluateJavaScript:completionHandler:"), nsString(fmt.Sprintf(`(() => {
		if (location.origin !== %q) return;
		const ready = () => {
			if (!document.getElementById("root")?.firstElementChild) return false;
			// Not requestAnimationFrame as on Windows: WebKit holds frames
			// while the window is hidden or behind others, and a window the
			// person switched away from would then look broken.
			setTimeout(() => window.chrome.webview.postMessage(JSON.stringify({method:"immerseLocalPageReady", value:%q})), 0);
			return true;
		};
		if (ready()) return;
		const observer = new MutationObserver(() => { if (ready()) observer.disconnect(); });
		observer.observe(document.body, {childList:true, subtree:true});
		setTimeout(() => observer.disconnect(), 12000);
	})();`, target.Scheme+"://"+target.Host, strconv.FormatUint(r.attempt, 10))), objc.ID(0))
}

// navigationError handles WebKit's didFail(Provisional)Navigation. A load
// replaced by a newer one is reported as cancelled and is not a failure.
func (v *macView) navigationError(err objc.ID) {
	const cancelled = -999 // NSURLErrorCancelled
	code := objc.Send[int](err, sel("code"))
	if code == cancelled || v.rec.target == "" {
		return
	}
	v.pageFailed(fmt.Sprintf("navigation failed (%d): %s", code, goString(err.Send(sel("localizedDescription")))))
}

func (v *macView) pageFailed(reason string) {
	log.Printf("WebKit: %s", reason)
	r := &v.rec
	if !r.retried {
		r.retried = true
		v.loadLocal(r.target)
		return
	}
	r.timer.Stop()
	r.target = ""
	if r.shown {
		return
	}
	r.shown = true
	if recoveryPrompt("Libredive could not display its page. Open Libredive in your browser?") {
		openInBrowser(v.start)
	}
}
