package app

import (
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// callBlock calls an Objective-C block that AppKit or WebKit handed us
// (completion and decision handlers). purego's Block.Invoke only knows
// blocks made by objc.NewBlock and panics on these, which took the whole
// app down when voice mode asked for the microphone.
//
// Every block starts with isa, two int32 fields, then its invoke function,
// which takes the block itself first. Arguments are word sized: pointers,
// NSInteger, or 1/0 for BOOL.
func callBlock(b objc.Block, args ...uintptr) {
	if b == 0 {
		return
	}
	block := *(*unsafe.Pointer)(unsafe.Pointer(&b))
	invoke := *(*uintptr)(unsafe.Add(block, 16))
	if invoke == 0 {
		return
	}
	purego.SyscallN(invoke, append([]uintptr{uintptr(b)}, args...)...)
}

func boolArg(v bool) uintptr {
	if v {
		return 1
	}
	return 0
}
