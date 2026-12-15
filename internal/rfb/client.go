// Package rfb is a small RFB (VNC) client: enough of the protocol to watch a
// local UltraVNC server's screen and send it pointer, key, and clipboard input.
package rfb

import (
	"bufio"
	"crypto/des"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"sync"
	"time"
)

const (
	encRaw         int32 = 0
	encCopyRect    int32 = 1
	encDesktopSize int32 = -223
)

// Client is one RFB connection. Its methods are safe for concurrent use.
type Client struct {
	conn net.Conn
	r    *bufio.Reader
	wmu  sync.Mutex // serialises writes

	mu        sync.Mutex
	cond      *sync.Cond
	fb        *image.RGBA
	name      string
	seq       uint64 // completed FramebufferUpdate count
	clipboard string
	clipSeen  bool
	extended  bool
	clipSeq   uint64
	err       error // set when the reader stops
}

// Dial connects to addr (host:port) and authenticates with password
// (VNC authentication) or none when the server offers it.
func Dial(addr, password string, timeout time.Duration) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	c := &Client{conn: conn, r: bufio.NewReaderSize(conn, 1<<20)}
	c.cond = sync.NewCond(&c.mu)
	conn.SetDeadline(time.Now().Add(timeout))
	if err := c.handshake(password); err != nil {
		conn.Close()
		return nil, err
	}
	conn.SetDeadline(time.Time{})
	go c.readLoop()
	return c, nil
}

func (c *Client) handshake(password string) error {
	var version [12]byte
	if _, err := io.ReadFull(c.r, version[:]); err != nil {
		return fmt.Errorf("read version: %w", err)
	}
	var major, minor int
	if _, err := fmt.Sscanf(string(version[:]), "RFB %03d.%03d\n", &major, &minor); err != nil || major != 3 {
		return fmt.Errorf("unsupported server version %q", version)
	}
	if minor >= 8 {
		minor = 8
	} else if minor >= 7 {
		minor = 7
	} else {
		minor = 3 // 3.4/3.6 (UltraVNC) speak 3.3 semantics
	}
	if _, err := fmt.Fprintf(c.conn, "RFB 003.%03d\n", minor); err != nil {
		return err
	}

	var secType uint8
	if minor == 3 {
		var t uint32
		if err := binary.Read(c.r, binary.BigEndian, &t); err != nil {
			return err
		}
		if t == 0 {
			return fmt.Errorf("server refused: %s", c.readReason())
		}
		secType = uint8(t)
	} else {
		n, err := c.r.ReadByte()
		if err != nil {
			return err
		}
		if n == 0 {
			return fmt.Errorf("server refused: %s", c.readReason())
		}
		types := make([]byte, n)
		if _, err := io.ReadFull(c.r, types); err != nil {
			return err
		}
		for _, t := range types {
			if t == 2 || (t == 1 && secType == 0) {
				secType = t
			}
		}
		if secType == 0 {
			return fmt.Errorf("no supported security type in %v", types)
		}
		if _, err := c.conn.Write([]byte{secType}); err != nil {
			return err
		}
	}

	switch secType {
	case 1:
	case 2:
		var challenge [16]byte
		if _, err := io.ReadFull(c.r, challenge[:]); err != nil {
			return err
		}
		resp, err := vncAuthResponse(password, challenge[:])
		if err != nil {
			return err
		}
		if _, err := c.conn.Write(resp); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported security type %d", secType)
	}
	if secType == 2 || minor == 8 {
		var result uint32
		if err := binary.Read(c.r, binary.BigEndian, &result); err != nil {
			return err
		}
		if result != 0 {
			reason := "authentication failed"
			if minor == 8 {
				reason = c.readReason()
			}
			return errors.New(reason)
		}
	}

	// ClientInit: shared session.
	if _, err := c.conn.Write([]byte{1}); err != nil {
		return err
	}
	var init struct {
		W, H uint16
		PF   [16]byte
		N    uint32
	}
	if err := binary.Read(c.r, binary.BigEndian, &init); err != nil {
		return fmt.Errorf("read ServerInit: %w", err)
	}
	if init.N > 1<<16 {
		return errors.New("server name too long")
	}
	name := make([]byte, init.N)
	if _, err := io.ReadFull(c.r, name); err != nil {
		return err
	}
	c.name = string(name)
	c.fb = image.NewRGBA(image.Rect(0, 0, int(init.W), int(init.H)))

	// 32bpp little-endian true colour: bytes arrive B, G, R, X.
	pf := []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
	encs := []int32{encCopyRect, encRaw, encDesktopSize, encClipboard}
	msg := make([]byte, 4+4*len(encs))
	msg[0] = 2
	binary.BigEndian.PutUint16(msg[2:], uint16(len(encs)))
	for i, e := range encs {
		binary.BigEndian.PutUint32(msg[4+4*i:], uint32(e))
	}
	return c.write(append(pf, msg...))
}

