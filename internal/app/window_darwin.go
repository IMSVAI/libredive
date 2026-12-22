package app

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// AppKit runs on the process's first thread. Package init runs on the main
// goroutine, which is on that thread; keep it there so RunWithBackend,
// called from main, reaches window on it.
func init() { runtime.LockOSThread() }

const title = "Libredive"

type nsPoint struct{ X, Y float64 }
type nsSize struct{ W, H float64 }
type nsRect struct {
	Origin nsPoint
	Size   nsSize
}

var (
	loadOnce sync.Once
	loadErr  error

	// objc_msgSend typed for the struct arguments variadic Send can't pass.
	sendRect     func(objc.ID, objc.SEL, nsRect, uint, uint, bool) objc.ID // initWithContentRect:styleMask:backing:defer:
	sendFrame    func(objc.ID, objc.SEL, nsRect, objc.ID) objc.ID          // initWithFrame:configuration:
	sendSize     func(objc.ID, objc.SEL, nsSize)                           // setContentMinSize:
	sendGetRect  func(objc.ID, objc.SEL) nsRect                            // visibleFrame
	sendSetFrame func(objc.ID, objc.SEL, nsRect, bool)                     // setFrame:display:
	sendEvent    func(objc.ID, objc.SEL, uint, nsPoint, uint, float64, int, objc.ID, int16, int, int) objc.ID
)

func sel(name string) objc.SEL { return objc.RegisterName(name) }
func cls(name string) objc.ID  { return objc.ID(objc.GetClass(name)) }

func nsString(s string) objc.ID {
	b := append([]byte(s), 0)
	id := cls("NSString").Send(sel("stringWithUTF8String:"), unsafe.Pointer(&b[0]))
	runtime.KeepAlive(b)
	return id
}

