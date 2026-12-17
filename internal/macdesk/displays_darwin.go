package macdesk

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
)

// Display selection. The MCP process works on one display at a time, the
// main one unless screenshot picked another; the choice lasts for the
// process. Displays are numbered main first, then in CoreGraphics order.

var (
	displaysOnce           sync.Once
	cgGetActiveDisplayList func(max uint32, ids *uint32, count *uint32) int32
	cgDisplayIsMain        func(id uint32) bool

	// selected is the chosen CGDirectDisplayID; 0 means the main display.
	selected atomic.Uint32
	// lost is set when the chosen display disappeared and the main display
	// took its place; the next tool reply reports it.
	lost atomic.Pointer[string]
)

func loadDisplays() error {
	if err := load(); err != nil {
		return err
	}
	displaysOnce.Do(func() {
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		purego.RegisterLibFunc(&cgGetActiveDisplayList, cg, "CGGetActiveDisplayList")
		purego.RegisterLibFunc(&cgDisplayIsMain, cg, "CGDisplayIsMain")
	})
	if cgGetActiveDisplayList == nil {
		return errors.New("cannot list displays")
	}
	return nil
}

// activeDisplays returns display IDs, the main display first.
func activeDisplays() ([]uint32, error) {
	if err := loadDisplays(); err != nil {
		return nil, err
	}
	var ids [16]uint32
	var n uint32
	if cgGetActiveDisplayList(uint32(len(ids)), &ids[0], &n) != 0 || n == 0 {
		return nil, errors.New("this session has no screen")
	}
	out := make([]uint32, 0, n)
	for _, id := range ids[:n] {
		if cgDisplayIsMain(id) {
			out = append([]uint32{id}, out...)
		} else {
			out = append(out, id)
		}
	}
	return out, nil
}

func displayByID(id uint32) (display, error) {
	d := display{id: id, bounds: cgDisplayBounds(id)}
	if mode := cgDisplayCopyDisplayMode(id); mode != 0 {
		d.pw, d.ph = int(cgDisplayModeGetPixelWidth(mode)), int(cgDisplayModeGetPixelHeight(mode))
		cgDisplayModeRelease(mode)
	}
	if d.pw <= 0 || d.ph <= 0 {
		d.pw, d.ph = int(d.bounds.Size.Width+0.5), int(d.bounds.Size.Height+0.5)
	}
	if d.pw <= 0 || d.ph <= 0 || d.bounds.Size.Width <= 0 || d.bounds.Size.Height <= 0 {
		return d, errors.New("this session has no screen")
	}
	return d, nil
}

// currentDisplay is the selected display, or the main display. A selected
// display that is gone (unplugged, mirrored) falls back to the main one.
func currentDisplay() (display, error) {
	if err := load(); err != nil {
		return display{}, err
	}
	if id := selected.Load(); id != 0 {
		if ids, err := activeDisplays(); err == nil {
			for i, have := range ids {
				if have == id {
					d, err := displayByID(id)
					d.index = i
					return d, err
				}
			}
		}
		if selected.CompareAndSwap(id, 0) {
			note := "The selected display is no longer connected; using the main display (display 0) instead. Take a new screenshot before pointing."
			lost.Store(&note)
		}
	}
	return mainDisplay()
}

// DisplayNotice returns, once, the message that the selected display was
// lost and the main display took its place.
func DisplayNotice() string {
	if p := lost.Swap(nil); p != nil {
		return *p
	}
	return ""
}

// SelectDisplay chooses display index (0 is the main display) for every
// later call in this process.
func SelectDisplay(index int) error {
	ids, err := activeDisplays()
	if err != nil {
		return err
	}
	if index < 0 || index >= len(ids) {
		return fmt.Errorf("display %d does not exist; this Mac has %d (0 to %d)", index, len(ids), len(ids)-1)
	}
	if index == 0 {
		selected.Store(0)
	} else {
		selected.Store(ids[index])
	}
	lost.Store(nil)
	return nil
}

// SelectedID is the CGDirectDisplayID in use, for overlay events.
func SelectedID() uint32 {
	d, err := currentDisplay()
	if err != nil {
		return 0
	}
	return d.id
}

// DisplaySummary describes the displays and which one is in use.
func DisplaySummary() string {
	ids, err := activeDisplays()
	if err != nil || len(ids) < 2 {
		return ""
	}
	cur, _ := currentDisplay()
	var parts []string
	for i, id := range ids {
		d, err := displayByID(id)
		if err != nil {
			continue
		}
		s := fmt.Sprintf("%d: %dx%d", i, int(d.bounds.Size.Width), int(d.bounds.Size.Height))
		if i == 0 {
			s += " main"
		}
		if id == cur.id {
			s += " (in use)"
		}
		parts = append(parts, s)
	}
	return "Displays " + strings.Join(parts, ", ") + ". Pass display to screenshot to switch."
}
