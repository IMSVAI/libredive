package app

import (
	_ "embed"
	"image"

	"golang.org/x/image/draw"
	"golang.org/x/image/vector"
)

//go:embed icon.png
var diverPNG []byte

// The rounded black tip on the first quadratic is near (12,8) in the
// operator's 96-unit viewBox. Use the pixel containing it, excluding stroke.
func cursorHotspot(size int) image.Point { return image.Pt(12*size/96, 8*size/96) }

// Exact download.svg path, with the outer half of its 8-unit white round
// stroke visible behind the black fill. Supersample before scaling to DPI.
func drawAgentArrow(dst *image.RGBA) {
	const n = 192
	mask := image.NewAlpha(image.Rect(0, 0, n, n))
	v := vector.NewRasterizer(n, n)
	v.MoveTo(24, 20)
	v.QuadTo(22, 12, 30, 16)
	v.LineTo(156, 96)
	v.QuadTo(164, 102, 154, 104)
	v.LineTo(98, 112)
	v.LineTo(66, 162)
	v.QuadTo(60, 170, 58, 160)
	v.ClosePath()
	v.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})
	src := image.NewRGBA(mask.Bounds())
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fill := mask.AlphaAt(x, y).A
			if fill == 0 {
				continue
			}
			for dy := -8; dy <= 8; dy++ {
				for dx := -8; dx <= 8; dx++ {
					if dx*dx+dy*dy > 64 || !image.Pt(x+dx, y+dy).In(src.Bounds()) {
						continue
					}
					i := src.PixOffset(x+dx, y+dy)
					if fill > src.Pix[i+3] {
						for j := 0; j < 4; j++ {
							src.Pix[i+j] = fill
						}
					}
				}
			}
		}
	}
	draw.DrawMask(src, src.Bounds(), image.Black, image.Point{}, mask, image.Point{}, draw.Over)
	draw.BiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
}
