//go:build !darwin

package supervisor

import "errors"

// Guard is macOS-only: Windows ties paddock to the app with a Job Object.
func Guard([]string) error { return errors.New("paddock-guard is macOS-only") }