func goString(id objc.ID) string {
	if id == 0 {
		return ""
	}
	p := objc.Send[*byte](id, sel("UTF8String"))
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

func loadKits() error {
	loadOnce.Do(func() {
		for _, fw := range []string{
			"/System/Library/Frameworks/AppKit.framework/AppKit",
			"/System/Library/Frameworks/WebKit.framework/WebKit",
		} {
			if _, err := purego.Dlopen(fw, purego.RTLD_LAZY|purego.RTLD_GLOBAL); err != nil {
				loadErr = err
				return
			}
		}
		for _, fn := range []any{&sendRect, &sendFrame, &sendSize, &sendGetRect, &sendSetFrame, &sendEvent} {
			purego.RegisterLibFunc(fn, purego.RTLD_DEFAULT, "objc_msgSend")
		}
		loadErr = registerDelegate()
	})
	return loadErr
}

// The one window's state; delegate methods find it here.
type macView struct {
	app, window, web objc.ID
	start            string
	bindings         map[string]func(string)
	rec              recovery // recovery_darwin.go
}

var (
	current  *macView
	delegate objc.ID
)

// Set by tests only: extra bindings and page scripts for the bridge self-test.
var (
	testHook    func(map[string]func(string))
	testScripts []string
)

// registerDelegate defines LibrediveDelegate: the app's and the window's
// delegate, the page's script message handler and its UI delegate.
func registerDelegate() error {
	var protocols []*objc.Protocol
	for _, name := range []string{"NSApplicationDelegate", "NSWindowDelegate", "WKScriptMessageHandler", "WKUIDelegate", "WKNavigationDelegate"} {
		if p := objc.GetProtocol(name); p != nil {
			protocols = append(protocols, p)
		}
	}
	class, err := objc.RegisterClass("LibrediveDelegate", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
		{Cmd: sel("userContentController:didReceiveScriptMessage:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, message objc.ID) {
			if current != nil {
				current.receive(goString(message.Send(sel("body"))))
			}
		}},
		// Quitting returns from -run so main's deferred cleanup (paddock,
		// the server) still runs; -terminate: would exit the process.
		{Cmd: sel("applicationShouldTerminate:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) uint {
			stopApp()
			return 0 // NSTerminateCancel
		}},
		{Cmd: sel("windowWillClose:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) { stopApp() }},
		{Cmd: sel("quit:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) { stopApp() }},
		// Window › Open Libredive in Browser, and page recovery
		// (recovery_darwin.go).
		{Cmd: sel("openInBrowser:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) {
			if current != nil {
				openInBrowser(current.start)
			}
		}},
		{Cmd: sel("webView:didFinishNavigation:"), Fn: func(_ objc.ID, _ objc.SEL, _, _ objc.ID) {
			if current != nil {
				current.pageFinished()
			}
		}},
		{Cmd: sel("webView:didFailNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, err objc.ID) {
			if current != nil {
				current.navigationError(err)
			}
		}},
		{Cmd: sel("webView:didFailProvisionalNavigation:withError:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, err objc.ID) {
			if current != nil {
				current.navigationError(err)
			}
		}},
		{Cmd: sel("runQueued:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) { runQueued() }},
		// window.open and target=_blank: web links go to the browser (as the
		// shim does); nothing opens a second view.
		{Cmd: sel("webView:createWebViewWithConfiguration:forNavigationAction:windowFeatures:"), Fn: func(_ objc.ID, _ objc.SEL, _, _, action, _ objc.ID) objc.ID {
			if current != nil {
				link := goString(action.Send(sel("request")).Send(sel("URL")).Send(sel("absoluteString")))
				if away := external(current.start, link); away != "" {
					openInBrowser(away)
				}
			}
			return 0
		}},
		{Cmd: sel("webView:runJavaScriptAlertPanelWithMessage:initiatedByFrame:completionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, message, _ objc.ID, done objc.Block) {
			alert(goString(message), false)
			callBlock(done)
		}},
		{Cmd: sel("webView:runJavaScriptConfirmPanelWithMessage:initiatedByFrame:completionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, message, _ objc.ID, done objc.Block) {
			callBlock(done, boolArg(alert(goString(message), true)))
		}},
		// <input type=file> for attachments.
		{Cmd: sel("webView:runOpenPanelWithParameters:initiatedByFrame:completionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, params, _ objc.ID, done objc.Block) {
			panel := cls("NSOpenPanel").Send(sel("openPanel"))
			panel.Send(sel("setCanChooseFiles:"), true)
			panel.Send(sel("setCanChooseDirectories:"), false)
			panel.Send(sel("setAllowsMultipleSelection:"), objc.Send[bool](params, sel("allowsMultipleSelection")))
			if objc.Send[int](panel, sel("runModal")) == 1 { // NSModalResponseOK
				callBlock(done, uintptr(panel.Send(sel("URLs"))))
				return
			}
			callBlock(done, 0)
		}},
		// Dictation's getUserMedia, for the app's own page only. macOS still
		// asks the person (NSMicrophoneUsageDescription in Info.plist).
		{Cmd: sel("webView:requestMediaCapturePermissionForOrigin:initiatedByFrame:type:decisionHandler:"), Fn: func(_ objc.ID, _ objc.SEL, _, origin, _ objc.ID, kind int, decide objc.Block) {
			decision := 2 // WKPermissionDecisionDeny
			if current != nil && kind == 1 /* WKMediaCaptureTypeMicrophone */ &&
				sameHost(current.start, goString(origin.Send(sel("host"))), objc.Send[int](origin, sel("port"))) {
				decision = 1 // WKPermissionDecisionGrant
			}
			callBlock(decide, uintptr(decision))
		}},
	})
	if err != nil {
		return err
	}
	delegate = objc.ID(class).Send(sel("new"))
	return nil
}

// sameHost reports whether host:port is the app's own server in start.
func sameHost(start, host string, port int) bool {
	u, err := url.Parse(start)
	return err == nil && u.Hostname() == host && u.Port() == strconv.Itoa(port)
}

func stopApp() {
	if current == nil {
		return
	}
	app := current.app
	app.Send(sel("stop:"), objc.ID(0))
	// -stop: takes effect after the next event; post one so -run returns now.
	event := sendEvent(cls("NSEvent"), sel("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:"),
		15 /* NSEventTypeApplicationDefined */, nsPoint{}, 0, 0, 0, 0, 0, 0, 0)
	app.Send(sel("postEvent:atStart:"), event, true)
}

func alert(text string, confirm bool) bool {
	a := cls("NSAlert").Send(sel("new"))
	defer a.Send(sel("release"))
	a.Send(sel("setMessageText:"), nsString(title))
	a.Send(sel("setInformativeText:"), nsString(text))
	a.Send(sel("addButtonWithTitle:"), nsString("OK"))
	if confirm {
		a.Send(sel("addButtonWithTitle:"), nsString("Cancel"))
	}
	return objc.Send[int](a, sel("runModal")) == 1000 // NSAlertFirstButtonReturn
}

func (v *macView) receive(raw string) {
	var message struct {
		Method string
		Value  string
	}
	if json.Unmarshal([]byte(raw), &message) == nil {
		if handler := v.bindings[message.Method]; handler != nil {
			handler(message.Value)
		}
	}
}

// bridge gives the page the WebView2 messaging the shared shim and web UI
// use (chrome.webview.postMessage) on WebKit's message handler.
const bridge = `(() => {
  const post = (m) => window.webkit.messageHandlers.libredive.postMessage(String(m));
  window.chrome = window.chrome || {};
  window.chrome.webview = window.chrome.webview || { postMessage: post, addEventListener() {}, removeEventListener() {} };
})();`

func window(ctx context.Context, start string, b Backend) error {
	if err := loadKits(); err != nil {
		log.Printf("WebKit unavailable (%v); opening the browser", err)
		return openElsewhere(ctx, start)
	}
	pool := cls("NSAutoreleasePool").Send(sel("new"))
	defer pool.Send(sel("drain"))

	v := &macView{start: start, bindings: map[string]func(string){}}
	v.bindings["immerseOpenExternal"] = func(link string) {
		if away := external(start, link); away != "" {
			openInBrowser(away)
		}
	}
	v.addPermissionHelper()
	if testHook != nil {
		testHook(v.bindings)
	}
	current = v
	defer func() { current = nil }()

	v.app = cls("NSApplication").Send(sel("sharedApplication"))
	v.app.Send(sel("setActivationPolicy:"), 0) // NSApplicationActivationPolicyRegular
	v.app.Send(sel("setDelegate:"), delegate)
	v.app.Send(sel("setMainMenu:"), mainMenu())

	// 1280×860 points, no larger than the screen, centred (placeWindow).
	area := sendGetRect(cls("NSScreen").Send(sel("mainScreen")), sel("visibleFrame"))
	x, y, w, h := placeWindow(int(area.Origin.X), int(area.Origin.Y), int(area.Size.W), int(area.Size.H), 96)
	frame := nsRect{nsPoint{float64(x), float64(y)}, nsSize{float64(w), float64(h)}}
	const style = 1 | 2 | 4 | 8 // titled, closable, miniaturizable, resizable
	v.window = sendRect(cls("NSWindow").Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"), frame, style, 2 /* buffered */, false)
	v.window.Send(sel("setReleasedWhenClosed:"), false)
	v.window.Send(sel("setTitle:"), nsString(title))
	v.window.Send(sel("setDelegate:"), delegate)
	sendSize(v.window, sel("setContentMinSize:"), nsSize{float64(min(420, w)), float64(min(480, h))})
	sendSetFrame(v.window, sel("setFrame:display:"), frame, false)

	config := cls("WKWebViewConfiguration").Send(sel("new"))
	defer config.Send(sel("release"))
	content := config.Send(sel("userContentController"))
	content.Send(sel("addScriptMessageHandler:name:"), delegate, nsString("libredive"))
	for _, source := range append([]string{bridge, shim}, testScripts...) {
		script := cls("WKUserScript").Send(sel("alloc")).Send(sel("initWithSource:injectionTime:forMainFrameOnly:"), nsString(source), 0 /* AtDocumentStart */, true)
		content.Send(sel("addUserScript:"), script)
		script.Send(sel("release"))
	}
	// Each run has a new port and token; keep nothing between runs.
	config.Send(sel("setWebsiteDataStore:"), cls("WKWebsiteDataStore").Send(sel("nonPersistentDataStore")))

	v.web = sendFrame(cls("WKWebView").Send(sel("alloc")), sel("initWithFrame:configuration:"), nsRect{Size: frame.Size}, config)
	defer v.web.Send(sel("release"))
	v.web.Send(sel("setUIDelegate:"), delegate)
	v.web.Send(sel("setNavigationDelegate:"), delegate)
	v.web.Send(sel("setAutoresizingMask:"), uint(2|16)) // width and height sizable
	v.window.Send(sel("setContentView:"), v.web)

	v.installRecovery()
	v.loadLocal(start)

	// Voice overlays (cursor arrow, bubbles, listening badge): overlay_darwin.go.
	defer v.overlays(start, b)()

	v.window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	v.app.Send(sel("activateIgnoringOtherApps:"), true)

	// The updater's quit (ctx) and SIGINT/SIGTERM close the window on the
	// main thread.
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
		case <-signals:
		case <-done:
			return
		}
		delegate.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("quit:"), objc.ID(0), false)
	}()

	v.app.Send(sel("run"))
	v.web.Send(sel("stopLoading"))
	content.Send(sel("removeScriptMessageHandlerForName:"), nsString("libredive"))
	v.window.Send(sel("setDelegate:"), objc.ID(0))
	v.window.Send(sel("close"))
	v.window.Send(sel("release"))
	return nil
}

// mainMenu is the app menu (Hide, Quit) and Edit (undo, cut, copy, paste,
// select all): without an Edit menu the page's text fields get no editing
// shortcuts.
func mainMenu() objc.ID {
	item := func(label, action, key string) objc.ID {
		var s objc.SEL
		if action != "" {
			s = sel(action)
		}
		return cls("NSMenuItem").Send(sel("alloc")).Send(sel("initWithTitle:action:keyEquivalent:"), nsString(label), s, nsString(key))
	}
	submenu := func(label string, items ...objc.ID) objc.ID {
		menu := cls("NSMenu").Send(sel("alloc")).Send(sel("initWithTitle:"), nsString(label))
		for _, i := range items {
			menu.Send(sel("addItem:"), i)
		}
		top := item(label, "", "")
		top.Send(sel("setSubmenu:"), menu)
		return top
	}
	separator := func() objc.ID { return cls("NSMenuItem").Send(sel("separatorItem")) }
	redo := item("Redo", "redo:", "z")
	redo.Send(sel("setKeyEquivalentModifierMask:"), uint(1<<17|1<<20)) // shift+command
	bar := cls("NSMenu").Send(sel("new"))
	bar.Send(sel("addItem:"), submenu(title, item("Hide "+title, "hide:", "h"), separator(), item("Quit "+title, "terminate:", "q")))
	bar.Send(sel("addItem:"), submenu("Edit", item("Undo", "undo:", "z"), redo, separator(),
		item("Cut", "cut:", "x"), item("Copy", "copy:", "c"), item("Paste", "paste:", "v"), item("Select All", "selectAll:", "a")))
	browser := item("Open "+title+" in Browser", "openInBrowser:", "b")
	browser.Send(sel("setKeyEquivalentModifierMask:"), uint(1<<19|1<<20)) // option+command
	bar.Send(sel("addItem:"), submenu("Window", item("Minimize", "performMiniaturize:", "m"), item("Close", "performClose:", "w"), separator(), browser))
	return bar
}

func openInBrowser(link string) { _ = exec.Command("/usr/bin/open", link).Start() }

// openElsewhere is the fallback without WebKit: the default browser, until
// ctx ends or a signal.
func openElsewhere(ctx context.Context, start string) error {
	if err := exec.Command("/usr/bin/open", start).Run(); err != nil {
		return errors.Join(errors.New("open the browser"), err)
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	select {
	case <-ctx.Done():
	case <-stop:
	}
	return nil
}

var (
	queueMu sync.Mutex
	queued  []func()
)

// dispatch runs fn on the main (AppKit) thread, from any goroutine.
func (v *macView) dispatch(fn func()) {
	queueMu.Lock()
	queued = append(queued, fn)
	queueMu.Unlock()
	delegate.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("runQueued:"), objc.ID(0), false)
}

func runQueued() {
	queueMu.Lock()
	fns := queued
	queued = nil
	queueMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// eval runs script in the page (main thread), ignoring its result.
func (v *macView) eval(script string) {
	v.dispatch(func() {
		if current == v && v.web != 0 {
			v.web.Send(sel("evaluateJavaScript:completionHandler:"), nsString(script), objc.ID(0))
		}
	})
}
