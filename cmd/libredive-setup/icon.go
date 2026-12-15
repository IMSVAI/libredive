package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
)

// icoFromPNG wraps a PNG in an .ico container, which Windows (Vista and
// later) reads as is. A 256-pixel or larger image is stored with size 0,
// which the format uses for 256.
func icoFromPNG(data []byte) ([]byte, error) {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 {
		return nil, errors.New("empty image")
	}
	side := func(n int) byte {
		if n >= 256 {
			return 0
		}
		return byte(n)
	}
	var out bytes.Buffer
	// ICONDIR: reserved, type 1 (icon), one image.
	_ = binary.Write(&out, binary.LittleEndian, [3]uint16{0, 1, 1})
	// ICONDIRENTRY: width, height, colours, reserved, planes, bits, size, offset.
	out.Write([]byte{side(config.Width), side(config.Height), 0, 0})
	_ = binary.Write(&out, binary.LittleEndian, [2]uint16{1, 32})
	_ = binary.Write(&out, binary.LittleEndian, [2]uint32{uint32(len(data)), 6 + 16})
	out.Write(data)
	return out.Bytes(), nil
}

// scaledPNG is data shrunk to side×side (each pixel the average of those it
// covers), or data itself when it is that small already. Icons are at most
// 256 pixels, and the setup page carries its logo inline.
func scaledPNG(data []byte, side int) ([]byte, error) {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := source.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= side && height <= side {
		return data, nil
	}
	out := image.NewRGBA(image.Rect(0, 0, side, side))
	for y := 0; y < side; y++ {
		top, bottom := y*height/side, max((y+1)*height/side, y*height/side+1)
		for x := 0; x < side; x++ {
			left, right := x*width/side, max((x+1)*width/side, x*width/side+1)
			var r, g, b, a, n uint64
			for sy := top; sy < bottom; sy++ {
				for sx := left; sx < right; sx++ {
					pr, pg, pb, pa := source.At(bounds.Min.X+sx, bounds.Min.Y+sy).RGBA()
					r, g, b, a, n = r+uint64(pr), g+uint64(pg), b+uint64(pb), a+uint64(pa), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n >> 8), uint8(g / n >> 8), uint8(b / n >> 8), uint8(a / n >> 8)})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, out); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
