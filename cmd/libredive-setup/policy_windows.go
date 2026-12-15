package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func allowUpdate(elevated bool, kind uint32, lua uint64, valid bool) bool {
	// TokenElevationTypeDefault = 1, i.e. no linked token.
	return !elevated || (valid && kind == 1 && lua == 0)
}

func tokenValue(info uint32) (uint32, error) {
	var value, n uint32
	err := windows.GetTokenInformation(windows.GetCurrentProcessToken(), info, (*byte)(unsafe.Pointer(&value)), 4, &n)
	if err != nil {
		return 0, err
	}
	if n != 4 {
		return 0, errors.New("invalid token information")
	}
	return value, nil
}
func checkUpdateElevation() error {
	elevated, err := tokenValue(windows.TokenElevation)
	if err != nil || elevated == 0 {
		return err
	}
	kind, err := tokenValue(windows.TokenElevationType)
	if err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return err
	}
	defer k.Close()
	lua, typ, err := k.GetIntegerValue("EnableLUA")
	if !allowUpdate(true, kind, lua, err == nil && typ == registry.DWORD) {
		return errors.New("Restart libredive without administrator privileges before updating")
	}
	return nil
}

func verifyInstall(dir string) error {
	for _, name := range []string{dir, filepath.Join(dir, receipt), filepath.Join(dir, appName), filepath.Join(dir, "whisper"), filepath.Join(dir, "whisper", "vulkan"), filepath.Join(dir, "ultravnc")} {
		p, err := windows.UTF16PtrFromString(name)
		if err != nil {
			return err
		}
		attr, err := windows.GetFileAttributes(p)
		if err != nil && (errors.Is(err, os.ErrNotExist)) && name != dir && name != filepath.Join(dir, receipt) && name != filepath.Join(dir, appName) {
			continue
		}
		if err != nil {
			return err
		}
		if attr&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return errors.New("unexpected link in installation")
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	h, err := inspect(root)
	if err != nil {
		return err
	}
	if len(h) == 0 {
		return errors.New("missing install receipt")
	}
	for _, n := range ownedNames() {
		ok, err := matches(root, n, h)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("installed file changed: %s", n)
		}
	}
	return nil
}

func verifyParent(h windows.Handle, pid uint32, dir string) error {
	var a, b uint32
	if windows.ProcessIdToSessionId(pid, &a) != nil || windows.ProcessIdToSessionId(uint32(os.Getpid()), &b) != nil || a != b {
		return errors.New("invalid update session")
	}
	var token windows.Token
	if err := windows.OpenProcessToken(h, windows.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		return err
	}
	self, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return err
	}
	if !user.User.Sid.Equals(self.User.Sid) {
		return errors.New("invalid update user")
	}
	buf := make([]uint16, 32768)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return err
	}
	if !strings.EqualFold(windows.UTF16ToString(buf[:n]), filepath.Join(dir, appName)) {
		return errors.New("invalid update parent")
	}
	return nil
}
