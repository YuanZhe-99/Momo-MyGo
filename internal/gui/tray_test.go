package gui

import (
	"bytes"
	"image/color"
	"image/png"
	"runtime"
	"testing"
)

func TestTrayIconPNG(t *testing.T) {
	if got, want := trayIconPNG(), trayIconPNGForOS(runtime.GOOS); !bytes.Equal(got, want) {
		t.Fatalf("trayIconPNG() differs from trayIconPNGForOS(%q)", runtime.GOOS)
	}

	cases := []struct {
		goos      string
		wantSize  int
		minMargin int
	}{
		{goos: "darwin", wantSize: 36, minMargin: 2},
		{goos: "windows", wantSize: 48, minMargin: 3},
		{goos: "linux", wantSize: 48, minMargin: 3},
	}

	for _, tc := range cases {
		t.Run(tc.goos, func(t *testing.T) {
			raw := trayIconPNGForOS(tc.goos)
			if len(raw) == 0 {
				t.Fatal("tray icon PNG is empty")
			}
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("decode tray icon PNG: %v", err)
			}
			b := img.Bounds()
			w, h := b.Dx(), b.Dy()
			if w != tc.wantSize || h != tc.wantSize {
				t.Fatalf("size = %dx%d, want %dx%d", w, h, tc.wantSize, tc.wantSize)
			}
			if w < 32 || h < 32 {
				t.Fatalf("size = %dx%d, want at least 32x32", w, h)
			}

			var opaque, antiAliased, nonBlack int
			for y := range h {
				for x := range w {
					c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
					inMargin := x < tc.minMargin || x >= w-tc.minMargin || y < tc.minMargin || y >= h-tc.minMargin
					if inMargin && c.A != 0 {
						t.Fatalf("margin pixel (%d,%d) alpha = %d, want 0", x, y, c.A)
					}
					if c.A == 255 {
						opaque++
					} else if c.A > 0 {
						antiAliased++
					}
					if c.A > 0 && (c.R != 0 || c.G != 0 || c.B != 0) {
						nonBlack++
					}
				}
			}

			if opaque == 0 {
				t.Fatal("tray icon contains no fully opaque glyph pixels")
			}
			if antiAliased < 100 {
				t.Fatalf("intermediate alpha pixels (1..254) = %d, want >= 100 for smooth anti-aliasing", antiAliased)
			}
			if nonBlack != 0 {
				t.Fatalf("template icon has %d non-black visible pixels; MyGo template tinting expects #000000 ink", nonBlack)
			}

			// Verify the twin leaves remain clearly separated across the vertical
			// centerline and detached from the peach body beneath them.
			midX := w / 2
			leafTop := h / 8
			leafBot := h / 4
			for y := leafTop; y <= leafBot; y++ {
				if c := color.NRGBAModel.Convert(img.At(b.Min.X+midX, b.Min.Y+y)).(color.NRGBA); c.A > 16 {
					t.Fatalf("twin-leaf gap closed at (%d,%d): alpha = %d", midX, y, c.A)
				}
			}
			// Verify the curved crease cutout punctures the peach interior.
			creaseCleared := false
			for y := h * 5 / 12; y <= h*8/12; y++ {
				for x := w * 11 / 24; x <= w*15/24; x++ {
					if c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA); c.A == 0 {
						creaseCleared = true
						break
					}
				}
				if creaseCleared {
					break
				}
			}
			if !creaseCleared {
				t.Fatal("expected transparent curved-crease cutout inside peach silhouette")
			}
		})
	}
}
