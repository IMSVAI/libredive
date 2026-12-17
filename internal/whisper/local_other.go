//go:build !windows && !darwin

package whisper

import (
	"errors"
	"os/exec"
	"runtime"
)

// Local Whisper runs on Windows (CPU/Vulkan) and macOS (Metal/CPU). Elsewhere
// the local provider reports itself unavailable; GPT Live Transcribe works.
var errNoLocal = errors.New("local speech recognition is not available on this platform yet")

const videoMemory = "video memory"

const gpuName = "GPU"

func usableVulkan() bool                      { return false }
func hasVulkanLoader() bool                   { return false }
func systemSpecs() specs                      { return specs{cpu: runtime.NumCPU()} }
func hardware() specs                         { return systemSpecs() }
func runtimeDir() string                      { return "" }
func runtimeAvailable() bool                  { return false }
func prepareWorker(*exec.Cmd, bool)           {}
func openRuntime(string) (*runtimeAPI, error) { return nil, errNoLocal }
func ProbeVulkan() error                      { return errNoLocal }
