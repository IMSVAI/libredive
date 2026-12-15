// Package bundle defines the complete install and removal allowlist.
package bundle

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
)

var LegacyNames = []string{
	"libredive.exe", "paddock.exe", "libredive.ico", "ultravnc/LICENSE.txt",
	"ultravnc/winvnc.exe", "ultravnc/ddengine64.dll", "ultravnc/vnchooks.dll",
	"ultravnc/logging.dll", "ultravnc/logmessages.dll", "ultravnc/authadmin.dll",
	"ultravnc/authSSP.dll", "ultravnc/workgrpdomnt4.dll", "ultravnc/ldapauth.dll",
}

var CPUNames = append(LegacyNames[:len(LegacyNames):len(LegacyNames)],
	"whisper/ggml-base.dll",
	"whisper/ggml-cpu-alderlake.dll",
	"whisper/ggml-cpu-cannonlake.dll",
	"whisper/ggml-cpu-cascadelake.dll",
	"whisper/ggml-cpu-haswell.dll",
	"whisper/ggml-cpu-icelake.dll",
	"whisper/ggml-cpu-sandybridge.dll",
	"whisper/ggml-cpu-skylakex.dll",
	"whisper/ggml-cpu-sse42.dll",
	"whisper/ggml-cpu-x64.dll",
	"whisper/ggml.dll",
	"whisper/whisper.dll",
	"whisper/LICENSE.txt",
)

var Names = append(CPUNames[:len(CPUNames):len(CPUNames)],
	"whisper/vulkan/ggml-base.dll",
	"whisper/vulkan/ggml-cpu.dll",
	"whisper/vulkan/ggml-vulkan.dll",
	"whisper/vulkan/ggml.dll",
	"whisper/vulkan/whisper.dll",
)

// Decode verifies the entire archive before the first filesystem change.
func Decode(data []byte) (map[string][]byte, error) {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(z.File) != len(Names) {
		return nil, fmt.Errorf("unexpected payload count %d", len(z.File))
	}
	out := map[string][]byte{}
	for i, f := range z.File {
		if f.Name != Names[i] || !f.Mode().IsRegular() || f.UncompressedSize64 == 0 {
			return nil, fmt.Errorf("invalid payload entry %q", f.Name)
		}
		r, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(r)
		r.Close()
		if err != nil {
			return nil, err
		}
		out[f.Name] = b
	}
	return out, nil
}
