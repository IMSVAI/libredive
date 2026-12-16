package escwatch

import (
	"testing"
	"time"
)

func TestDetector(t *testing.T) {
	var d detector
	t0 := time.Unix(100, 0)
	if d.key(true, t0) || !d.key(true, t0.Add(300*time.Millisecond)) {
		t.Fatal("double esc missed")
	}
	if d.key(true, t0.Add(400*time.Millisecond)) {
		t.Fatal("third press must start over")
	}
	if d.key(true, t0.Add(2*time.Second)) {
		t.Fatal("slow presses fired")
	}
	d.key(true, t0.Add(3*time.Second))
	d.key(false, t0.Add(3100*time.Millisecond))
	if d.key(true, t0.Add(3200*time.Millisecond)) {
		t.Fatal("another key between presses must break the run")
	}
}
