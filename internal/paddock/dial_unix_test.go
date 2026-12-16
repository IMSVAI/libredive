//go:build !windows

package paddock

const (
	testEndpoint = "unix:///nonexistent/libredive-test.sock"
	testProgram  = "opencode"
)
