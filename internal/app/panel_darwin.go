package app

import (
	"bytes"
	"image"
	"image/png"
	"runtime"
	"sync"
	"unsafe"

	"github.com/IMSVAI/libredive/internal/macdesk"
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// Overlay panels: borderless, non-activating NSPanels above other apps and
// on every Space, the AppKit counterpart of the Windows layered windows.
// Only buttons take clicks; everything else passes them through. All
// panel calls belong to the main thread.

var (
	panelOnce sync.Once
	panelErr  error

	// objc_msgSend typed for struct and float arguments.
	sendInitFrame func(objc.ID, objc.SEL, nsRect) objc.ID           // initWithFrame:
	sendSetRect   func(objc.ID, objc.SEL, nsRect)                   // setFrame:
	sendCellSize  func(objc.ID, objc.SEL, nsRect) nsSize            // cellSizeForBounds:
	sendGetPoint  func(objc.ID, objc.SEL) nsPoint                   // mouseLocation
	sendFloat     func(objc.ID, objc.SEL, float64)                  // setAlphaValue:, setCornerRadius:
	sendTwoFloats func(objc.ID, objc.SEL, float64, float64) objc.ID // systemFontOfSize:weight:, colorWithWhite:alpha:
	sendGetFloat  func(objc.ID, objc.SEL) float64                   // backingScaleFactor
	panelTarget   objc.ID
	// panelsHidden keeps every panel fully transparent: the overlay
	// self-test exercises AppKit without drawing on the person's screen.
	panelsHidden  bool
	clickHandlers = map[objc.ID]func(){}
)

func initPanels() error {
	panelOnce.Do(func() {
		if panelErr = loadKits(); panelErr != nil {
			return
		}
		for _, fn := range []any{&sendInitFrame, &sendSetRect, &sendCellSize, &sendGetPoint, &sendFloat, &sendTwoFloats, &sendGetFloat} {
			purego.RegisterLibFunc(fn, purego.RTLD_DEFAULT, "objc_msgSend")
		}
		class, err := objc.RegisterClass("LibrediveOverlayTarget", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("clicked:"), Fn: func(_ objc.ID, _ objc.SEL, sender objc.ID) {
				// Desktop automation must not answer for the person: ignore
				// clicks the agent itself injected (macdesk marks them).
				if e := cls("NSApplication").Send(sel("sharedApplication")).Send(sel("currentEvent")); e != 0 && macdesk.Injected(objc.Send[uintptr](e, sel("CGEvent"))) {
					return
				}
				if fn := clickHandlers[sender]; fn != nil {
					fn()
				}
			}},
		})
		if err != nil {
			panelErr = err
			return
		}
		panelTarget = objc.ID(class).Send(sel("new"))
	})
	return panelErr
}

type panel struct {
	win, box, label objc.ID
	buttons         []objc.ID
	text            string
	alpha           float64
	frame           nsRect
	shown           bool
	centered        bool // one centred line: buttons, the caption
}

const (
	panelPadX = 14
	panelPadY = 11
	panelFont = 17
)

func color(white, alpha float64) objc.ID {
	return sendTwoFloats(cls("NSColor"), sel("colorWithWhite:alpha:"), white, alpha)
}

