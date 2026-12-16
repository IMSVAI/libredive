package mcp

import "github.com/IMSVAI/libredive/internal/macdesk"

// macOS controls its own desktop in process: ScreenCaptureKit captures and
// CGEvent injects input. Command is the paste modifier.
const pasteChord = "cmd+v"

func openScreen(string) (screen, error) { return macdesk.Open() }
