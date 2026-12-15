package whisper

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// Prefix of whisper_full_params from whisper.cpp b5907. Windows x64 and
// ARM64 both pass aggregates larger than 16 bytes indirectly. Allocate the
// complete parameter block through the DLL so its private tail stays intact.
type fullParams struct {
	Strategy, Threads, TextContext, Offset, Duration            int32
	Translate, NoContext, NoTimestamps, SingleSegment           bool
	PrintSpecial, PrintProgress, PrintRealtime, PrintTimestamps bool
	TokenTimestamps                                             bool
	Threshold, ThresholdSum                                     float32
	MaxLength                                                   int32
	Split                                                       bool
	MaxTokens                                                   int32
	Debug                                                       bool
	AudioContext                                                int32
	Diarize                                                     bool
	Suppress, Prompt                                            *byte
	Carry                                                       bool
	Tokens                                                      *int32
	N                                                           int32
	Language                                                    *byte
}

// Worker keeps one model resident for a microphone session. The GUI speaks
// length-prefixed PCM over anonymous pipes. No audio files or TCP listener.
func Worker(model string, input io.Reader, output io.Writer) error {
	if unsafe.Sizeof(uintptr(0)) != 8 || unsafe.Offsetof(fullParams{}.Language) != 104 {
		return errors.New("unsupported whisper ABI")
	}
	dir := runtimeDir()
	if os.Getenv("LIBREDIVE_WHISPER_BACKEND") == "vulkan" {
		dir = vulkanDir()
	}
	ggml, err := loadRuntime(dir, "ggml.dll")
	if err != nil {
		return err
	}
	var backends func(string)
	purego.RegisterLibFunc(&backends, uintptr(ggml), "ggml_backend_load_all_from_path")
	backends(dir)
	dll, err := loadRuntime(dir, "whisper.dll")
	if err != nil {
		return err
	}
	var init func(string) uintptr
	var free, freeParams func(uintptr)
	var defaults func(int32) *fullParams
	var decode func(uintptr, *fullParams, *float32, int32) int32
	var count func(uintptr) int32
	var text func(uintptr, int32) string
	for symbol, fn := range map[string]any{"whisper_init_from_file": &init, "whisper_free": &free, "whisper_full_default_params_by_ref": &defaults, "whisper_free_params": &freeParams, "whisper_full": &decode, "whisper_full_n_segments": &count, "whisper_full_get_segment_text": &text} {
		purego.RegisterLibFunc(fn, uintptr(dll), symbol)
	}
	ctx := init(model)
	if ctx == 0 {
		return errors.New("unable to load Whisper model")
	}
	defer free(ctx)
	enc := json.NewEncoder(output)
	if err := enc.Encode("ready"); err != nil {
		return err
	}
	for {
		var n uint32
		if err := binary.Read(input, binary.LittleEndian, &n); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		if n == 0 || n > 16000*30*2 || n%2 != 0 {
			return errors.New("invalid audio length")
		}
		pcm := make([]byte, n)
		if _, err := io.ReadFull(input, pcm); err != nil {
			return err
		}
		samples := make([]float32, n/2)
		for i := range samples {
			samples[i] = float32(int16(binary.LittleEndian.Uint16(pcm[i*2:]))) / 32768
		}
		p := defaults(0)
		if p == nil {
			return errors.New("missing decoder defaults")
		}
		p.Threads = int32(min(8, runtime.NumCPU()))
		p.NoContext = true
		p.NoTimestamps = true
		p.PrintProgress = false
		p.PrintRealtime = false
		p.PrintTimestamps = false
		p.Language = nil
		rc := decode(ctx, p, &samples[0], int32(len(samples)))
		freeParams(uintptr(unsafe.Pointer(p)))
		if rc != 0 {
			return fmt.Errorf("decode failed (%d)", rc)
		}
		var result strings.Builder
		for i, n := int32(0), count(ctx); i < n; i++ {
			result.WriteString(text(ctx, i))
		}
		if err := enc.Encode(strings.TrimSpace(result.String())); err != nil {
			return err
		}
	}
}

type worker struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *json.Decoder
	gpu bool
}

func startWorker(ctx context.Context, model string, gpu bool) (decoder, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, exe, "whisper-worker", model)
	cmd.Dir = runtimeDir()
	backend := "cpu"
	if gpu {
		cmd.Dir = vulkanDir()
		backend = "vulkan"
	}
	cmd.Env = append(os.Environ(), "LIBREDIVE_WHISPER_BACKEND="+backend)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	w := &worker{cmd, in, json.NewDecoder(bufio.NewReader(out)), gpu}
	if gpu {
		timer := time.AfterFunc(16*time.Second, func() { cmd.Process.Kill() })
		defer timer.Stop()
	}
	var greeting string
	if w.out.Decode(&greeting) != nil || greeting != "ready" {
		w.close()
		return nil, errors.New("could not start Whisper. Check runtime DLLs and model")
	}
	return w, nil
}
func (w *worker) close() { w.in.Close(); w.cmd.Process.Kill(); w.cmd.Wait() }
func (w *worker) transcribe(audio []byte) (string, error) {
	if w.gpu {
		// Driver pipeline compilation on first use can take over 25 seconds.
		timer := time.AfterFunc(55*time.Second, func() { w.cmd.Process.Kill() })
		defer timer.Stop()
	}
	if err := binary.Write(w.in, binary.LittleEndian, uint32(len(audio))); err != nil {
		return "", err
	}
	if _, err := w.in.Write(audio); err != nil {
		return "", err
	}
	var t string
	err := w.out.Decode(&t)
	return t, err
}