// newPanel makes a hidden panel. A card is a rounded black box with white
// text; a plain panel has no background (the cursor arrow, the badge).
func newPanel(card bool) *panel {
	p := &panel{alpha: 1}
	frame := nsRect{Size: nsSize{10, 10}}
	p.win = sendRect(cls("NSPanel").Send(sel("alloc")), sel("initWithContentRect:styleMask:backing:defer:"), frame, 1<<7 /* nonactivating */, 2, false)
	w := p.win
	w.Send(sel("setReleasedWhenClosed:"), false)
	w.Send(sel("setOpaque:"), false)
	w.Send(sel("setBackgroundColor:"), cls("NSColor").Send(sel("clearColor")))
	w.Send(sel("setHasShadow:"), false)
	w.Send(sel("setLevel:"), 25) // NSStatusWindowLevel: above normal and floating windows
	// All Spaces, stationary, not in the window cycle, over full-screen apps.
	w.Send(sel("setCollectionBehavior:"), uint(1|16|64|256))
	w.Send(sel("setHidesOnDeactivate:"), false)
	w.Send(sel("setIgnoresMouseEvents:"), true)
	w.Send(sel("setBecomesKeyOnlyIfNeeded:"), true)
	// Keep overlays out of screenshots where macOS honours it (best effort,
	// like WDA_EXCLUDEFROMCAPTURE on Windows).
	w.Send(sel("setSharingType:"), uint(0))
	if panelsHidden {
		sendFloat(w, sel("setAlphaValue:"), 0)
	}
	p.box = sendInitFrame(cls("NSView").Send(sel("alloc")), sel("initWithFrame:"), frame)
	p.box.Send(sel("setWantsLayer:"), true)
	if card {
		layer := p.box.Send(sel("layer"))
		layer.Send(sel("setBackgroundColor:"), objc.Send[uintptr](color(0, 1), sel("CGColor")))
		sendFloat(layer, sel("setCornerRadius:"), 16)
		layer.Send(sel("setMasksToBounds:"), true)
		p.label = p.addLabel(p.box, panelFont)
	}
	w.Send(sel("setContentView:"), p.box)
	p.box.Send(sel("release"))
	return p
}

func (p *panel) addLabel(parent objc.ID, size float64) objc.ID {
	l := cls("NSTextField").Send(sel("wrappingLabelWithString:"), nsString(""))
	l.Send(sel("setTextColor:"), cls("NSColor").Send(sel("whiteColor")))
	l.Send(sel("setFont:"), sendTwoFloats(cls("NSFont"), sel("systemFontOfSize:weight:"), size, 0.23 /* medium */))
	l.Send(sel("setSelectable:"), false)
	parent.Send(sel("addSubview:"), l)
	return l
}

// addButton covers r in parent with a transparent button that calls fn,
// and lets the panel take clicks.
func (p *panel) addButton(parent objc.ID, r nsRect, fn func()) {
	b := sendInitFrame(cls("NSButton").Send(sel("alloc")), sel("initWithFrame:"), r)
	b.Send(sel("setTransparent:"), true)
	b.Send(sel("setTarget:"), panelTarget)
	b.Send(sel("setAction:"), sel("clicked:"))
	parent.Send(sel("addSubview:"), b)
	b.Send(sel("release"))
	clickHandlers[b] = fn
	p.buttons = append(p.buttons, b)
	p.win.Send(sel("setIgnoresMouseEvents:"), false)
}

func (p *panel) clearButtons() {
	for _, b := range p.buttons {
		delete(clickHandlers, b)
		b.Send(sel("removeFromSuperview"))
	}
	p.buttons = nil
}

// setText sets the label text; measure and showAt then size the card.
func (p *panel) setText(text string) {
	p.text = text
	if p.label != 0 {
		p.label.Send(sel("setStringValue:"), nsString(text))
		if p.centered {
			p.label.Send(sel("setAlignment:"), 2) // NSTextAlignmentCenter on macOS
		}
	}
}

// measure returns the card size for the text wrapped within width points.
func (p *panel) measure(width float64) (float64, float64) {
	return measureLabel(p.label, width)
}

func measureLabel(label objc.ID, width float64) (float64, float64) {
	inner := max(width-2*panelPadX, 1)
	s := sendCellSize(label.Send(sel("cell")), sel("cellSizeForBounds:"), nsRect{Size: nsSize{inner, 1e6}})
	return min(width, s.W+2*panelPadX+1), s.H + 2*panelPadY
}