func (c *Client) readReason() string {
	var n uint32
	if binary.Read(c.r, binary.BigEndian, &n) != nil || n > 4096 {
		return "unknown reason"
	}
	b := make([]byte, n)
	io.ReadFull(c.r, b)
	return string(b)
}

// vncAuthResponse encrypts the challenge with DES keyed by the password,
// each key byte bit-reversed as the VNC protocol requires.
func vncAuthResponse(password string, challenge []byte) ([]byte, error) {
	block, err := des.NewCipher(vncKey(password))
	if err != nil {
		return nil, err
	}
	out := make([]byte, 16)
	block.Encrypt(out[:8], challenge[:8])
	block.Encrypt(out[8:], challenge[8:])
	return out, nil
}

func vncKey(password string) []byte {
	key := make([]byte, 8)
	copy(key, password)
	for i, b := range key {
		key[i] = reverseBits(b)
	}
	return key
}

func reverseBits(b byte) byte {
	var r byte
	for i := 0; i < 8; i++ {
		r = r<<1 | b&1
		b >>= 1
	}
	return r
}

// Close ends the connection.
func (c *Client) Close() error { return c.conn.Close() }

// Name is the desktop name the server reported.
func (c *Client) Name() string { return c.name }

// Size is the current framebuffer size.
func (c *Client) Size() (int, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	b := c.fb.Bounds()
	return b.Dx(), b.Dy()
}

func (c *Client) write(b []byte) error {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_, err := c.conn.Write(b)
	return err
}

func (c *Client) readLoop() {
	err := c.readMessages()
	c.mu.Lock()
	c.err = err
	c.cond.Broadcast()
	c.mu.Unlock()
	c.conn.Close()
}

func (c *Client) readMessages() error {
	for {
		t, err := c.r.ReadByte()
		if err != nil {
			return err
		}
		switch t {
		case 0:
			if err := c.readUpdate(); err != nil {
				return err
			}
		case 1: // SetColourMapEntries: not used with true colour, skip.
			var h struct {
				Pad   byte
				First uint16
				N     uint16
			}
			if err := binary.Read(c.r, binary.BigEndian, &h); err != nil {
				return err
			}
			if _, err := c.r.Discard(int(h.N) * 6); err != nil {
				return err
			}
		case 2: // Bell
		case 3:
			if err := c.readCutText(); err != nil {
				return err
			}
		default:
			return fmt.Errorf("unexpected server message type %d", t)
		}
	}
}

func (c *Client) readCutText() error {
	var h struct {
		Pad [3]byte
		N   int32
	}
	if err := binary.Read(c.r, binary.BigEndian, &h); err != nil {
		return err
	}
	if h.N < 0 {
		return c.readExtended(h.N)
	}
	if h.N > 16<<20 {
		return errors.New("clipboard text too large")
	}
	b := make([]byte, h.N)
	if _, err := io.ReadFull(c.r, b); err != nil {
		return err
	}
	runes := make([]rune, len(b)) // Latin-1
	for i, v := range b {
		runes[i] = rune(v)
	}
	c.rememberText(string(runes))
	return nil
}

