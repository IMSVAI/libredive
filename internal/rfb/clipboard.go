package rfb

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	encClipboard = -1063131698 // 0xC0A1E5CE
	clipText     = 1
	clipCaps     = 1 << 24
	clipRequest  = 2 << 24
	clipNotify   = 8 << 24
	clipProvide  = 16 << 24
	maxClip      = 16 << 20
)

func cut(flags uint32, payload []byte) []byte {
	b := make([]byte, 12, 12+len(payload))
	b[0] = 6
	binary.BigEndian.PutUint32(b[4:], uint32(-4-len(payload)))
	binary.BigEndian.PutUint32(b[8:], flags)
	return append(b, payload...)
}

func provide(text string) ([]byte, error) {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\n", "\r\n") + "\x00"
	if len(text) > maxClip || !utf8.ValidString(text) || strings.IndexByte(text, 0) != len(text)-1 {
		return nil, errors.New("invalid or oversized clipboard text")
	}
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	if _, err := w.Write(binary.BigEndian.AppendUint32(nil, uint32(len(text)))); err != nil {
		return nil, err
	}
	if _, err := io.WriteString(w, text); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return cut(clipProvide|clipText, buf.Bytes()), nil
}

func decodeText(data []byte) (string, error) {
	z, err := zlib.NewReader(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	defer z.Close()
	raw, err := io.ReadAll(io.LimitReader(z, maxClip+5))
	if err != nil {
		return "", err
	}
	if len(raw) < 4 || len(raw) > maxClip+4 {
		return "", errors.New("invalid clipboard data size")
	}
	n := binary.BigEndian.Uint32(raw)
	if n > uint32(len(raw)-4) {
		return "", io.ErrUnexpectedEOF
	}
	t := bytes.TrimSuffix(raw[4:4+n], []byte{0})
	if !utf8.Valid(t) {
		return "", errors.New("clipboard text is not UTF-8")
	}
	return strings.ReplaceAll(string(t), "\r\n", "\n"), nil
}

func (c *Client) rememberText(t string) {
	c.mu.Lock()
	c.clipboard, c.clipSeen = t, true
	c.clipSeq++
	c.cond.Broadcast()
	c.mu.Unlock()
}

func (c *Client) readExtended(n int32) error {
	if n > -4 || n < -(maxClip+65536) {
		return errors.New("invalid extended clipboard size")
	}
	data := make([]byte, -n)
	if _, err := io.ReadFull(c.r, data); err != nil {
		return err
	}
	flags := binary.BigEndian.Uint32(data)
	switch {
	case flags&clipCaps != 0:
		c.mu.Lock()
		c.extended = flags&clipText != 0
		c.mu.Unlock()
		return c.write(cut(clipCaps|clipRequest|clipNotify|clipProvide|clipText, binary.BigEndian.AppendUint32(nil, maxClip)))
	case flags&clipNotify != 0:
		if flags&clipText != 0 {
			return c.write(cut(clipRequest|clipText, nil))
		}
		c.rememberText("")
	case flags&clipProvide != 0 && flags&clipText != 0:
		t, err := decodeText(data[4:])
		if err != nil {
			return err
		}
		c.rememberText(t)
	case flags&clipRequest != 0 && flags&clipText != 0:
		if t, ok := c.Clipboard(); ok {
			msg, err := provide(t)
			if err != nil {
				return err
			}
			return c.write(msg)
		}
	}
	return nil
}

// ReadClipboard requests current text, including changes made outside this viewer.
func (c *Client) ReadClipboard() (string, error) {
	c.mu.Lock()
	ext, start := c.extended, c.clipSeq
	c.mu.Unlock()
	if ext {
		if err := c.write(cut(clipRequest|clipText, nil)); err != nil {
			return "", err
		}
	}
	expired := false
	timer := time.AfterFunc(1500*time.Millisecond, func() { c.mu.Lock(); expired = true; c.cond.Broadcast(); c.mu.Unlock() })
	defer timer.Stop()
	c.mu.Lock()
	defer c.mu.Unlock()
	for !expired && c.err == nil && ((!ext && !c.clipSeen) || (ext && start == c.clipSeq)) {
		c.cond.Wait()
	}
	if c.err != nil {
		return "", c.err
	}
	if !c.clipSeen || (ext && start == c.clipSeq) {
		return "", errors.New("no text received from clipboard")
	}
	return c.clipboard, nil
}

func (c *Client) SetClipboard(text string) error {
	c.mu.Lock()
	ext := c.extended
	c.mu.Unlock()
	if !ext {
		return c.setClassic(text)
	}
	b, err := provide(text)
	if err != nil {
		return err
	}
	if err = c.write(b); err != nil {
		return err
	}
	c.rememberText(text)
	return nil
}
