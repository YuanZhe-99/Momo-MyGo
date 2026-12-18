package gui

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func sampleSetupArtLabels(goos string) setupArtLabels {
	device := "This PC"
	switch goos {
	case "darwin":
		device = "This Mac"
	case "linux":
		device = "This Linux PC"
	}
	return setupArtLabels{
		localDrive: "Local drive",
		appTitle:   "Momo MyGo",
		nasFolder:  "NAS folder",
		private:    "Private by default",
		importData: "Import",
		phone:      "Phone",
		otherPC:    "Other PC",
		thisDevice: device,
	}
}

func isFinite32(v float32) bool {
	return !math.IsNaN(float64(v)) && !math.IsInf(float64(v), 0)
}

func imageHasInk(img *image.RGBA) bool {
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y).A > 0 {
				return true
			}
		}
	}
	return false
}

func imageHasContrast(img *image.RGBA) bool {
	b := img.Bounds()
	first := img.RGBAAt(b.Min.X, b.Min.Y)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if img.RGBAAt(x, y) != first {
				return true
			}
		}
	}
	return false
}

func imagesEqual(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	bounds := a.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if a.RGBAAt(x, y) != b.RGBAAt(x, y) {
				return false
			}
		}
	}
	return true
}

func TestComputerModelGeometry(t *testing.T) {
	for _, tc := range []struct {
		goos     string
		wantLogo *ui.SVG
		wantW    float64
		wantH    float64
	}{
		{"darwin", appleLogo, 110, 34},
		{"windows", windowsLogo, 150, 12},
		{"linux", linuxLogo, 150, 12},
		{"freebsd", windowsLogo, 150, 12},
	} {
		t.Run(tc.goos, func(t *testing.T) {
			pb := computerModel(tc.goos)
			if pb.m.logo != tc.wantLogo {
				t.Fatalf("logo mismatch for %s", tc.goos)
			}
			if pb.m.w != tc.wantW || pb.m.h != tc.wantH {
				t.Fatalf("size = (%v, %v), want (%v, %v)", pb.m.w, pb.m.h, tc.wantW, tc.wantH)
			}
			if len(pb.top) != 28 || len(pb.bottom) != 28 {
				t.Fatalf("ring counts = (%d, %d), want (28, 28)", len(pb.top), len(pb.bottom))
			}
			if len(pb.quads) == 0 || len(pb.stops) != len(pb.quads) {
				t.Fatalf("quads=%d stops=%d, want non-empty matching counts", len(pb.quads), len(pb.stops))
			}
			for i := range pb.top {
				if !isFinite32(pb.top[i][0]) || !isFinite32(pb.top[i][1]) || !isFinite32(pb.bottom[i][0]) || !isFinite32(pb.bottom[i][1]) {
					t.Fatalf("non-finite vertex at %d", i)
				}
				if pb.bottom[i][1] <= pb.top[i][1] {
					t.Fatalf("bottom[%d].y=%v is not below top[%d].y=%v", i, pb.bottom[i][1], i, pb.top[i][1])
				}
			}
			for i, q := range pb.quads {
				for j, v := range q {
					if !isFinite32(v[0]) || !isFinite32(v[1]) {
						t.Fatalf("non-finite quad[%d][%d]", i, j)
					}
				}
			}
			prev := float32(-1)
			for i, st := range pb.stops {
				if st.At < 0 || st.At > 1 || st.At < prev {
					t.Fatalf("stop[%d].At=%v out of order (prev=%v)", i, st.At, prev)
				}
				prev = st.At
			}
			if !isFinite32(pb.led[0]) || !isFinite32(pb.led[1]) {
				t.Fatalf("non-finite LED: %v", pb.led)
			}
			// Verify logoT preserves orientation and matches the top-plane basis.
			mt := pb.logoT
			det := mt.A*mt.D - mt.B*mt.C
			if det <= 0 {
				t.Fatalf("logoT determinant = %v, want > 0", det)
			}
			ux := pb.at(10, 0, 0)
			dv := pb.at(0, 0, -10)
			check := func(name string, got, want float32) {
				if math.Abs(float64(got-want)) > 1e-3 {
					t.Errorf("%s = %v, want %v", name, got, want)
				}
			}
			check("logoT.A", mt.A, ux[0]/10)
			check("logoT.B", mt.B, ux[1]/10)
			check("logoT.C", mt.C, dv[0]/10)
			check("logoT.D", mt.D, dv[1]/10)
		})
	}
}

