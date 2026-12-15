//go:build !windows

package app

import "errors"

func window(string) error { return errors.New("requires Windows") }
