package mcp

import "github.com/IMSVAI/libredive/internal/macdesk"

// macOS controls its own desktop in process: ScreenCaptureKit captures and
// CGEvent injects input. Command is the paste modifier.
const pasteChord = "cmd+v"

func openScreen(string) (screen, error) { return macdesk.Open() }

// multiDisplay adds screenshot's display argument.
const multiDisplay = true

const displayHint = " display picks a screen (0 is the main one) for this and later tools."
