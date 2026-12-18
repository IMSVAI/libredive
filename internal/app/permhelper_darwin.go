package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/IMSVAI/libredive/internal/macdesk"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// The permission helper, as other Mac apps that need these grants do it:
// System Settings opens at the pane, and a small floating window holds
// Libredive's icon to drag into the pane's list when Libredive is not
// listed there (or to drop in again after a rebuild changed its identity).
// The page asks for it through the bridge:
//
//	permissionHelper  "screen-recording" | "accessibility" | "input-monitoring" | "" (close)
//	relaunch          quit and open Libredive again, so new grants apply

var (
	helperOnce    sync.Once
	helperErr     error
	helperWindow  objc.ID
	helperLabel   objc.ID
	sendDragFrame func(objc.ID, objc.SEL, nsRect, objc.ID) // setDraggingFrame:contents:
)

var paneNames = map[string]string{
	"screen-recording": "Screen & System Audio Recording",
	"accessibility":    "Accessibility",
	"input-monitoring": "Input Monitoring",
}

func (v *macView) addPermissionHelper() {
	v.bindings["permissionHelper"] = func(kind string) {
		if kind == "" {
			hidePermissionHelper()
			return
		}
		if _, ok := paneNames[kind]; !ok {
			return
		}
		_ = macdesk.OpenSettings(macdesk.Permission(kind))
		showPermissionHelper(kind)
	}
	v.bindings["relaunch"] = func(string) { relaunch() }
}

// appBundle is the .app holding this binary, or "".
func appBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return ""
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Ext(app) != ".app" {
		return ""
	}
	return app
}

// registerDragIcon defines LibrediveDragIcon, an NSImageView that drags the
// app bundle as a file, which System Settings' privacy lists accept.
func registerDragIcon() error {
	helperOnce.Do(func() {
		if helperErr = initPanels(); helperErr != nil {
			return
		}
		purego.RegisterLibFunc(&sendDragFrame, purego.RTLD_DEFAULT, "objc_msgSend")
		_, helperErr = objc.RegisterClass("LibrediveDragIcon", objc.GetClass("NSImageView"), []*objc.Protocol{objc.GetProtocol("NSDraggingSource")}, nil, []objc.MethodDef{
			{Cmd: sel("mouseDown:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
				app := appBundle()
				if app == "" {
					return
				}
				url := cls("NSURL").Send(sel("fileURLWithPath:"), nsString(app))
				item := cls("NSDraggingItem").Send(sel("alloc")).Send(sel("initWithPasteboardWriter:"), url)
				bounds := sendGetRect(self, sel("bounds"))
				sendDragFrame(item, sel("setDraggingFrame:contents:"), bounds, self.Send(sel("image")))
				items := cls("NSArray").Send(sel("arrayWithObject:"), item)
				item.Send(sel("release"))
				self.Send(sel("beginDraggingSessionWithItems:event:source:"), items, event, self)
			}},
			{Cmd: sel("draggingSession:sourceOperationMaskForDraggingContext:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID, _ int) uint {
				return 1 | 2 | 4 // copy, link, generic
			}},
			// Dragging starts from a window that is not key.
			{Cmd: sel("acceptsFirstMouse:"), Fn: func(_ objc.ID, _ objc.SEL, _ objc.ID) bool { return true }},
		})
	})
	return helperErr
}

func showPermissionHelper(kind string) {
	if registerDragIcon() != nil {
		return
	}
	text := "Not running from Libredive.app: open the app itself to grant permissions."
	if appBundle() != "" {
		text = "1. In System Settings › Privacy & Security › " + paneNames[kind] + ", find Libredive.\n" +
			"2. Not in the list? Drag this icon into the list.\n" +
			"3. Turn Libredive on, then come back here."
	}
	if helperWindow == 0 {
		const w, h = 420.0, 140.0
		// Titled, closable, utility, non-activating, HUD.
		helperWindow = sendRect(cls("NSPanel").Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"),
			nsRect{Size: nsSize{w, h}}, 1|2|16|128|8192, 2, false)
		helperWindow.Send(sel("setReleasedWhenClosed:"), false)
		helperWindow.Send(sel("setTitle:"), nsString("Allow Libredive"))
		helperWindow.Send(sel("setLevel:"), 3)                        // NSFloatingWindowLevel: above System Settings
		helperWindow.Send(sel("setCollectionBehavior:"), uint(1|256)) // all Spaces, over full screen
		helperWindow.Send(sel("setHidesOnDeactivate:"), false)
		if panelsHidden {
			sendFloat(helperWindow, sel("setAlphaValue:"), 0) // self-test: nothing on screen
		}
		content := helperWindow.Send(sel("contentView"))

		icon := sendInitFrame(cls("LibrediveDragIcon").Send(sel("alloc")), sel("initWithFrame:"), nsRect{nsPoint{16, 30}, nsSize{80, 80}})
		if app := appBundle(); app != "" {
			icon.Send(sel("setImage:"), cls("NSWorkspace").Send(sel("sharedWorkspace")).Send(sel("iconForFile:"), nsString(app)))
		} else {
			icon.Send(sel("setImage:"), cls("NSApplication").Send(sel("sharedApplication")).Send(sel("applicationIconImage")))
		}
		icon.Send(sel("setToolTip:"), nsString("Drag into the list in System Settings"))
		content.Send(sel("addSubview:"), icon)
		icon.Send(sel("release"))

		caption := cls("NSTextField").Send(sel("labelWithString:"), nsString("Libredive"))
		sendSetRect(caption, sel("setFrame:"), nsRect{nsPoint{16, 10}, nsSize{80, 18}})
		caption.Send(sel("setAlignment:"), 1) // centre
		content.Send(sel("addSubview:"), caption)

		helperLabel = cls("NSTextField").Send(sel("wrappingLabelWithString:"), nsString(""))
		sendSetRect(helperLabel, sel("setFrame:"), nsRect{nsPoint{108, 12}, nsSize{w - 124, h - 24}})
		content.Send(sel("addSubview:"), helperLabel)

		// Bottom right of the screen, clear of System Settings' list.
		area := workArea()
		// NSWindow has setFrame:display:, not NSView's setFrame:.
		sendSetFrame(helperWindow, sel("setFrame:display:"), nsRect{nsPoint{area.Origin.X + area.Size.W - w - 24, area.Origin.Y + 24}, nsSize{w, h + 28}}, false)
	}
	helperLabel.Send(sel("setStringValue:"), nsString(text))
	helperWindow.Send(sel("orderFrontRegardless"))
}

func hidePermissionHelper() {
	if helperWindow != 0 {
		helperWindow.Send(sel("orderOut:"), objc.ID(0))
	}
}

// relaunch opens Libredive again once this process has exited (gui.lock
// allows one at a time), through Launch Services so the new process is
// again the app that macOS grants permissions to; then it quits.
func relaunch() {
	app := appBundle()
	if app == "" {
		return
	}
	pid := strconv.Itoa(os.Getpid())
	cmd := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; exec /usr/bin/open "$2"`, "relaunch", pid, app)
	if cmd.Start() != nil {
		return
	}
	cmd.Process.Release()
	stopApp()
}
