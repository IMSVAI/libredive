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
func (in *installer) update(parent string, handshake bool) error {
	pid, err := strconv.ParseUint(parent, 10, 32)
	if err != nil || pid == 0 || int(pid) != os.Getppid() {
		return errors.New("Invalid update parent PID")
	}
	if err = checkUpdateElevation(); err != nil {
		return err
	}
	local, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return err
	}
	dir, _ := in.sys.installed()
	if !strings.EqualFold(dir, in.defaultDir()) || !strings.EqualFold(dir, filepath.Join(local, "Programs", "libredive")) || in.isRemover() {
		return errors.New("Invalid update location")
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err == nil {
		defer windows.CloseHandle(h)
		if err = verifyParent(h, uint32(pid), dir); err != nil {
			if wait, e := windows.WaitForSingleObject(h, 0); handshake || e != nil || wait != windows.WAIT_OBJECT_0 {
				return err
			}
		}
	} else if handshake || !errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		return err
	}
	// Older clients quit immediately after launch and may already be gone.
	if err = verifyInstall(dir); err != nil {
		return err
	}
	if handshake {
		if _, err = os.Stdout.WriteString("READY\n"); err != nil {
			return err
		}
	}
	if h != 0 {
		result, e := windows.WaitForSingleObject(h, 60000)
		if e != nil {
			return e
		}
		if result != windows.WAIT_OBJECT_0 {
			return errors.New("The app did not close in time")
		}
	}
	// Existing links already target these paths. Never recreate a removed link.
	if err = in.install(options{quiet: true, noOpen: true, noShortcut: true, noDesktop: true}, nil); err != nil {
		return err
	}
	return in.openPage()
}
