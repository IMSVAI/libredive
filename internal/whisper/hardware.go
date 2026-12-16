package whisper

import (
	"fmt"
	"os"
	"path/filepath"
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
