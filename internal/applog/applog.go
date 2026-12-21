// Package applog writes the app's log to a file where the platform keeps
// them: ~/Library/Logs/Libredive on macOS. Elsewhere Dir is empty and
// nothing changes (the Windows app keeps its current behaviour).
//
// Rotation is imrs-base's openLog: a file past maxLog becomes NAME.old (one
// older file is kept) when it is opened next.
package applog

import (
	"log"
	"os"
	"path/filepath"
)

// maxLog is where Open starts a fresh file, keeping one older one.
const maxLog = 20 << 20

// Open opens name in Dir for appending (0600, in a 0700 directory), moving
// it to name.old first when it has grown past maxLog. It returns nil when
// this platform has no log directory or the file cannot be opened.
func Open(name string) *os.File {
	dir := Dir()
	if dir == "" {
		return nil
	}
	if os.MkdirAll(dir, 0o700) != nil {
		return nil
	}
	_ = os.Chmod(dir, 0o700)
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && info.Size() > maxLog {
		_ = os.Remove(path + ".old")
		_ = os.Rename(path, path+".old")
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil
	}
	return f
}

// Start sends the standard logger and stderr to name in Dir. It returns
// the file to close at exit, or nil when there is no log file here.
func Start(name string) *os.File {
	f := Open(name)
	if f == nil {
		return nil
	}
	log.SetOutput(f)
	os.Stderr = f
	return f
}
