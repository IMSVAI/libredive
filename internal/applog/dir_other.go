//go:build !darwin

package applog

// Dir is empty: no file log outside macOS.
func Dir() string { return "" }
