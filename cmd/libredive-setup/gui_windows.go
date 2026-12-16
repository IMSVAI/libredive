//go:build windows

package main

// The plain setup wizard, for a PC without WebView2 (the usual screen is
// setup.html in setup_windows.go), drawn with Win32 calls (no cgo, no
// resources): a fixed window with five pages of standard controls. Controls get the
// Windows 10/11 look from an activation context made at run time with the
// Common Controls 6 manifest, since the program carries no manifest.

import (
	"context"
	"os"

	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/IMSVAI/libredive/cmd/libredive-setup/internal/i18n"
	"golang.org/x/sys/windows"
)

func init() {
	// Windows sends a window's messages to the thread that made it.
	runtime.LockOSThread()
}

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	gdi32    = windows.NewLazySystemDLL("gdi32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	comctl32 = windows.NewLazySystemDLL("comctl32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")

	procRegisterClassExW      = user32.NewProc("RegisterClassExW")
	procCreateWindowExW       = user32.NewProc("CreateWindowExW")
	procDefWindowProcW        = user32.NewProc("DefWindowProcW")
	procDestroyWindow         = user32.NewProc("DestroyWindow")
	procGetMessageW           = user32.NewProc("GetMessageW")
	procTranslateMessage      = user32.NewProc("TranslateMessage")
	procDispatchMessageW      = user32.NewProc("DispatchMessageW")
	procIsDialogMessageW      = user32.NewProc("IsDialogMessageW")
	procPostQuitMessage       = user32.NewProc("PostQuitMessage")
	procSendMessageW          = user32.NewProc("SendMessageW")
	procPostMessageW          = user32.NewProc("PostMessageW")
	procShowWindow            = user32.NewProc("ShowWindow")
	procEnableWindow          = user32.NewProc("EnableWindow")
	procSetWindowTextW        = user32.NewProc("SetWindowTextW")
	procGetWindowTextW        = user32.NewProc("GetWindowTextW")
	procGetWindowTextLengthW  = user32.NewProc("GetWindowTextLengthW")
	procLoadCursorW           = user32.NewProc("LoadCursorW")
	procGetSystemMetrics      = user32.NewProc("GetSystemMetrics")
	procSystemParametersInfoW = user32.NewProc("SystemParametersInfoW")
	procMessageBoxW           = user32.NewProc("MessageBoxW")
	procAdjustWindowRectEx    = user32.NewProc("AdjustWindowRectEx")
	procSetProcessDPIAware    = user32.NewProc("SetProcessDPIAware")
	procGetDpiForSystem       = user32.NewProc("GetDpiForSystem")
	procSetFocus              = user32.NewProc("SetFocus")
	procMoveWindow            = user32.NewProc("MoveWindow")
	procCreateIconFromResEx   = user32.NewProc("CreateIconFromResourceEx")
	procCreateFontIndirectW   = gdi32.NewProc("CreateFontIndirectW")
	procGetStockObject        = gdi32.NewProc("GetStockObject")
	procSetBkMode             = gdi32.NewProc("SetBkMode")
	procCreateActCtxW         = kernel32.NewProc("CreateActCtxW")
	procActivateActCtx        = kernel32.NewProc("ActivateActCtx")
	procInitCommonControlsEx  = comctl32.NewProc("InitCommonControlsEx")
	procSHBrowseForFolderW    = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW  = shell32.NewProc("SHGetPathFromIDListW")
	procCoInitializeEx        = ole32.NewProc("CoInitializeEx")
	procCoTaskMemFree         = ole32.NewProc("CoTaskMemFree")
)

