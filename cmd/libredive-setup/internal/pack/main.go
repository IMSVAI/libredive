// Command pack creates the payload or checks it in the linked PE without executing it.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/IMSVAI/libredive/cmd/libredive-setup/internal/bundle"
)

const digest = "8984e920169238de2a878ca3af71b7b8ac4feb3bbe295916dcd3ff1219456aad"

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	if len(os.Args) != 5 && len(os.Args) != 6 {
		log.Fatal("pack archive bin-dir payload whisper-archive [setup]")
	}
	raw, err := os.ReadFile(os.Args[1])
	check(err)
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != digest {
		log.Fatal("UltraVNC SHA-256 mismatch")
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	check(err)
	runtime, err := os.ReadFile(os.Args[4])
	check(err)
	if fmt.Sprintf("%x", sha256.Sum256(runtime)) != "ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b" {
		log.Fatal("Whisper SHA-256 mismatch")
	}
	whisper, err := zip.NewReader(bytes.NewReader(runtime), int64(len(runtime)))
	check(err)
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range bundle.Names {
		var b []byte
		switch name {
		case "libredive.exe", "paddock.exe", "whisper/vulkan/ggml-base.dll", "whisper/vulkan/ggml-cpu.dll", "whisper/vulkan/ggml-vulkan.dll", "whisper/vulkan/ggml.dll", "whisper/vulkan/whisper.dll":
			b, err = os.ReadFile(filepath.Join(os.Args[2], name))
		case "libredive.ico":
			b, err = os.ReadFile("cmd/libredive-setup/icon.ico")
		case "whisper/LICENSE.txt", "ultravnc/LICENSE.txt":
			b, err = os.ReadFile("third_party/" + name)
		default:
			path := "x64/" + filepath.Base(name)
			archive := z
			if strings.HasPrefix(name, "whisper/") {
				archive = whisper
				path = "Release/" + filepath.Base(name)
			}
			var f *zip.File
			for _, entry := range archive.File {
				if strings.ReplaceAll(entry.Name, "\\", "/") == path {
					f = entry
					break
				}
			}
			if f == nil {
				log.Fatal("missing ", path)
			}
			r, e := f.Open()
			check(e)
			b, err = io.ReadAll(r)
			r.Close()
		}
		check(err)
		if strings.HasSuffix(name, ".exe") || strings.HasSuffix(name, ".dll") {
			p, e := pe.NewFile(bytes.NewReader(b))
			check(e)
			if p.Machine != pe.IMAGE_FILE_MACHINE_AMD64 {
				log.Fatal("wrong architecture: ", name)
			}
			p.Close()
		}
		dst, e := w.Create(name)
		check(e)
		_, e = dst.Write(b)
		check(e)
	}
	check(w.Close())
	if len(os.Args) == 5 {
		check(os.WriteFile(os.Args[3], buf.Bytes(), 0600))
		return
	}
	exe, err := os.ReadFile(os.Args[5])
	check(err)
	p, err := pe.NewFile(bytes.NewReader(exe))
	check(err)
	h, ok := p.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || p.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || h.Subsystem != pe.IMAGE_SUBSYSTEM_WINDOWS_GUI || p.Section(".rsrc") == nil {
		log.Fatal("invalid setup PE")
	}
	res, err := p.Section(".rsrc").Data()
	check(err)
	if !bytes.Contains(res, []byte(`level="asInvoker"`)) {
		log.Fatal("missing asInvoker manifest")
	}
	i := bytes.Index(exe, buf.Bytes())
	if i < 0 {
		log.Fatal("linked payload differs from inputs")
	}
	files, err := bundle.Decode(exe[i : i+buf.Len()])
	check(err)
	for _, n := range bundle.Names {
		fmt.Printf("%9d %s\n", len(files[n]), n)
	}
	fmt.Printf("Verified x64 GUI setup, asInvoker, SHA256 %x\n", sha256.Sum256(exe))
}
