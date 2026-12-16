//go:build !windows && !darwin

package app

import (
	"context"
	"errors"
)

func window(context.Context, string, Backend) error { return errors.New("requires Windows") }
