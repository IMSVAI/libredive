package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// A block made outside purego, as WebKit's handlers are: libdispatch wraps
// ours in a block of its own. purego's Invoke panics on it; callBlock must
// reach the wrapped code with the argument.
func TestCallForeignBlock(t *testing.T) {
	if err := loadKits(); err != nil {
		t.Skip(err)
	}
	sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_LAZY)
	if err != nil {
		t.Fatal(err)
	}
	var create func(flags uintptr, block objc.Block) objc.Block
	var release func(block objc.Block)
	purego.RegisterLibFunc(&create, sys, "dispatch_block_create")
	purego.RegisterLibFunc(&release, sys, "_Block_release")

	calls := 0
	inner := objc.NewBlock(func(objc.Block) { calls++ })
	defer inner.Release()
	foreign := create(0, inner)
	if foreign == 0 {
		t.Fatal("no dispatch block")
	}
	defer release(foreign)

	panicked := func() (p bool) {
		defer func() { p = recover() != nil }()
		foreign.Invoke()
		return
	}()
	if !panicked {
		t.Log("purego Block.Invoke accepted a foreign block on this version")
	}
	callBlock(foreign)
	if calls != 1 {
		t.Fatalf("foreign block ran %d times", calls)
	}
}

// Arguments reach a block in order, as decision and completion handlers
// expect (NSInteger, BOOL, object pointers).
func TestCallBlockArguments(t *testing.T) {
	if err := loadKits(); err != nil {
		t.Skip(err)
	}
	var got []uintptr
	b := objc.NewBlock(func(_ objc.Block, a, c uintptr) { got = []uintptr{a, c} })
	defer b.Release()
	callBlock(b, 1, boolArg(true))
	if len(got) != 2 || got[0] != 1 || got[1] != 1 {
		t.Fatalf("got %v", got)
	}
	callBlock(0, 5) // a nil handler is ignored
}

// Handlers from Objective-C must not go through Block.Invoke again.
func TestNoForeignInvoke(t *testing.T) {
	files, _ := filepath.Glob("*_darwin.go")
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), ".Invoke(") {
			t.Errorf("%s calls Block.Invoke; use callBlock for blocks from AppKit or WebKit", f)
		}
	}
}