const (
	wsOverlapped     = 0x00000000
	wsCaption        = 0x00C00000
	wsSysMenu        = 0x00080000
	wsMinimizeBox    = 0x00020000
	wsChild          = 0x40000000
	wsVisible        = 0x10000000
	wsTabStop        = 0x00010000
	wsExControl      = 0x00010000
	wsExClientEdge   = 0x00000200
	esAutoHScroll    = 0x0080
	bsPushButton     = 0x0000
	bsDefPushButton  = 0x0001
	bsAutoCheckBox   = 0x0003
	bmGetCheck       = 0x00F0
	bmSetCheck       = 0x00F1
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmSetFont        = 0x0030
	wmSetIcon        = 0x0080
	wmCommand        = 0x0111
	wmCtlColorStatic = 0x0138
	wmCtlColorBtn    = 0x0135
	wmApp            = 0x8000
	wmProgress       = wmApp + 1
	wmFinished       = wmApp + 2
	pbmSetPos        = 0x0402
	pbmSetRange32    = 0x0406
	swHide           = 0
	swShow           = 5
	idcArrow         = 32512
	colorWindow      = 5
	wsVScroll        = 0x00200000
	cbsDropDownList  = 0x0003
	cbAddString      = 0x0143
	cbGetCurSel      = 0x0147
	cbSetCurSel      = 0x014E
	cbResetContent   = 0x014B
	cbnSelChange     = 1
	whiteBrush       = 0
	transparent      = 1
	mbOK             = 0x00000000
	mbYesNo          = 0x00000004
	mbIconError      = 0x00000010
	mbIconQuestion   = 0x00000020
	mbIconInfo       = 0x00000040
	idYes            = 6
	smCXScreen       = 0
	smCYScreen       = 1
	spiNonClientMet  = 0x0029
)

// Control ids.
const (
	idBack = 100 + iota
	idNext
	idCancel
	idShortcut
	idOpen
	idDesktop
	idLanguage
)

type logFont struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut, CharSet          byte
	OutPrecision, ClipPrecision, Quality, Pitch    byte
	FaceName                                       [32]uint16
}

type nonClientMetrics struct {
	Size                                   uint32
	BorderWidth, ScrollWidth, ScrollHeight int32
	CaptionWidth, CaptionHeight            int32
	CaptionFont                            logFont
	SmCaptionWidth, SmCaptionHeight        int32
	SmCaptionFont                          logFont
	MenuWidth, MenuHeight                  int32
	MenuFont, StatusFont, MessageFont      logFont
	PaddedBorderWidth                      int32
}

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   windows.Handle
	Icon       windows.Handle
	Cursor     windows.Handle
	Background windows.Handle
	MenuName   *uint16
	ClassName  *uint16
	IconSm     windows.Handle
}

type msg struct {
	Hwnd    windows.HWND
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	Private uint32
}

type rect struct{ Left, Top, Right, Bottom int32 }

type actCtx struct {
	Size                  uint32
	Flags                 uint32
	Source                *uint16
	ProcessorArchitecture uint16
	LangID                uint16
	AssemblyDirectory     *uint16
	ResourceName          *uint16
	ApplicationName       *uint16
	Module                windows.Handle
}

type browseInfo struct {
	Owner       windows.HWND
	Root        uintptr
	DisplayName *uint16
	Title       *uint16
	Flags       uint32
	Callback    uintptr
	LParam      uintptr
	Image       int32
}

const commonControlsManifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
</assembly>`

// modernControls turns on the current look for the controls made after it.
func modernControls() {
	file, err := os.CreateTemp("", "libredive-setup-*.manifest")
	if err != nil {
		return
	}
	path := file.Name()
	_, _ = file.WriteString(commonControlsManifest)
	file.Close()
	defer os.Remove(path)
	source, _ := windows.UTF16PtrFromString(path)
	context := actCtx{Source: source}
	context.Size = uint32(unsafe.Sizeof(context))
	handle, _, _ := procCreateActCtxW.Call(uintptr(unsafe.Pointer(&context)))
	if handle == 0 || handle == ^uintptr(0) {
		return
	}
	var cookie uintptr
	_, _, _ = procActivateActCtx.Call(handle, uintptr(unsafe.Pointer(&cookie)))
	controls := struct{ Size, Classes uint32 }{8, 0x00000020 | 0x00004000} // ICC_PROGRESS_CLASS | ICC_STANDARD_CLASSES
	_, _, _ = procInitCommonControlsEx.Call(uintptr(unsafe.Pointer(&controls)))
}

func wide(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n"))
	return p
}

// shown is the language of the message boxes and the plain wizard.
var shown language

func messageBox(owner windows.HWND, text string, flags uintptr) uintptr {
	answer, _, _ := procMessageBoxW.Call(uintptr(owner), uintptr(unsafe.Pointer(wide(text))), uintptr(unsafe.Pointer(wide(shown.tr(wizardTitle)))), flags)
	return answer
}

// gui is the wizard's window and its controls.
type gui struct {
	store        modelStore
	models       []modelChoice
	stopModel    context.CancelFunc
	modelWarning string
	in           *installer
	w            *wizard
	hwnd         windows.HWND
	dpi          int32
	font         uintptr
	title        uintptr
	brush        uintptr
	pages        map[wizardPage][]windows.HWND
	ctl          map[string]windows.HWND
	mu           sync.Mutex
	pct          int
	status       string
	done         bool
	// keys are the controls whose text is a message, to write it again in
	// another language.
	keys map[windows.HWND]string
}

var current *gui

func (g *gui) px(v int32) int32 { return v * g.dpi / 96 }

func (g *gui) control(class, text string, style uint32, exStyle uint32, x, y, w, h int32, id int, page wizardPage, name string, font uintptr) windows.HWND {
	c, _ := windows.UTF16PtrFromString(class)
	hwnd, _, _ := procCreateWindowExW.Call(uintptr(exStyle), uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(wide(text))),
		uintptr(wsChild|style), uintptr(g.px(x)), uintptr(g.px(y)), uintptr(g.px(w)), uintptr(g.px(h)),
		uintptr(g.hwnd), uintptr(id), 0, 0)
	h_ := windows.HWND(hwnd)
	_, _, _ = procSendMessageW.Call(hwnd, wmSetFont, font, 1)
	if page >= 0 {
		g.pages[page] = append(g.pages[page], h_)
	}
	if text != "" && name != "dir" {
		g.keys[h_] = text
	}
	if name != "" {
		g.ctl[name] = h_
	}
	return h_
}

// noPage marks the buttons, which every page has.
const noPage wizardPage = -1

func (g *gui) build() {
	const left, width = 24, 512
	for _, page := range []wizardPage{pageWelcome, pageOptions, pageProgress, pageDone, pageFirewall} {
		g.control("STATIC", "", 0, 0, left, 18, width, 34, 0, page, "", g.title)
	}
	// Each page's first control is its title; the rest follow.
	g.ctl["title0"], g.ctl["title1"], g.ctl["title2"], g.ctl["title3"] = g.pages[pageWelcome][0], g.pages[pageOptions][0], g.pages[pageProgress][0], g.pages[pageDone][0]

	g.control("STATIC", g.w.dir, 0, 0, left, 88, width, 64, 0, pageOptions, "dir", g.font)
	g.control("STATIC", "", 0, 0, left, 70, width, 230, 0, pageFirewall, "firewall", g.font)
	g.control("STATIC", "", 0, 0, left, 64, width, 220, 0, pageWelcome, "welcomeText", g.font)
	g.control("STATIC", languageLabel, 0, 0, left, 296, 130, 20, 0, pageWelcome, "", g.font)
	g.control("COMBOBOX", "", wsTabStop|wsVScroll|cbsDropDownList, 0, left+136, 292, 220, 200, idLanguage, pageWelcome, "language", g.font)

	g.control("STATIC", dirLabel, 0, 0, left, 66, width, 20, 0, pageOptions, "", g.font)
	g.control("BUTTON", shortcutLabel, wsTabStop|bsAutoCheckBox, 0, left, 210, width, 24, idShortcut, pageOptions, "shortcut", g.font)
	g.control("BUTTON", desktopLabel, wsTabStop|bsAutoCheckBox, 0, left, 240, width, 24, idDesktop, pageOptions, "desktop", g.font)

	g.control("STATIC", "Whisper voice model (optional)", 0, 0, left, 272, width, 20, 0, pageOptions, "modelLabel", g.font)
	g.control("COMBOBOX", "", wsTabStop|wsVScroll|cbsDropDownList, 0, left, 296, width, 230, 0, pageOptions, "model", g.font)
	g.control("STATIC", "", 0, 0, left, 80, width, 22, 0, pageProgress, "status", g.font)
	g.control("msctls_progress32", "", 0, 0, left, 110, width, 22, 0, pageProgress, "bar", g.font)

	g.control("STATIC", "", 0, 0, left, 64, width, 250, 0, pageDone, "doneText", g.font)
	g.control("BUTTON", openLabel, wsTabStop|bsAutoCheckBox, 0, left, 320, width, 24, idOpen, pageDone, "open", g.font)

	g.control("BUTTON", backLabel, wsVisible|wsTabStop|bsPushButton, 0, 224, 356, 100, 30, idBack, noPage, "back", g.font)
	g.control("BUTTON", nextLabel, wsVisible|wsTabStop|bsDefPushButton, 0, 330, 356, 100, 30, idNext, noPage, "next", g.font)
	g.control("BUTTON", cancelLabel, wsVisible|wsTabStop|bsPushButton, 0, 436, 356, 100, 30, idCancel, noPage, "cancel", g.font)

	g.check("shortcut", g.w.shortcut)
	g.check("desktop", g.w.desktop)
	g.check("open", g.w.open)
	_, _, _ = procSendMessageW.Call(uintptr(g.ctl["bar"]), pbmSetRange32, 0, 100)
}

// translate writes every control in the wizard's language.
func (g *gui) translate() {
	shown = g.w.language
	for control, english := range g.keys {
		setText(control, g.w.tr(english))
	}
	setText(g.pages[pageFirewall][0], g.w.tr(firewallTitle))
	setText(g.ctl["firewall"], g.w.tr(firewallNote))
	setText(g.ctl["dir"], g.w.dir)
	setText(g.hwnd, g.w.tr(wizardTitle))
	setText(g.ctl["title0"], g.w.welcomeTitle())
	setText(g.ctl["title1"], g.w.tr(optionsTitle))
	setText(g.ctl["title2"], g.w.tr(progressTitle))
	setText(g.ctl["welcomeText"], g.w.welcomeText())

	choices := uintptr(g.ctl["language"])
	_, _, _ = procSendMessageW.Call(choices, cbResetContent, 0, 0)
	_, _, _ = procSendMessageW.Call(choices, cbAddString, 0, uintptr(unsafe.Pointer(wide(g.w.tr(systemLanguage)))))
	selected := 0
	for i, item := range i18n.Languages() {
		_, _, _ = procSendMessageW.Call(choices, cbAddString, 0, uintptr(unsafe.Pointer(wide(item.Name))))
		if item.Tag == g.w.chosen {
			selected = i + 1
		}
	}
	_, _, _ = procSendMessageW.Call(choices, cbSetCurSel, uintptr(selected), 0)
}

func (g *gui) pickLanguage() {
	index, _, _ := procSendMessageW.Call(uintptr(g.ctl["language"]), cbGetCurSel, 0, 0)
	languages := i18n.Languages()
	chosen := ""
	if at := int(int32(index)); at >= 1 && at <= len(languages) {
		chosen = languages[at-1].Tag
	}
	g.w.chosen = chosen
	_ = g.in.sys.saveLanguage(chosen)
	g.translate()
	setText(g.ctl["next"], g.w.tr(nextLabel))
}

func (g *gui) check(name string, on bool) {
	value := uintptr(0)
	if on {
		value = 1
	}
	_, _, _ = procSendMessageW.Call(uintptr(g.ctl[name]), bmSetCheck, value, 0)
}

func (g *gui) checked(name string) bool {
	state, _, _ := procSendMessageW.Call(uintptr(g.ctl[name]), bmGetCheck, 0, 0)
	return state == 1
}

func setText(hwnd windows.HWND, text string) {
	_, _, _ = procSetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(wide(text))))
}

func getText(hwnd windows.HWND) string {
	n, _, _ := procGetWindowTextLengthW.Call(uintptr(hwnd))
	buf := make([]uint16, n+1)
	_, _, _ = procGetWindowTextW.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&buf[0])), n+1)
	return windows.UTF16ToString(buf)
}

func enable(hwnd windows.HWND, on bool) {
	value := uintptr(0)
	if on {
		value = 1
	}
	_, _, _ = procEnableWindow.Call(uintptr(hwnd), value)
}

func show(hwnd windows.HWND, on bool) {
	value := uintptr(swHide)
	if on {
		value = swShow
	}
	_, _, _ = procShowWindow.Call(uintptr(hwnd), value)
}

// showPage shows one page and sets the buttons for it.
func (g *gui) showPage(page wizardPage) {
	g.w.page = page
	for p, controls := range g.pages {
		for _, c := range controls {
			show(c, p == page)
		}
	}
	g.translate()
	back, next, cancel := g.ctl["back"], g.ctl["next"], g.ctl["cancel"]
	switch page {
	case pageWelcome:
		enable(back, false)
		setText(next, g.w.tr(nextLabel))
		enable(next, true)
		enable(cancel, true)
	case pageOptions:
		g.models = modelOptions(g.w, g.store.List())
		box := uintptr(g.ctl["model"])
		procSendMessageW.Call(box, cbResetContent, 0, 0)
		selected := 0
		for i, m := range g.models {
			if m.Default {
				selected = i
			}
			procSendMessageW.Call(box, cbAddString, 0, uintptr(unsafe.Pointer(wide(m.Text))))
		}
		procSendMessageW.Call(box, cbSetCurSel, uintptr(selected), 0)
		enable(back, true)
		setText(next, g.w.tr(installLabel))
		enable(next, true)
		enable(cancel, true)
	case pageFirewall:
		enable(back, false)
		enable(next, true)
		enable(cancel, false)
		setText(next, g.w.tr(nextLabel))
	case pageProgress:
		enable(back, false)
		enable(next, false)
		enable(cancel, false)
	case pageDone:
		setText(g.ctl["title3"], g.w.doneTitle())
		setText(g.ctl["doneText"], g.w.doneText(g.in.logDir()))
		show(g.ctl["open"], g.w.err == nil)
		enable(back, false)
		enable(cancel, false)
		show(cancel, false)
		show(back, false)
		if g.w.err != nil {
			setText(next, g.w.tr(closeLabel))
		} else {
			setText(next, g.w.tr(finishLabel))
		}
		// Alone now, the button takes the right-hand place.
		_, _, _ = procMoveWindow.Call(uintptr(next), uintptr(g.px(436)), uintptr(g.px(356)), uintptr(g.px(100)), uintptr(g.px(30)), 1)
		enable(next, true)
		_, _, _ = procSetFocus.Call(uintptr(next))
	}
}

// next is the main button.
func (g *gui) next() {
	switch g.w.page {
	case pageWelcome:
		g.showPage(pageOptions)
	case pageOptions:
		g.w.shortcut, g.w.desktop = g.checked("shortcut"), g.checked("desktop")
		g.start()
	case pageFirewall:
		g.in.startFirewall()
		g.showPage(pageDone)
	case pageDone:
		g.in.stopFirewall()
		if g.w.err == nil && g.checked("open") {
			_ = g.in.openPage()
		}
		_, _, _ = procDestroyWindow.Call(uintptr(g.hwnd))
	}
}

func (g *gui) start() {
	g.showPage(pageProgress)
	g.in.step = func(percent int, text string) {
		g.mu.Lock()
		g.pct, g.status = percent, text
		g.mu.Unlock()
		_, _, _ = procPostMessageW.Call(uintptr(g.hwnd), wmProgress, 0, 0)
	}
	index, _, _ := procSendMessageW.Call(uintptr(g.ctl["model"]), cbGetCurSel, 0, 0)
	id := ""
	if index < uintptr(len(g.models)) {
		id = g.models[index].ID
	}
	opts := g.w.installOptions()
	go func() {
		err := g.in.install(opts, []string{"--gui"})
		warning := ""
		if err == nil && id != "" {
			ctx, cancel := context.WithCancel(context.Background())
			g.mu.Lock()
			g.stopModel = cancel
			g.mu.Unlock()
			warning = downloadModel(ctx, g.store, id, g.in.step)
			cancel()
		}
		g.mu.Lock()
		g.stopModel, g.modelWarning = nil, warning
		g.w.err, g.w.result, g.done = err, g.in.result, true
		g.mu.Unlock()
		_, _, _ = procPostMessageW.Call(uintptr(g.hwnd), wmFinished, 0, 0)
	}()
}

func windowProc(hwnd, message, wParam, lParam uintptr) uintptr {
	g := current
	switch message {
	case wmCommand:
		if g != nil && int(wParam&0xFFFF) == idLanguage && wParam>>16 == cbnSelChange {
			g.pickLanguage()
			return 0
		}
		if g == nil || wParam>>16 != 0 { // BN_CLICKED is 0
			break
		}
		switch int(wParam & 0xFFFF) {
		case 1, idNext: // 1 is IDOK: Enter
			if g.w.page == pageProgress {
				break
			}
			g.next()
		case idBack:
			if g.w.page == pageOptions {
				g.showPage(pageWelcome)
			}
		case 2, idCancel: // 2 is IDCANCEL: Esc
			g.mu.Lock()
			if g.stopModel != nil {
				g.stopModel()
			}
			g.mu.Unlock()
			if g.w.page != pageProgress {
				_, _, _ = procDestroyWindow.Call(hwnd)
			}
		}
		return 0
	case wmProgress:
		g.mu.Lock()
		pct, status := g.pct, g.status
		active := g.stopModel != nil
		g.mu.Unlock()
		if active {
			enable(g.ctl["cancel"], true)
			setText(g.ctl["cancel"], g.w.tr("Skip download"))
		}
		setText(g.ctl["status"], g.w.text(status))
		_, _, _ = procSendMessageW.Call(uintptr(g.ctl["bar"]), pbmSetPos, uintptr(pct), 0)
		return 0
	case wmFinished:
		g.mu.Lock()
		warning := g.modelWarning
		g.mu.Unlock()
		if warning != "" {
			messageBox(g.hwnd, g.w.text(warning), mbOK|mbIconInfo)
		}
		if g.w.err == nil {
			g.showPage(pageFirewall)
			return 0
		}
		g.showPage(pageDone)
		return 0
	case wmCtlColorStatic, wmCtlColorBtn:
		_, _, _ = procSetBkMode.Call(wParam, transparent)
		return g.brush
	case wmClose:
		if g != nil && g.w.page == pageProgress {
			return 0 // not while installing
		}
		_, _, _ = procDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		_, _, _ = procPostQuitMessage.Call(0)
		return 0
	}
	result, _, _ := procDefWindowProcW.Call(hwnd, message, wParam, lParam)
	return result
}

// messageFont is the system's dialog font (Segoe UI on English Windows;
// other languages' own, which also draw their folder and user names), and a
// larger bold one for titles.
func messageFont() (uintptr, uintptr) {
	var metrics nonClientMetrics
	metrics.Size = uint32(unsafe.Sizeof(metrics))
	if ok, _, _ := procSystemParametersInfoW.Call(spiNonClientMet, uintptr(metrics.Size), uintptr(unsafe.Pointer(&metrics)), 0); ok == 0 {
		face, _ := windows.UTF16FromString("Segoe UI")
		metrics.MessageFont = logFont{Height: -12, Weight: 400, CharSet: 1} // DEFAULT_CHARSET
		copy(metrics.MessageFont.FaceName[:], face)
	}
	body, _, _ := procCreateFontIndirectW.Call(uintptr(unsafe.Pointer(&metrics.MessageFont)))
	heading := metrics.MessageFont
	heading.Height = heading.Height * 3 / 2
	heading.Weight = 600
	title, _, _ := procCreateFontIndirectW.Call(uintptr(unsafe.Pointer(&heading)))
	return body, title
}

// runGUI is the setup wizard, or for the kept copy the remove dialog.
func runGUI(in *installer, opts options) int {
	_, _, _ = procSetProcessDPIAware.Call()
	modernControls()
	_, _, _ = procCoInitializeEx.Call(0, 0x2) // COINIT_APARTMENTTHREADED, for the folder dialog
	shown = newLanguage(in.sys, opts)
	if opts.uninstall || in.isRemover() {
		return removeGUI(in, opts)
	}
	if err := in.sys.check(); err != nil {
		messageBox(0, shown.text(err.Error()), mbOK|mbIconError)
		return 1
	}
	if !opts.native && webViewAvailable() {
		return runSetupView(in, opts)
	}
	return runPlainWizard(in, opts)
}

func systemDPI() int32 {
	if procGetDpiForSystem.Find() == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi != 0 {
			return int32(dpi)
		}
	}
	return 96
}

func runPlainWizard(in *installer, opts options) int {
	g := &gui{store: voiceStore(in), in: in, w: newWizard(in, opts), dpi: systemDPI(), pages: map[wizardPage][]windows.HWND{}, ctl: map[string]windows.HWND{}, keys: map[windows.HWND]string{}}
	g.font, g.title = messageFont()
	g.brush, _, _ = procGetStockObject.Call(whiteBrush)
	current = g

	var instance windows.Handle
	_ = windows.GetModuleHandleEx(0, nil, &instance)
	className, _ := windows.UTF16PtrFromString("librediveSetup")
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	class := wndClassEx{
		WndProc:    syscall.NewCallback(windowProc),
		Instance:   instance,
		Cursor:     windows.Handle(cursor),
		Background: windows.Handle(colorWindow + 1),
		ClassName:  className,
	}
	class.Size = uint32(unsafe.Sizeof(class))
	if atom, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		messageBox(0, shown.tr(windowFailed, "error", err.Error()), mbOK|mbIconError)
		return 1
	}
	style := uint32(wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox)
	frame := rect{Right: g.px(560), Bottom: g.px(404)}
	_, _, _ = procAdjustWindowRectEx.Call(uintptr(unsafe.Pointer(&frame)), uintptr(style), 0, wsExControl)
	width, height := frame.Right-frame.Left, frame.Bottom-frame.Top
	screenW, _, _ := procGetSystemMetrics.Call(smCXScreen)
	screenH, _, _ := procGetSystemMetrics.Call(smCYScreen)
	x, y := (int32(screenW)-width)/2, (int32(screenH)-height)/2
	hwnd, _, err := procCreateWindowExW.Call(wsExControl, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(wide(g.w.tr(wizardTitle)))),
		uintptr(style), uintptr(x), uintptr(y), uintptr(width), uintptr(height), 0, 0, uintptr(instance), 0)
	if hwnd == 0 {
		messageBox(0, shown.tr(windowFailed, "error", err.Error()), mbOK|mbIconError)
		return 1
	}
	g.hwnd = windows.HWND(hwnd)
	setWindowIcon(g.in, g.hwnd, g.dpi)
	g.build()
	g.showPage(pageWelcome)
	_, _, _ = procShowWindow.Call(hwnd, swShow)
	var m msg
	for {
		got, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if got == 0 || got == ^uintptr(0) {
			break
		}
		if handled, _, _ := procIsDialogMessageW.Call(hwnd, uintptr(unsafe.Pointer(&m))); handled != 0 {
			continue
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if g.done && g.w.err != nil {
		return 1
	}
	return 0
}

// setWindowIcon gives a window libredive's icon, from the PNG the installer
// carries (Windows reads PNG icon images since Vista).
func setWindowIcon(in *installer, hwnd windows.HWND, dpi int32) {
	data, err := in.file("icon.png")
	if err != nil || len(data) == 0 {
		return
	}
	if small, err := scaledPNG(data, 256); err == nil {
		data = small
	}
	for _, size := range []struct {
		which uintptr
		px    int32
	}{{0, 16}, {1, 32}} { // ICON_SMALL, ICON_BIG
		icon, _, _ := procCreateIconFromResEx.Call(uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)), 1, 0x00030000, uintptr(size.px*dpi/96), uintptr(size.px*dpi/96), 0)
		if icon != 0 {
			_, _, _ = procSendMessageW.Call(uintptr(hwnd), wmSetIcon, size.which, icon)
		}
	}
}

// removeGUI asks, removes, and says how it went.
func removeGUI(in *installer, opts options) int {
	if !opts.quiet && messageBox(0, shown.tr(removeQuestion), mbYesNo|mbIconQuestion) != idYes {
		return 0
	}
	if err := in.uninstall(opts, append([]string{"--gui", "--quiet"}, shown.argument()...)); err != nil {
		messageBox(0, shown.tr(removeFailed, "error", shown.text(err.Error())), mbOK|mbIconError)
		return 1
	}
	messageBox(0, shown.tr(removeDone), mbOK|mbIconInfo)
	return 0
}