// showAt places the panel at r in AppKit screen coordinates.
func (p *panel) showAt(r nsRect) bool {
	if p.win == 0 {
		return false
	}
	if p.frame != r || !p.shown {
		sendSetFrame(p.win, sel("setFrame:display:"), r, true)
		if p.label != 0 && p.centered {
			_, th := measureLabel(p.label, 1e4)
			th -= 2 * panelPadY
			sendSetRect(p.label, sel("setFrame:"), nsRect{nsPoint{0, (r.Size.H - th) / 2}, nsSize{r.Size.W, th}})
		} else if p.label != 0 {
			sendSetRect(p.label, sel("setFrame:"), nsRect{nsPoint{panelPadX, panelPadY}, nsSize{max(r.Size.W-2*panelPadX, 1), max(r.Size.H-2*panelPadY, 1)}})
		}
		if len(p.buttons) == 1 {
			// A single button covers the whole panel.
			sendSetRect(p.buttons[0], sel("setFrame:"), nsRect{Size: r.Size})
		}
		p.frame = r
	}
	if !p.shown {
		p.win.Send(sel("orderFrontRegardless"))
		p.shown = true
	}
	return true
}

func (p *panel) opacity(alpha float64) {
	if p.alpha != alpha {
		p.alpha = alpha
		if !panelsHidden {
			sendFloat(p.win, sel("setAlphaValue:"), alpha)
		}
	}
}

func (p *panel) hide() {
	if p.shown {
		p.win.Send(sel("orderOut:"), objc.ID(0))
		p.shown = false
	}
}

func (p *panel) destroy() {
	if p.win == 0 {
		return
	}
	p.hide()
	p.clearButtons()
	p.win.Send(sel("close"))
	p.win.Send(sel("release"))
	p.win = 0
}

// imagePanel shows img at size×size points; img is drawn at twice that
// for Retina.
func imagePanel(img image.Image, size float64) *panel {
	p := newPanel(false)
	var buf bytes.Buffer
	if png.Encode(&buf, img) != nil {
		return p
	}
	data := buf.Bytes()
	nsData := cls("NSData").Send(sel("dataWithBytes:length:"), unsafe.Pointer(&data[0]), uint(len(data)))
	runtime.KeepAlive(data)
	nsImage := cls("NSImage").Send(sel("alloc")).Send(sel("initWithData:"), nsData)
	sendSize(nsImage, sel("setSize:"), nsSize{size, size})
	// Start at the box's own size: the autoresizing mask then keeps the
	// view exactly as large as the panel (a size×size view in the 10×10 box
	// grew to size+22, showing only the image's lower left part).
	view := sendInitFrame(cls("NSImageView").Send(sel("alloc")), sel("initWithFrame:"), sendGetRect(p.box, sel("bounds")))
	view.Send(sel("setImage:"), nsImage)
	view.Send(sel("setImageScaling:"), uint(3)) // proportionally up or down
	view.Send(sel("setAutoresizingMask:"), uint(2|16))
	nsImage.Send(sel("release"))
	p.box.Send(sel("addSubview:"), view)
	view.Send(sel("release"))
	return p
}

// workArea is the main screen's visible frame (no menu bar or Dock), in
// AppKit coordinates: origin bottom left.
func workArea() nsRect {
	return sendGetRect(cls("NSScreen").Send(sel("mainScreen")), sel("visibleFrame"))
}

// fromCG converts CoreGraphics global points (origin top left of the
// primary display, as overlay.Event.Physical returns) to AppKit's.
func fromCG(x, y float64) nsPoint {
	primary := cls("NSScreen").Send(sel("screens")).Send(sel("firstObject"))
	h := sendGetRect(primary, sel("frame")).Size.H
	return nsPoint{x, h - y}
}

func mouseLocation() nsPoint { return sendGetPoint(cls("NSEvent"), sel("mouseLocation")) }

func objcCGColor(c objc.ID) uintptr { return objc.Send[uintptr](c, sel("CGColor")) }
