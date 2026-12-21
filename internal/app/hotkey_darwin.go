package app

import (
	"errors"
	"fmt"
	"sync"

	"github.com/ebitengine/purego"
)

// Global hot keys through Carbon's RegisterEventHotKey, the macOS
// counterpart of the Windows card's RegisterHotKey: while registered the key
// reaches Libredive whichever app is in front, and no other app gets it. It
// needs no privacy permission. Handlers run on the main thread (the app's
// run loop dispatches Carbon events).

const (
	keyTab    = 48 // kVK_Tab
	keyEscape = 53 // kVK_Escape

	fourCCKeyboard = 'k'<<24 | 'e'<<16 | 'y'<<8 | 'b' // kEventClassKeyboard
	hotKeyPressed  = 5                                // kEventHotKeyPressed
	paramDirect    = '-'<<24 | '-'<<16 | '-'<<8 | '-' // kEventParamDirectObject
	typeHotKeyID   = 'h'<<24 | 'k'<<16 | 'i'<<8 | 'd' // typeEventHotKeyID
	hotKeyOwner    = 'L'<<24 | 'B'<<16 | 'D'<<8 | 'V' // our EventHotKeyID signature
)

var (
	hotOnce sync.Once
	hotErr  error

	registerEventHotKey   func(code, modifiers uint32, id uint64, target uintptr, options uint32, out *uintptr) int32
	unregisterEventHotKey func(ref uintptr) int32
	appEventTarget        func() uintptr
	installEventHandler   func(target, handler uintptr, count uint32, types *[2]uint32, user uintptr, out *uintptr) int32
	getEventParameter     func(event uintptr, name, kind uint32, actual, size, actualSize uintptr, out *uint64) int32

	// eventNotHandledErr (-9874) as the OSStatus the callback returns.
	notHandled = uintptr(uint32(0xFFFFD96E))

	hotMu    sync.Mutex
	hotNext  uint32
	hotFuncs = map[uint32]func(){}
)

func loadHotKeys() error {
	hotOnce.Do(func() {
		carbon, err := purego.Dlopen("/System/Library/Frameworks/Carbon.framework/Carbon", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			hotErr = err
			return
		}
		purego.RegisterLibFunc(&registerEventHotKey, carbon, "RegisterEventHotKey")
		purego.RegisterLibFunc(&unregisterEventHotKey, carbon, "UnregisterEventHotKey")
		purego.RegisterLibFunc(&appEventTarget, carbon, "GetApplicationEventTarget")
		purego.RegisterLibFunc(&installEventHandler, carbon, "InstallEventHandler")
		purego.RegisterLibFunc(&getEventParameter, carbon, "GetEventParameter")
		handler := purego.NewCallback(func(_, event, _ uintptr) uintptr {
			var id uint64 // EventHotKeyID {OSType signature; UInt32 id}
			if getEventParameter(event, paramDirect, typeHotKeyID, 0, 8, 0, &id) != 0 || uint32(id) != hotKeyOwner {
				return notHandled
			}
			hotMu.Lock()
			fn := hotFuncs[uint32(id>>32)]
			hotMu.Unlock()
			if fn == nil {
				return notHandled
			}
			fn()
			return 0
		})
		types := [2]uint32{fourCCKeyboard, hotKeyPressed}
		var ref uintptr
		if status := installEventHandler(appEventTarget(), handler, 1, &types, 0, &ref); status != 0 {
			hotErr = fmt.Errorf("InstallEventHandler: %d", status)
		}
	})
	return hotErr
}

// registerHotKey makes key (no modifiers) call fn until the returned
// function is called. Call both on the main thread.
func registerHotKey(key uint32, fn func()) (func(), error) {
	if err := loadHotKeys(); err != nil {
		return nil, err
	}
	hotMu.Lock()
	hotNext++
	id := hotNext
	hotFuncs[id] = fn
	hotMu.Unlock()
	var ref uintptr
	if status := registerEventHotKey(key, 0, uint64(id)<<32|hotKeyOwner, appEventTarget(), 0, &ref); status != 0 || ref == 0 {
		hotMu.Lock()
		delete(hotFuncs, id)
		hotMu.Unlock()
		return nil, errors.Join(errors.New("hot key taken"), fmt.Errorf("RegisterEventHotKey: %d", status))
	}
	return func() {
		unregisterEventHotKey(ref)
		hotMu.Lock()
		delete(hotFuncs, id)
		hotMu.Unlock()
	}, nil
}
