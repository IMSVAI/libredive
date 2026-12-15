package agentinstall

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/andybalholm/brotli"
	"golang.org/x/sys/cpu"
)

// OpenCode, Antigravity and Grok Build are one program each: one pinned file
// from where the vendor publishes it, checked, unpacked and run before it is
// used. They need no Node. No install script runs: Grok's own writes into
// ~/.grok and edits its config, and all it is needed for is unpacking.

// artifact is one platform's file.
type artifact struct {
	url string
	// digest is sha256:<hex> or sha512:<hex>.
	digest string
	size   int64
}

// programSpec is how an agent that is one program is laid out.
type programSpec struct {
	// flat is an archive with no folder of its own around the files.
	flat bool
	// bin is the folder the program is in.
	bin string
	// file is the program's name there, where that is not the cli's.
	file func(p platform) string
	// brotli is a program shipped compressed, as <file>.br.
	brotli bool
	// version checks that it runs, for one that has a --version.
	version bool
	// acp is the arguments paddock starts it as a bot with. It has to answer
	// initialize with them. nil is an agent that is no bot.
	acp func(p platform) []string
}

var programs = map[string]programSpec{
	"kilo":     {flat: true, version: true, acp: func(platform) []string { return []string{"acp"} }},
	"copilot":  {flat: true, version: true, acp: func(platform) []string { return []string{"--acp", "--stdio"} }},
	"opencode": {bin: "bin", version: true, acp: func(platform) []string { return []string{"acp"} }},
	"antigravity": {
		flat: true,
		file: func(p platform) string {
			if p.goos == "windows" {
				return "agy_acp_server.exe"
			}
			return "agy_acp_server.par"
		},
		acp: func(p platform) []string { return AntigravityArgs(p.goos) },
	},
	"grok": {bin: "bin", brotli: true, version: true},
}

// AntigravityArgs is what Antigravity's ACP server is started with on goos.
// The registry gives --uid= for Linux alone, and on Windows the server
// refuses to start with it.
func AntigravityArgs(goos string) []string {
	if goos == "linux" {
		return []string{"--uid="}
	}
	return nil
}

// variant is the build of a platform this computer needs, where an agent has
// several: musl's, or one for an x64 CPU without AVX2.
func (p platform) variant() string {
	suffix := ""
	if p.cpu == "x64" && runtime.GOARCH == "amd64" && !cpu.X86.HasAVX2 {
		suffix = "-baseline"
	}
	if p.goos == "linux" && p.musl {
		suffix += "-musl"
	}
	return suffix
}

// artifactFor is agent's file for this computer: its variant's where there
// is one, or else the plain one.
func (in *Installer) artifactFor(agent string) (artifact, bool) {
	files := artifacts[agent]
	plain := in.platform.goos + "-" + in.platform.cpu
	if a, found := files[plain+in.platform.variant()]; found {
		return a, true
	}
	a, found := files[plain]
	return a, found
}

// muslOnly is whether this Linux has musl's loader and not glibc's.
func muslOnly() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	found := func(pattern string) bool {
		matches, err := filepath.Glob(pattern)
		return err == nil && len(matches) > 0
	}
	return found("/lib/ld-musl-*.so.1") && !found("/lib64/ld-linux-*.so.*") && !found("/lib/ld-linux-*.so.*")
}

// installProgram puts an agent that is one program into work.
func (in *Installer) installProgram(ctx context.Context, agent, staging, work string) error {
	spec := programs[agent]
	r := recipes[agent]
	file, found := in.artifactFor(agent)
	if !found {
		return ErrUnknown
	}
	in.step(agent, StepFiles, -1)
	name := file.url[strings.LastIndex(file.url, "/")+1:]
	archive := filepath.Join(staging, name)
	if err := in.download(ctx, agent, StepFiles, file.url, archive, file.digest, file.size); err != nil {
		return err
	}
	in.step(agent, StepUnpack, -1)
	if err := unpack(archive, work, spec.flat); err != nil {
		return fmt.Errorf("unpack: %w", err)
	}
	if err := os.Remove(archive); err != nil {
		return err
	}
	dir := filepath.Join(work, spec.bin)
	program := filepath.Join(dir, in.platform.program(r.cli))
	if spec.file != nil {
		program = filepath.Join(dir, spec.file(in.platform))
	}
	if spec.brotli {
		if err := decompress(program+".br", program); err != nil {
			return fmt.Errorf("unpack %s: %w", r.cli, err)
		}
	}
	info, err := os.Stat(program)
	if err != nil {
		return fmt.Errorf("the download has no %s: %w", r.cli, err)
	}
	if in.platform.goos != "windows" {
		if err := os.Chmod(program, info.Mode().Perm()|0o755); err != nil {
			return err
		}
		// Sign-in and paddock look for it by its plain name.
		if plain := filepath.Join(dir, r.cli); plain != program {
			if err := os.Symlink(filepath.Base(program), plain); err != nil {
				return err
			}
			program = plain
		}
	}

	in.step(agent, StepCheck, -1)
	env := os.Environ()
	if spec.version {
		checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
		defer cancel()
		if out, err := in.run(checkCtx, work, env, program, "--version"); err != nil {
			why := said(out, err)
			if in.platform.musl && (strings.Contains(why, "symbol not found") || strings.Contains(why, "Error loading shared library")) {
				why += ". On musl it needs libstdc++ and libgcc (Alpine: apk add libstdc++ libgcc)"
			}
			return fmt.Errorf("%s was installed but does not run: %s%s", r.cli, why, in.whyNotRun(program, err))
		}
	}
	if spec.acp != nil {
		botCtx, cancel := context.WithTimeout(ctx, checkTimeout)
		defer cancel()
		if err := in.probe(botCtx, work, env, program, spec.acp(in.platform)...); err != nil {
			return fmt.Errorf("%s was installed but does not work as a bot, so it is not used: %w%s", r.cli, err, in.whyNotRun(program, err))
		}
	}
	return nil
}

// whyNotRun adds the reason a Linux program that is there is "not found".
func (in *Installer) whyNotRun(program string, err error) string {
	if in.platform.goos != "linux" || !errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if _, statErr := os.Stat(program); statErr != nil {
		return ""
	}
	return ". This build needs glibc; musl systems such as Alpine are not supported for this agent"
}

func decompress(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(brotli.NewReader(in), maxUnpacked+1))
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err != nil {
		return err
	}
	if n > maxUnpacked {
		return errors.New("the program is too large")
	}
	in.Close() // Windows removes no open file
	return os.Remove(from)
}
