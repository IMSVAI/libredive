package whisper

import (
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
	"runtime"
	"unsafe"
)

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
