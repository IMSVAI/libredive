package whisper

import (
	"fmt"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"
)

type specs struct {
	ram, vram uint64
	cpu       int
	gpu       bool
}

func runtimeDir() string {
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "whisper")
}
func systemSpecs() specs {
	h := specs{cpu: runtime.NumCPU()}
	var mem struct {
		Length, Load uint32
		Total        uint64
		Other        [6]uint64
	}
	mem.Length = uint32(unsafe.Sizeof(mem))
	if ok, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&mem))); ok != 0 {
		h.ram = mem.Total
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Class\{4d36e968-e325-11ce-bfc1-08002be10318}`, registry.ENUMERATE_SUB_KEYS)
	if err == nil {
		defer key.Close()
		names, _ := key.ReadSubKeyNames(-1)
		for _, name := range names {
			k, err := registry.OpenKey(key, name, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			n, _, _ := k.GetIntegerValue("HardwareInformation.qwMemorySize")
			k.Close()
			h.vram = max(h.vram, n)
		}
	}

	return h
}
func recommend(h specs) (string, string) {
	id := "tiny"
	switch {
	// Small avoids Medium's high first-utterance cost on a new Vulkan worker.
	case h.gpu && h.vram >= 2*gib && h.ram >= 7*gib:
		id = "small"
	// On the reference CPU a 2.845 s utterance took ~1.5 s with Base
	// and 4.3–5.0 s with Small. Extra logical CPUs alone do not predict throughput.
	case h.cpu >= 4 && h.ram >= 7*gib:
		id = "base"
	}
	device := "CPU"
	if h.gpu {
		device = "Vulkan GPU"
	}
	return id, fmt.Sprintf("%.1f GiB RAM, %d logical CPUs, %.1f GiB dedicated video memory, %s inference", float64(h.ram)/gib, h.cpu, float64(h.vram)/gib, device)
}
