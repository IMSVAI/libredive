package whisper

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

// On macOS the runtime is whisper.cpp's own Apple build (the macOS slice of
// whisper-b5907-xcframework, the same release as the Windows DLLs): one
// whisper.framework with ggml, Metal and Accelerate inside. Libredive.app
// carries it in Contents/Frameworks; a bare binary looks in ./whisper.
const videoMemory = "memory shared with the GPU"

const gpuName = "Metal GPU"

func runtimeDir() string {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	if bundled := filepath.Join(dir, "..", "Frameworks"); exists(frameworkIn(bundled)) {
		return filepath.Clean(bundled)
	}
	return filepath.Join(dir, "whisper")
}

func frameworkIn(dir string) string { return filepath.Join(dir, "whisper.framework", "whisper") }

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func runtimeAvailable() bool { return exists(frameworkIn(runtimeDir())) }

// systemSpecs: Apple silicon shares its memory with the GPU, so the GPU's
// share counts as video memory for the model recommendation.
func systemSpecs() specs {
	h := specs{cpu: runtime.NumCPU()}
	if n, err := unix.SysctlUint32("hw.perflevel0.physicalcpu"); err == nil && n > 0 {
		h.cpu = int(n) // performance cores: efficiency cores slow a decode down
	}
	if ram, err := unix.SysctlUint64("hw.memsize"); err == nil {
		h.ram = ram
		if runtime.GOARCH == "arm64" {
			h.vram = ram
		}
	}
	return h
}

func hardware() specs {
	h := systemSpecs()
	h.gpu = usableVulkan()
	return h
}

// hasVulkanLoader (the GPU API is present) is Metal: every Apple silicon Mac.
func hasVulkanLoader() bool { return runtime.GOARCH == "arm64" }

// usableVulkan (the GPU backend works) asks a short-lived child process, as
// on Windows, so a GPU failure never takes down the app.
var usableVulkan = sync.OnceValue(func() bool {
	if !hasVulkanLoader() || !runtimeAvailable() {
		return false
	}
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	// The first run compiles Metal kernels (~10 s on an M4); later runs use the cache.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, exe, "whisper-probe").Run() == nil
})

func openFramework() (uintptr, error) {
	return purego.Dlopen(frameworkIn(runtimeDir()), purego.RTLD_NOW|purego.RTLD_LOCAL)
}

// ProbeVulkan (whisper-probe) succeeds when ggml lists a Metal device.
func ProbeVulkan() error {
	lib, err := openFramework()
	if err != nil {
		return err
	}
	var count func() uintptr
	var get func(uintptr) uintptr
	var name func(uintptr) string
	purego.RegisterLibFunc(&count, lib, "ggml_backend_dev_count")
	purego.RegisterLibFunc(&get, lib, "ggml_backend_dev_get")
	purego.RegisterLibFunc(&name, lib, "ggml_backend_dev_name")
	for i := range count() {
		if n := strings.ToLower(name(get(i))); strings.Contains(n, "metal") || strings.HasPrefix(n, "mtl") {
			return nil
		}
	}
	return errors.New("no Metal device")
}

// openRuntime loads the framework. backend "metal" keeps whisper.cpp's GPU
// default; anything else turns use_gpu off for the CPU (Accelerate) path.
func openRuntime(backend string) (*runtimeAPI, error) {
	lib, err := openFramework()
	if err != nil {
		return nil, err
	}
	api := &runtimeAPI{}
	api.register(lib)
	var contextDefaults func() unsafe.Pointer
	var freeContextParams func(unsafe.Pointer)
	var initWith func(string, unsafe.Pointer) uintptr
	purego.RegisterLibFunc(&contextDefaults, lib, "whisper_context_default_params_by_ref")
	purego.RegisterLibFunc(&freeContextParams, lib, "whisper_free_context_params")
	// whisper_context_params is larger than 16 bytes: arm64 and x86-64
	// pass it by reference, so the by_ref block is passed as is.
	purego.RegisterLibFunc(&initWith, lib, "whisper_init_from_file_with_params")
	gpu := backend == "metal"
	api.init = func(model string) uintptr {
		p := contextDefaults()
		if p == nil {
			return 0
		}
		defer freeContextParams(p)
		*(*bool)(p) = gpu // use_gpu, the first field
		return initWith(model, p)
	}
	return api, nil
}

func prepareWorker(cmd *exec.Cmd, gpu bool) {
	backend := "cpu"
	if gpu {
		backend = "metal"
	}
	cmd.Env = append(os.Environ(), "LIBREDIVE_WHISPER_BACKEND="+backend)
}
