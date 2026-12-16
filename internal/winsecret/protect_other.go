//go:build !windows

package winsecret

import "errors"

// Protect is a pass-through outside Windows: the key is kept as is, in a
// settings file only this user can read.
//
// TODO(Keychain): store it in the macOS Keychain instead (temporary, #37).
func Protect(data []byte, decrypt bool) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("missing credential")
	}
	return append([]byte(nil), data...), nil
}
