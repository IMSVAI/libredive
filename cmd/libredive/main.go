// Command libredive runs the Windows chat app and desktop tools.
package main

import (
	"fmt"
	"os"

	"github.com/IMSVAI/libredive/internal/desktop"
	"github.com/IMSVAI/libredive/internal/mcp"
	"github.com/IMSVAI/libredive/internal/supervisor"
	"github.com/IMSVAI/libredive/internal/whisper"
)

func main() {
	command, args := "gui", os.Args[1:]
	if len(args) > 0 {
		command, args = args[0], args[1:]
	}
	var err error
	switch command {
	case "whisper-probe":
		err = whisper.ProbeVulkan()
	case "whisper-worker":
		if len(args) != 1 {
			os.Exit(2)
		}
		err = whisper.Worker(args[0], os.Stdin, os.Stdout)
	case "permissions":
		err = desktop.PrintPermissions(os.Stdout)
	case "paddock-guard":
		err = supervisor.Guard(args)
	case "mcp":
		err = mcp.Serve(os.Stdin, os.Stdout)
	case "gui":
		err = runGUI(args)
	case "vnc-check":
		err = vncCheck(args)
	case "vnc":
		err = vncCmd(args)
	default:
		fmt.Fprintln(os.Stderr, "usage: libredive [gui | mcp | vnc-check | vnc] [options]")
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "libredive:", err)
		os.Exit(1)
	}
}
