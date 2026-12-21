package macdesk

import (
	"fmt"
	"testing"

	"github.com/ebitengine/purego/objc"
	"golang.org/x/sys/unix"
)

func TestFrontmost(t *testing.T) {
	app, err := Frontmost()
	if err != nil {
		t.Skip(err) // no window server session
	}
	if app.PID <= 0 {
		t.Fatal(app)
	}
	t.Logf("frontmost %+v", app)
	if Activate(-1) || Activate(int32(1<<30)) {
		t.Fatal("activated a missing app")
	}
}

// On macOS 14+ the cooperative selectors must exist, or Activate would fall
// back to the call macOS ignores. Nothing is activated here.
func TestCooperativeActivation(t *testing.T) {
	if loadAppKit() != nil {
		t.Skip("AppKit unavailable")
	}
	version, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		t.Fatal(err)
	}
	var major int
	fmt.Sscanf(version, "%d", &major)
	self := objc.ID(objc.GetClass("NSRunningApplication")).Send(sel("currentApplication"))
	if got := cooperative(self); got != (major >= 14) {
		t.Fatalf("macOS %s: cooperative = %v", version, got)
	}
	if major >= 14 && !objc.Send[bool](objc.ID(objc.GetClass("NSApplication")), sel("instancesRespondToSelector:"), sel("yieldActivationToApplication:")) {
		t.Fatalf("macOS %s lacks yieldActivationToApplication:", version)
	}
	if Activate(0) || Activate(-1) {
		t.Fatal("activated an invalid pid")
	}
}
