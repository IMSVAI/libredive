package main

import (
	"context"
	"flag"
	"fmt"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/IMSVAI/libredive/internal/keys"
	"github.com/IMSVAI/libredive/internal/rfb"
	"github.com/IMSVAI/libredive/internal/vncserver"
)

// vncCheck starts winvnc, connects to it, saves a screenshot, and with
// -notepad opens Notepad and types into it in each input mode.
func vncCheck(args []string) error {
	fs := flag.NewFlagSet("vnc-check", flag.ExitOnError)
	exe, _ := os.Executable()
	winvnc := fs.String("winvnc", filepath.Join(filepath.Dir(exe), "ultravnc", "winvnc.exe"), "path to winvnc.exe")
	state := fs.String("state", filepath.Join(os.Getenv("LOCALAPPDATA"), "libredive"), "state directory")
	out := fs.String("out", "vnc-check.png", "screenshot file")
	notepad := fs.Bool("notepad", false, "open Notepad and type test text")
	text := fs.String("text", "Hello, libredive! 안녕하세요 123 @#{}", "text to type with -notepad")
	keep := fs.Bool("keep", false, "leave winvnc running")
	fs.Parse(args)

	ctx := context.Background()
	t0 := time.Now()
	srv, err := vncserver.Start(ctx, *winvnc, *state)
	if err != nil {
		return err
	}
	if !*keep {
		defer srv.Stop()
	}
	fmt.Printf("winvnc pid %d listening on %s (%.1fs)\n", srv.PID, srv.Addr, time.Since(t0).Seconds())

	c, err := rfb.Dial(srv.Addr, srv.Password, 10*time.Second)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer c.Close()
	w, h := c.Size()
	fmt.Printf("connected: %q %dx%d\n", c.Name(), w, h)

	t1 := time.Now()
	img, err := c.Capture(10 * time.Second)
	if err != nil {
		return fmt.Errorf("capture: %w", err)
	}
	fmt.Printf("captured %dx%d in %dms\n", img.Bounds().Dx(), img.Bounds().Dy(), time.Since(t1).Milliseconds())
	if err := savePNG(*out, img); err != nil {
		return err
	}
	fmt.Println("saved", *out)

	if !*notepad {
		return nil
	}
	np := exec.Command("notepad.exe")
	if err := np.Start(); err != nil {
		return err
	}
	time.Sleep(2 * time.Second)

	steps := []struct {
		name string
		run  func() error
	}{
		{"unicode", func() error {
			ks, err := keys.Unicode("[unicode] " + *text + "\n")
			if err != nil {
				return err
			}
			return c.SendKeys(ks, 5*time.Millisecond)
		}},
		{"scancode", func() error {
			ks, _, err := keys.Scancode("[scancode] "+*text+"\n", keys.IMEEnglish, 0)
			if err != nil {
				return err
			}
			return c.SendKeys(ks, 20*time.Millisecond)
		}},
		{"clipboard", func() error {
			if err := c.SetClipboard("[clipboard] Latin-1 only: café\n"); err != nil {
				return err
			}
			time.Sleep(300 * time.Millisecond)
			chord, _ := keys.Chord("ctrl+v")
			return c.TapKeys(chord)
		}},
	}
	for _, s := range steps {
		if err := s.run(); err != nil {
			fmt.Printf("%s: FAILED %v\n", s.name, err)
		} else {
			fmt.Printf("%s: sent\n", s.name)
		}
		time.Sleep(500 * time.Millisecond)
	}
	time.Sleep(time.Second)
	img, err = c.Capture(10 * time.Second)
	if err != nil {
		return err
	}
	shot := filepath.Join(filepath.Dir(*out), "vnc-check-notepad.png")
	if err := savePNG(shot, img); err != nil {
		return err
	}
	fmt.Println("saved", shot, "(Notepad left open; close it without saving)")
	return nil
}

func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
