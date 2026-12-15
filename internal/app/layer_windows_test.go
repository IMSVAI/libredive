package app

import (
	"image"
	"image/color"
	"image/draw"
	"runtime"
	"testing"
)

func TestLayerPixels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	preview := image.NewRGBA(image.Rect(0, 0, 440, 240))
	for _, bg := range []int{0, 1} {
		offset := bg * 220
		shade := uint8(24 + 220*bg)
		draw.Draw(preview, image.Rect(offset, 0, offset+220, 240), image.NewUniform(color.Gray{Y: shade}), image.Point{}, draw.Src)
	}
	for _, dpi := range []int{96, 144, 192} {
		for _, kind := range []string{"icon", "cursor", "caption"} {
			o := createOverlay(dpi, nil, "TestLayer"+kind)
			if o.hwnd == 0 {
				t.Fatal("create", kind)
			}
			w, h := int(o.px(32)), int(o.px(32))
			x, y := 124, 30
			switch kind {
			case "icon":
				o.iconOnly = true
				w, h = int(o.px(64)), int(o.px(64))
				x, y = 18, 14
			case "caption":
				o.text = "Listening…"
				w, h = o.measure(int(o.px(240)))
				x, y = 14, 128
			}
			if !o.prepare(w, h) || !o.present() {
				o.destroy()
				t.Fatal("layer", kind, dpi)
			}
			img := image.NewRGBA(image.Rect(0, 0, w, h))
			edges := 0
			for i, p := range o.surface.pixels {
				a, r, g, b := byte(p>>24), byte(p>>16), byte(p>>8), byte(p)
				if max(r, g, b) > a {
					t.Fatalf("%s invalid premultiplication %08x", kind, p)
				}
				if a > 0 && a < 255 {
					edges++
					if int(min(r, b))-int(g) > int(a)/3 {
						t.Fatalf("pink edge %s %08x", kind, p)
					}
				}
				img.SetRGBA(i%w, i/w, color.RGBA{r, g, b, a})
			}
			if edges == 0 || o.surface.pixels[0] != 0 {
				t.Fatalf("%s lacks transparent edge", kind)
			}
			if kind == "cursor" {
				tip := cursorHotspot(w)
				if img.RGBAAt(tip.X, tip.Y).A < 200 {
					t.Fatal("hotspot", dpi)
				}
			}
			if dpi == 144 {
				for _, offset := range []int{0, 220} {
					draw.Draw(preview, img.Bounds().Add(image.Pt(offset+x, y)), img, image.Point{}, draw.Over)
				}
			}
			o.destroy()
		}
	}
	// Check the composited outline on the dark side and fill on the light side.
	for _, offset := range []int{0, 220} {
		light, dark := 0, 0
		for y := 30; y < 78; y++ {
			for x := 124; x < 172; x++ {
				c := preview.RGBAAt(x+offset, y)
				if c.R > 200 {
					light++
				}
				if c.R < 40 {
					dark++
				}
			}
		}
		if light < 25 || dark < 25 {
			t.Fatal("cursor contrast", offset, light, dark)
		}
	}
}
