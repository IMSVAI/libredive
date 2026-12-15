package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"golang.org/x/sys/windows"
)

// The updater starts this separate, verified setup before gracefully closing.
// Reuse the install transaction so all binaries and their receipt stay in sync.
func (in *installer) update(parent string) error {
	pid, err := strconv.ParseUint(parent, 10, 32)
	dir, _ := in.sys.installed()
	if err != nil || pid == 0 || in.sys.elevated() || !strings.EqualFold(dir, in.defaultDir()) || in.isRemover() {
		return errors.New("Invalid update request")
	}
	if _, err = os.Stat(filepath.Join(dir, receipt)); err != nil {
		return err
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err == nil {
		defer windows.CloseHandle(h)
		result, e := windows.WaitForSingleObject(h, 60000)
		if e != nil {
			return e
		}
		if result != windows.WAIT_OBJECT_0 {
			return errors.New("The app did not close in time")
		}
	} else if !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return err
	}
	// Existing links already target these paths. Never recreate a removed link.
	if err = in.install(options{quiet: true, noOpen: true, noShortcut: true, noDesktop: true}, nil); err != nil {
		return err
	}
	return in.openPage()
}
