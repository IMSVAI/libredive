package whisper

import "fmt"

type specs struct {
	ram, vram uint64
	cpu       int
	gpu       bool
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
		device = gpuName
	}
	return id, fmt.Sprintf("%.1f GiB RAM, %d logical CPUs, %.1f GiB %s, %s inference", float64(h.ram)/gib, h.cpu, float64(h.vram)/gib, videoMemory, device)
}