func TestSetupArtSVGsSupported(t *testing.T) {
	for _, tc := range []struct {
		name string
		svg  *ui.SVG
	}{
		{"peach-mark", artPeachMark},
		{"phone", icArtPhone},
		{"apple", appleLogo},
		{"windows", windowsLogo},
		{"linux", linuxLogo},
	} {
		if tc.svg == nil {
			t.Fatalf("%s SVG is nil", tc.name)
		}
		if bad := tc.svg.Unsupported(); len(bad) > 0 {
			t.Errorf("%s SVG has unsupported features: %v", tc.name, bad)
		}
		if !imageHasInk(tc.svg.Image(64, 64, color.White)) {
			t.Errorf("%s SVG rasterized empty", tc.name)
		}
	}
}

func TestTourArtAffinePartsAndScaleColor(t *testing.T) {
	for _, tc := range []struct {
		name       string
		a, b, c, d float64
	}{
		{"identity", 1, 0, 0, 1},
		{"scale-rotate-skew", 1.2, -0.3, 0.45, 0.8},
		{"top-plane", viewX[0] * 1.25, viewY[0] * 1.25, -viewX[1] * 1.25, -viewY[1] * 1.25},
	} {
		sx, sy, skew, turn := affineParts(tc.a, tc.b, tc.c, tc.d)
		m := ui.Scaling(float32(sx), float32(sy)).
			Then(ui.Skewing(float32(skew), 0)).
			Then(ui.Rotation(float32(turn)))
		for _, pair := range []struct {
			k    string
			got  float32
			want float64
		}{
			{"A", m.A, tc.a}, {"B", m.B, tc.b}, {"C", m.C, tc.c}, {"D", m.D, tc.d},
		} {
			if math.Abs(float64(pair.got)-pair.want) > 1e-4 {
				t.Errorf("%s %s = %v, want %v", tc.name, pair.k, pair.got, pair.want)
			}
		}
	}

	got := scaleColor(s.RGBA(100, 200, 50, 0.5), 2)
	if got.R != 200 || got.G != 255 || got.B != 100 || got.A != 128 {
		t.Errorf("scaleColor clamp = %+v, want {200 255 100 128}", got)
	}
	zero := scaleColor(s.RGBA(100, 200, 50, 1), -1)
	if zero.R != 0 || zero.G != 0 || zero.B != 0 || zero.A != 255 {
		t.Errorf("scaleColor floor = %+v, want {0 0 0 255}", zero)
	}

	neg := artPainter{now: time.UnixMilli(-100)}
	if ph := neg.phase(artFlowTime); ph < 0 || ph >= 1 {
		t.Errorf("phase for negative timestamp = %v, want [0, 1)", ph)
	}
	still := artPainter{now: time.UnixMilli(2500), st: setupArtState{still: true}}
	if still.bob() != 0 || still.phase(artBob) != 0 {
		t.Errorf("still painter moved: bob=%v phase=%v", still.bob(), still.phase(artBob))
	}
}