func (c *Client) readUpdate() error {
	var h struct {
		Pad byte
		N   uint16
	}
	if err := binary.Read(c.r, binary.BigEndian, &h); err != nil {
		return err
	}
	for i := 0; i < int(h.N); i++ {
		var r struct {
			X, Y, W, H uint16
			Enc        int32
		}
		if err := binary.Read(c.r, binary.BigEndian, &r); err != nil {
			return err
		}
		x, y, w, hh := int(r.X), int(r.Y), int(r.W), int(r.H)
		switch r.Enc {
		case encRaw:
			if err := c.readRaw(x, y, w, hh); err != nil {
				return err
			}
		case encCopyRect:
			var src struct{ X, Y uint16 }
			if err := binary.Read(c.r, binary.BigEndian, &src); err != nil {
				return err
			}
			c.mu.Lock()
			copyRect(c.fb, int(src.X), int(src.Y), x, y, w, hh)
			c.mu.Unlock()
		case encDesktopSize:
			c.mu.Lock()
			c.fb = image.NewRGBA(image.Rect(0, 0, w, hh))
			c.mu.Unlock()
		default:
			return fmt.Errorf("unexpected encoding %d", r.Enc)
		}
	}
	c.mu.Lock()
	c.seq++
	c.cond.Broadcast()
	c.mu.Unlock()
	return nil
}

func (c *Client) readRaw(x, y, w, h int) error {
	row := make([]byte, w*4)
	for j := 0; j < h; j++ {
		if _, err := io.ReadFull(c.r, row); err != nil {
			return err
		}
		c.mu.Lock()
		if y+j < c.fb.Rect.Dy() {
			off := c.fb.PixOffset(x, y+j)
			pix := c.fb.Pix[off:]
			for i := 0; i < w && x+i < c.fb.Rect.Dx(); i++ {
				pix[4*i] = row[4*i+2]
				pix[4*i+1] = row[4*i+1]
				pix[4*i+2] = row[4*i]
				pix[4*i+3] = 255
			}
		}
		c.mu.Unlock()
	}
	return nil
}

func copyRect(fb *image.RGBA, sx, sy, dx, dy, w, h int) {
	b := fb.Bounds()
	if sx+w > b.Dx() || dx+w > b.Dx() || sy+h > b.Dy() || dy+h > b.Dy() {
		return
	}
	tmp := make([]byte, w*4)
	order := func(j int) int { return j }
	if dy > sy {
		order = func(j int) int { return h - 1 - j }
	}
	for k := 0; k < h; k++ {
		j := order(k)
		copy(tmp, fb.Pix[fb.PixOffset(sx, sy+j):fb.PixOffset(sx, sy+j)+w*4])
		copy(fb.Pix[fb.PixOffset(dx, dy+j):], tmp)
	}
}

// Capture asks for a full frame and returns a copy of it.
func (c *Client) Capture(timeout time.Duration) (*image.RGBA, error) {
	c.mu.Lock()
	start := c.seq
	b := c.fb.Bounds()
	c.mu.Unlock()

	msg := make([]byte, 10)
	msg[0] = 3
	binary.BigEndian.PutUint16(msg[6:], uint16(b.Dx()))
	binary.BigEndian.PutUint16(msg[8:], uint16(b.Dy()))
	// UltraVNC can serve a cached buffer indefinitely on repeated full
	// requests. An incremental request wakes its desktop change detector.
	if start > 0 {
		incremental := append([]byte(nil), msg...)
		incremental[1] = 1
		for range 4 {
			if err := c.write(incremental); err != nil {
				return nil, err
			}
			time.Sleep(125 * time.Millisecond)
		}
		c.mu.Lock()
		start = c.seq
		c.mu.Unlock()
	}
	if err := c.write(msg); err != nil {
		return nil, err
	}

	deadline := time.Now().Add(timeout)
	timer := time.AfterFunc(timeout, func() {
		c.mu.Lock()
		c.cond.Broadcast()
		c.mu.Unlock()
	})
	defer timer.Stop()
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.seq == start && c.err == nil {
		if time.Now().After(deadline) {
			return nil, errors.New("timed out waiting for the screen")
		}
		c.cond.Wait()
	}
	if c.err != nil {
		return nil, c.err
	}
	out := image.NewRGBA(c.fb.Bounds())
	copy(out.Pix, c.fb.Pix)
	return out, nil
}

// Err reports why the connection ended, or nil while it is open.
func (c *Client) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}
