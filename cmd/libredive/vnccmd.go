package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/IMSVAI/libredive/internal/keys"
	"github.com/IMSVAI/libredive/internal/rfb"
	"github.com/IMSVAI/libredive/internal/vncserver"
)

// vncCmd drives a server started with vnc-check -keep, one action per run:
//
//	vnc shot out.png | click x y [right|middle] [count] | move x y |
//	scroll x y up|down|left|right n | drag x1 y1 x2 y2 |
//	type unicode|scancode|clipboard TEXT | key CHORD | clip-get
func vncCmd(args []string) error {
	state := filepath.Join(os.Getenv("LOCALAPPDATA"), "libredive")
	if len(args) >= 2 && args[0] == "-state" {
		state, args = args[1], args[2:]
	}
	if len(args) == 0 {
		return errors.New("vnc: missing action")
	}
	info, err := vncserver.ReadInfo(state)
	if err != nil {
		return err
	}
	c, err := rfb.Dial(info.Addr, info.Password, 10*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	// UltraVNC sets up the desktop for a new viewer before it handles input:
	// wait for a first frame, and give queued input time to land before
	// disconnecting.
	if _, err := c.Capture(10 * time.Second); err != nil {
		return err
	}
	defer time.Sleep(300 * time.Millisecond)
	n := func(i int) int {
		if i >= len(args) {
			return 0
		}
		v, _ := strconv.Atoi(args[i])
		return v
	}
	switch args[0] {
	case "shot":
		out := "shot.png"
		if len(args) > 1 {
			out = args[1]
		}
		img, err := c.Capture(10 * time.Second)
		if err != nil {
			return err
		}
		return savePNG(out, img)
	case "click":
		button := byte(rfb.ButtonLeft)
		count := 1
		for _, a := range args[3:] {
			switch a {
			case "right":
				button = rfb.ButtonRight
			case "middle":
				button = rfb.ButtonMiddle
			default:
				if v, err := strconv.Atoi(a); err == nil {
					count = v
				}
			}
		}
		return c.Click(n(1), n(2), button, count, nil)
	case "move":
		return c.Move(n(1), n(2))
	case "scroll":
		return c.Scroll(n(1), n(2), args[3], n(4))
	case "drag":
		return c.Drag(n(1), n(2), n(3), n(4), rfb.ButtonLeft, 20, 400*time.Millisecond)
	case "key":
		chord, err := keys.Chord(args[1])
		if err != nil {
			return err
		}
		return c.TapKeys(chord)
	case "type":
		text := strings.Join(args[2:], " ")
		text = strings.ReplaceAll(text, `\n`, "\n")
		switch args[1] {
		case "unicode":
			ks, err := keys.Unicode(text)
			if err != nil {
				return err
			}
			return c.SendKeys(ks, 5*time.Millisecond)
		case "scancode":
			ks, end, err := keys.Scancode(text, keys.IMEEnglish, 0)
			if err != nil {
				return err
			}
			if end == keys.IMEKorean { // leave the IME as we found it
				ks = append(ks, rfb.KeyStroke{Keysym: rfb.KeyHangul, Down: true}, rfb.KeyStroke{Keysym: rfb.KeyHangul})
			}
			return c.SendKeys(ks, 20*time.Millisecond)
		case "clipboard":
			if err := c.SetClipboard(text); err != nil {
				return err
			}
			time.Sleep(300 * time.Millisecond)
			chord, _ := keys.Chord("ctrl+v")
			return c.TapKeys(chord)
		}
		return fmt.Errorf("unknown type mode %q", args[1])
	case "clip-get":
		time.Sleep(500 * time.Millisecond)
		text, ok := c.Clipboard()
		if !ok {
			return errors.New("server has not sent clipboard text")
		}
		fmt.Println(text)
		return nil
	case "stop":
		p, err := os.FindProcess(info.PID)
		if err == nil {
			p.Kill()
		}
		return os.Remove(filepath.Join(state, "vnc.json"))
	}
	return fmt.Errorf("unknown action %q", args[0])
}
