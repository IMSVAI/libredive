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
