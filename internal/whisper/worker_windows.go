package whisper

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/ebitengine/purego"
)

// openRuntime loads whisper.cpp's DLLs: the CPU build, or the Vulkan one.
func openRuntime(backend string) (*runtimeAPI, error) {
	dir := runtimeDir()
	if backend == "vulkan" {
		dir = vulkanDir()
	}
	ggml, err := loadRuntime(dir, "ggml.dll")
	if err != nil {
		return nil, err
	}
	var backends func(string)
	purego.RegisterLibFunc(&backends, uintptr(ggml), "ggml_backend_load_all_from_path")
	backends(dir)
	dll, err := loadRuntime(dir, "whisper.dll")
	if err != nil {
		return nil, err
	}
	api := &runtimeAPI{}
	api.register(uintptr(dll))
	purego.RegisterLibFunc(&api.init, uintptr(dll), "whisper_init_from_file")
	return api, nil
}

// prepareWorker runs the worker beside the DLLs it loads, without a window.
func prepareWorker(cmd *exec.Cmd, gpu bool) {
	cmd.Dir = runtimeDir()
	backend := "cpu"
	if gpu {
		cmd.Dir = vulkanDir()
		backend = "vulkan"
	}
	cmd.Env = append(os.Environ(), "LIBREDIVE_WHISPER_BACKEND="+backend)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

// runtimeDir holds whisper.cpp's DLLs, next to libredive.exe.
func runtimeDir() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "whisper")
}

// runtimeAvailable reports whether the local runtime is installed.
func runtimeAvailable() bool {
	_, err := os.Stat(filepath.Join(runtimeDir(), "whisper.dll"))
	return err == nil
}

const videoMemory = "dedicated video memory"

const gpuName = "Vulkan GPU"
