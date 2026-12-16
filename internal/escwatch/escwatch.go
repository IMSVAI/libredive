// Package escwatch notices the person pressing Esc twice in a row, the
// signal to stop the agent that is controlling the desktop. Start is the
// whole API; the app connects the callback to cancelling turns.
package escwatch

import (
	"sync"
	"time"
)

// Window is the longest gap between the two presses.
const Window = 500 * time.Millisecond

// detector counts consecutive Esc presses; any other key breaks the run.
type detector struct {
	mu   sync.Mutex
	last time.Time
}

// key reports whether this press completes a double Esc.
func (d *detector) key(esc bool, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !esc {
		d.last = time.Time{}
		return false
	}
	if !d.last.IsZero() && now.Sub(d.last) <= Window {
		d.last = time.Time{}
		return true
	}
	d.last = now
	return false
}
