package whisper

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

func hasVulkanLoader() bool {
	return windows.NewLazySystemDLL("vulkan-1.dll").NewProc("vkCreateInstance").Find() == nil
}

func vulkanDir() string { return filepath.Join(runtimeDir(), "vulkan") }

var usableVulkan = sync.OnceValue(func() bool {
	if _, err := os.Stat(filepath.Join(vulkanDir(), "ggml-vulkan.dll")); err != nil || !hasVulkanLoader() {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, "whisper-probe")
	cmd.Dir = vulkanDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	return cmd.Run() == nil
})

func hardware() specs {
	h := systemSpecs()
	h.gpu = usableVulkan()
	return h
}

func loadRuntime(dir, name string) (windows.Handle, error) {
	return windows.LoadLibraryEx(filepath.Join(dir, name), 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_SYSTEM32)
}

// ProbeVulkan runs only in the short-lived helper. Driver crashes and DLL
// incompatibilities must never bring down the GUI or the CPU worker.
func ProbeVulkan() error {
	dir := vulkanDir()
	ggml, err := loadRuntime(dir, "ggml.dll")
	if err != nil {
		return err
	}
	var load func(string)
	var device func(int32) uintptr
	var initDevice func(uintptr, uintptr) uintptr
	var free func(uintptr)
	base, err := loadRuntime(dir, "ggml-base.dll")
	if err != nil {
		return err
	}
	purego.RegisterLibFunc(&load, uintptr(ggml), "ggml_backend_load_all_from_path")
	purego.RegisterLibFunc(&device, uintptr(ggml), "ggml_backend_dev_by_type")
	purego.RegisterLibFunc(&initDevice, uintptr(base), "ggml_backend_dev_init")
	purego.RegisterLibFunc(&free, uintptr(base), "ggml_backend_free")
	load(dir)
	// b5907 ggml_backend_dev_type: CPU=0, GPU=1, IGPU=2.
	for _, kind := range []int32{1, 2} {
		if d := device(kind); d != 0 {
			if b := initDevice(d, 0); b != 0 {
				free(b)
				return nil
			}
		}
	}
	return errors.New("no usable Vulkan device")
}

// Retry the exact failed PCM once on the independent CPU runtime. A failed
// Vulkan process is never reused for subsequent utterances on this socket.
type decoder interface {
	transcribe([]byte) (string, error)
	close()
}

type sessionWorker struct {
	ctx     context.Context
	model   string
	current decoder
	start   func(context.Context, string, bool) (decoder, error)
	gpu     bool
}

func launch(ctx context.Context, model string) (*sessionWorker, error) {
	return openSession(ctx, model, usableVulkan(), startWorker)
}
func openSession(ctx context.Context, model string, gpu bool, start func(context.Context, string, bool) (decoder, error)) (*sessionWorker, error) {
	s := &sessionWorker{ctx: ctx, model: model, gpu: gpu, start: start}
	var err error
	if s.gpu {
		s.current, err = start(ctx, model, true)
		if err == nil {
			return s, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		s.gpu = false
	}
	s.current, err = start(ctx, model, false)
	if err != nil {
		return nil, err
	}
	return s, nil
}
func (s *sessionWorker) close() {
	if s.current != nil {
		s.current.close()
	}
}
func (s *sessionWorker) transcribe(audio []byte) (string, error) {
	text, err := s.current.transcribe(audio)
	if err == nil || !s.gpu || s.ctx.Err() != nil {
		return text, err
	}
	s.current.close()
	s.gpu = false
	s.current, err = s.start(s.ctx, s.model, false)
	if err != nil {
		return "", err
	}
	return s.current.transcribe(audio)
}
