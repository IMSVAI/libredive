//go:build !windows

package whisper

import (
	"context"
	"errors"
	"io"
	"runtime"
)

// Local Whisper (whisper.cpp on CPU/Vulkan) is Windows-only for now. Outside
// Windows the local provider reports itself unavailable and GPT Live
// Transcribe (openai-realtime) is the way to dictate.
// TODO(mac): a whisper.cpp worker with Metal.
var errNoLocal = errors.New("local speech recognition is not available on this platform yet")

func usableVulkan() bool    { return false }
func hasVulkanLoader() bool { return false }

func systemSpecs() specs { return specs{cpu: runtime.NumCPU()} }

func hardware() specs { return systemSpecs() }

func startWorker(context.Context, string, bool) (decoder, error) { return nil, errNoLocal }

func Worker(string, io.Reader, io.Writer) error { return errNoLocal }

func ProbeVulkan() error { return errNoLocal }