func TestSetupArtDrawsAllVariants(t *testing.T) {
	orig := artPlatform
	t.Cleanup(func() { artPlatform = orig })

	for _, goos := range []string{"darwin", "windows", "linux"} {
		for _, step := range []int{0, 1} {
			for _, dark := range []bool{false, true} {
				for _, still := range []bool{false, true} {
					name := fmt.Sprintf("%s-step%d-dark%v-still%v", goos, step, dark, still)
					t.Run(name, func(t *testing.T) {
						artPlatform = goos
						pal := &systemPal
						if step == 1 && dark {
							pal = &peachPal
						}
						st := setupArtState{
							step:   step,
							labels: sampleSetupArtLabels(goos),
							still:  still,
						}
						tt := ui.NewTester(func() {
							ui.Current().Root().Style(s.Background(pal.base))
							box := ui.Box().Style(s.Width(setupArtW), s.Height(620))
							box.Draw(func(p *ui.Painter, r ui.Rect) {
								drawSetupArt(p, ui.Rect{
									X: r.X + setupArtPad,
									Y: r.Y + setupArtPad,
									W: r.W - 2*setupArtPad,
									H: r.H - 2*setupArtPad,
								}, st, pal)
							})
						}, setupArtW, 620)
						tt.SetDark(dark)
						tt.SetPreferences(ui.Preferences{ReduceMotion: still})
						tt.Frame()
						if !imageHasContrast(tt.Image()) {
							t.Fatal("illustration painted a flat frame")
						}
						if got := tt.FrameRequested(); got == still {
							t.Errorf("FrameRequested() = %v, want %v (still=%v)", got, !still, still)
						}
						if still {
							shoot(t, tt, fmt.Sprintf("tourart-%s-step%d-dark%v", goos, step+1, dark))
						}
					})
				}
			}
		}
	}

	// Empty rect, nil palette, and blank labels must not panic.
	tt := ui.NewTester(func() {
		box := ui.Box().Style(s.Width(100), s.Height(100))
		box.Draw(func(p *ui.Painter, _ ui.Rect) {
			drawSetupArt(p, ui.Rect{}, setupArtState{still: true}, nil)
			drawSetupArt(p, ui.Rect{W: -10, H: 40}, setupArtState{still: true}, nil)
			drawSetupArt(p, ui.Rect{W: 100, H: 100}, setupArtState{still: true}, nil)
		})
	}, 100, 100)
	tt.Frame()
}

func TestSetupArtColumnMotionAndSteps(t *testing.T) {
	orig := artPlatform
	t.Cleanup(func() { artPlatform = orig })
	artPlatform = "windows"

	a, _ := newTestApp(t, false)
	tt := ui.NewTester(func() {
		ui.Current().Root().Style(s.Background(a.pal().base))
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			a.setupArtColumn(func() setupArtLabels {
				return sampleSetupArtLabels(artPlatform)
			})
		})
	}, setupArtW, 640)

	// Reduce Motion: stays at rest across time advances.
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	if tt.FrameRequested() {
		t.Fatal("expected no frame requested under Reduce Motion")
	}
	stillA := tt.Image()
	tt.Advance(artBob / 2)
	tt.Frame()
	stillB := tt.Image()
	if !imagesEqual(stillA, stillB) {
		t.Fatal("illustration changed over time with Reduce Motion enabled")
	}

	// Step transition changes the illustration; addingLibrary pins to step 0.
	a.setupStep = 1
	a.changed()
	tt.Frame()
	step1 := tt.Image()
	if imagesEqual(stillA, step1) {
		t.Fatal("switching from step 0 to step 1 did not change illustration")
	}

	a.addingLibrary = true
	a.changed()
	tt.Frame()
	if !imagesEqual(stillA, tt.Image()) {
		t.Fatal("addingLibrary=true should show step 0 illustration even when setupStep=1")
	}
	a.addingLibrary = false
	a.setupStep = 0
	a.changed()

	// Normal motion: requests frames and advances animation over half a bob cycle.
	tt.SetPreferences(ui.Preferences{ReduceMotion: false})
	tt.Frame()
	if !tt.FrameRequested() {
		t.Fatal("expected animation frame request when Reduce Motion is off")
	}
	movingA := tt.Image()
	tt.Advance(artBob / 2)
	tt.Frame()
	if imagesEqual(movingA, tt.Image()) {
		t.Fatal("illustration did not animate across half a bob cycle")
	}
}
