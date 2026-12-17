package mcp

import (
	"errors"
	"net"

	"github.com/IMSVAI/libredive/internal/rfb"
	"github.com/IMSVAI/libredive/internal/vncserver"
)

// Windows controls its own desktop through the bundled loopback VNC server.
const pasteChord = "ctrl+v"

func openScreen(dir string) (screen, error) {
	info, err := vncserver.ReadInfo(dir)
	if err != nil {
		return nil, err
	}
	if host, _, e := net.SplitHostPort(info.Addr); e != nil || !net.ParseIP(host).IsLoopback() {
		return nil, errors.New("expected local VNC address")
	}
	return rfb.Dial(info.Addr, info.Password, timeout)
}

// multiDisplay adds screenshot's display argument.
const multiDisplay = false

const displayHint = ""
