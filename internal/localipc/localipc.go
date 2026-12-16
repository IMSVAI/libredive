// Package localipc opens a stream endpoint that only the current user can
// reach: a named pipe on Windows and a unix socket elsewhere. The overlay
// and the role bridge share it so only the transport is per platform.
package localipc
