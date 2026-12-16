//go:build !darwin

package escwatch

import "errors"

// Start is not implemented outside macOS yet; Windows keeps its behaviour.
func Start(func()) (func(), error) {
	return nil, errors.New("Esc twice is not supported on this platform")
}
