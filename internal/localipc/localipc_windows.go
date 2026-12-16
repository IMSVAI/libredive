package localipc

import (
	"context"
	"net"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

// Listen opens \\.\pipe\<name>, accessible to the current user only.
// bufferSize 0 keeps the pipe defaults.
func Listen(name string, bufferSize int32) (net.Listener, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	return winio.ListenPipe(`\\.\pipe\`+name, &winio.PipeConfig{InputBufferSize: bufferSize, OutputBufferSize: bufferSize, SecurityDescriptor: "D:P(A;;GA;;;" + user.User.Sid.String() + ")"})
}

// Dial connects to a pipe opened by Listen.
func Dial(ctx context.Context, name string) (net.Conn, error) {
	return winio.DialPipeContext(ctx, `\\.\pipe\`+name)
}
