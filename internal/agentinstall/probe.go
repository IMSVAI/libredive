package agentinstall

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// An adapter's CLI can run while the adapter does not, and it is the adapter
// a bot is started through. So before an install is used, the adapter is
// started as paddock starts it and has to answer ACP's initialize.

const probeRequest = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":1,"clientCapabilities":{}}}` + "\n"

func probeACP(ctx context.Context, dir string, env []string, program string, args ...string) error {
	cmd := exec.Command(program, args...)
	cmd.Dir, cmd.Env = dir, env
	ownTree(cmd)
	var stderr tail
	cmd.Stderr = &stderr
	cmd.WaitDelay = 5 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	// Not StdoutPipe: Wait would close it under the reader.
	reader, writer := io.Pipe()
	cmd.Stdout = writer
	if err := cmd.Start(); err != nil {
		reader.Close()
		return err
	}
	exited := make(chan error, 1)
	go func() {
		err := cmd.Wait()
		writer.Close()
		exited <- err
	}()
	answered := make(chan error, 1)
	go func() {
		defer io.Copy(io.Discard, reader) // so the program never waits on us
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 64<<10), 4<<20)
		for scanner.Scan() {
			var answer struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
				Result struct {
					ProtocolVersion *int `json:"protocolVersion"`
				} `json:"result"`
				Error json.RawMessage `json:"error"`
			}
			if json.Unmarshal(scanner.Bytes(), &answer) != nil || string(answer.ID) != "1" || answer.Method != "" {
				continue
			}
			if answer.Result.ProtocolVersion == nil {
				answered <- fmt.Errorf("it refused initialize: %s", answer.Error)
			} else {
				answered <- nil
			}
			return
		}
		answered <- errEnded
	}()
	// The write can block on a program that does not read; ending it unblocks it.
	go func() { _, _ = io.WriteString(stdin, probeRequest) }()

	var result error
	select {
	case result = <-answered:
	case <-ctx.Done():
		result = fmt.Errorf("it did not answer initialize: %w", ctx.Err())
	}
	endTree(cmd)
	_ = stdin.Close()
	waitErr := <-exited
	reader.Close()
	if result == nil {
		return nil
	}
	if errors.Is(result, errEnded) && waitErr != nil {
		result = fmt.Errorf("%w (%v)", result, waitErr)
	}
	if text := stderr.String(); text != "" {
		return fmt.Errorf("%w: %s", result, said([]byte(text), result))
	}
	return result
}

var errEnded = errors.New("it ended without answering initialize")

// tail keeps the last of what was written to it.
type tail struct {
	mu   sync.Mutex
	data []byte
}

const tailBytes = 8 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.data = append(t.data, p...)
	if over := len(t.data) - tailBytes; over > 0 {
		t.data = t.data[over:]
	}
	return len(p), nil
}

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.data)
}
