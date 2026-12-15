package rfb

import (
	"bytes"
	"encoding/binary"
	"image"
	"net"
	"testing"
	"time"
)

type motionConn struct {
	net.Conn
	data bytes.Buffer
}

func (c *motionConn) Write(b []byte) (int, error)      { return c.data.Write(b) }
func (c *motionConn) SetWriteDeadline(time.Time) error { return nil }

func TestPointerPath(t *testing.T) {
	conn := &motionConn{}
	c := &Client{conn: conn, fb: image.NewRGBA(image.Rect(0, 0, 1920, 120))}
	var points []image.Point
	var mask byte
	progress := func(x, y int) {
		data := conn.data.Bytes()
		p := data[len(data)-6:]
		if p[0] != 5 || p[1] != mask || int(binary.BigEndian.Uint16(p[2:])) != x || int(binary.BigEndian.Uint16(p[4:])) != y {
			t.Fatal("overlay differs from RFB", x, y, p)
		}
		points = append(points, image.Pt(x, y))
	}
	if err := c.Glide(0, 0, 1920, 0, progress); err == nil || conn.data.Len() != 0 {
		t.Fatal("invalid destination moved pointer")
	}
	start := time.Now()
	if err := c.Glide(1500, 10, 0, 100, progress); err != nil {
		t.Fatal(err)
	}
	t.Log("1500px glide", len(points), "frames in", time.Since(start))
	if len(points) != 18 || points[8] != image.Pt(750, 55) || points[17] != image.Pt(0, 100) || points[0].X < 1470 || points[16].X > 30 {
		t.Fatal(points)
	}
	for i, p := range points[1:] {
		if p.X > points[i].X || p.Y < points[i].Y {
			t.Fatal(points)
		}
	}
	conn.data.Reset()
	points = nil
	mask = ButtonLeft
	if err := c.DragWithProgress(0, 100, 600, 10, mask, 6, 0, progress); err != nil {
		t.Fatal(err)
	}
	wire := conn.data.Bytes()
	if len(points) != 6 || points[5] != image.Pt(600, 10) || len(wire) != 9*6 || wire[1] != 0 || wire[7] != ButtonLeft || !bytes.Equal(wire[len(wire)-6:], pointerEvent(nil, 600, 10, 0)) {
		t.Fatal(points, wire)
	}
}
