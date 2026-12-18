package app

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

// TestDragIconClass checks the drag source class AppKit will call, without
// showing a window.
func TestDragIconClass(t *testing.T) {
	if err := registerDragIcon(); err != nil {
		t.Fatal(err)
	}
	c := objc.GetClass("LibrediveDragIcon")
	if c == 0 {
		t.Fatal("class not registered")
	}
	for _, name := range []string{"mouseDown:", "draggingSession:sourceOperationMaskForDraggingContext:", "acceptsFirstMouse:"} {
		if !objc.Send[bool](objc.ID(c), sel("instancesRespondToSelector:"), sel(name)) {
			t.Fatal("missing", name)
		}
	}
	if !objc.Send[bool](objc.ID(c), sel("conformsToProtocol:"), objc.GetProtocol("NSDraggingSource")) {
		t.Fatal("not an NSDraggingSource")
	}
}
