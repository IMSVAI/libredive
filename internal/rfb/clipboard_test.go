package rfb

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"testing"
)

func TestClipboard(t *testing.T) {
	msg, err := provide("한글\n🚀")
	if err != nil {
		t.Fatal(err)
	}
	if msg[0] != 6 || int(int32(binary.BigEndian.Uint32(msg[4:]))) != 8-len(msg) || binary.BigEndian.Uint32(msg[8:]) != 0x10000001 {
		t.Fatal("header")
	}
	z, err := zlib.NewReader(bytes.NewReader(msg[12:]))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	raw, err := io.ReadAll(z)
	if err != nil || string(raw[4:]) != "한글\r\n🚀\x00" || int(binary.BigEndian.Uint32(raw)) != len(raw)-4 {
		t.Fatal("wire text")
	}
	got, err := decodeText(msg[12:])
	if err != nil || got != "한글\n🚀" {
		t.Fatal(got, err)
	}
	if _, err = decodeText(msg[12 : len(msg)-1]); err == nil {
		t.Fatal("truncated stream")
	}
	if _, err = provide("x\x00y"); err == nil {
		t.Fatal("embedded NUL")
	}
}
