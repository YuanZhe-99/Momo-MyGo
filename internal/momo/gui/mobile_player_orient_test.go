package gui

import (
	"context"
	"io"
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/androidhost"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
)

type fakeAndroidHost struct {
	orientations     []string
	immersive        []bool
	brightness       []int
	nodeID           string
	onConverged      func(string)
	linksJSON        string
	closeBridgeCalls int
}

type noopCloser struct{}

func (noopCloser) Close() error { return nil }

// SystemBrightness supplies a mid-range start for vertical swipes.
func (f *fakeAndroidHost) SystemBrightness() int { return 50 }

// SetWindowBrightness records the window override and its reset.
func (f *fakeAndroidHost) SetWindowBrightness(v int) { f.brightness = append(f.brightness, v) }

func (f *fakeAndroidHost) Info() (androidhost.DeviceInfo, error) {
	return androidhost.DeviceInfo{SDK: 35}, nil
}
func (f *fakeAndroidHost) DynamicPalette() androidhost.MaterialPalette {
	return androidhost.MaterialPalette{}
}
func (f *fakeAndroidHost) Decoders() []androidhost.DecoderCap               { return nil }
func (f *fakeAndroidHost) WatchPosture(func(androidhost.Posture)) io.Closer { return nil }
func (f *fakeAndroidHost) MasterKey(string, string) string                  { return "" }
func (f *fakeAndroidHost) AuthenticateDevice(context.Context, string, string) (bool, error) {
	return true, nil
}
func (f *fakeAndroidHost) ScanQRCode(context.Context, string) (string, error) { return "", nil }
func (f *fakeAndroidHost) SetOrientation(mode string)                         { f.orientations = append(f.orientations, mode) }
func (f *fakeAndroidHost) SetImmersive(enabled bool)                          { f.immersive = append(f.immersive, enabled) }
func (f *fakeAndroidHost) ResolveNodeID() (string, error)                     { return f.nodeID, nil }
func (f *fakeAndroidHost) WatchNodeID(fn func(string)) io.Closer {
	f.onConverged = fn
	return noopCloser{}
}
func (f *fakeAndroidHost) OpenBridgeFD(int) (int, error) { return -1, io.EOF }
func (f *fakeAndroidHost) CloseBridge()                  { f.closeBridgeCalls++ }
func (f *fakeAndroidHost) LinkSnapshotsJSON() string     { return f.linksJSON }

func TestMobilePlayerAutoOrientationAndCutoutBleed(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, false)
	host := &fakeAndroidHost{}
	ms := a.ensureMobile()
	ms.host = &mobileHost{Host: host}
	ms.playing = true
	a.mobile = ms

	// 1. Auto-rotate matches aspect ratio and respects manual override until exit/new video.
	a.setMobileImmersive(true)
	a.applyMobileVideoOrientation(1920, 1080)
	if len(host.orientations) != 1 || host.orientations[0] != "landscape" || !ms.landscape {
		t.Fatalf("expected landscape for 1920x1080, got %v (landscape=%v)", host.orientations, ms.landscape)
	}
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, VideoWidth: 1080, VideoHeight: 1920})
	if len(host.orientations) != 2 || host.orientations[1] != "portrait" || ms.landscape {
		t.Fatalf("expected portrait for 1080x1920, got %v (landscape=%v)", host.orientations, ms.landscape)
	}
	// Manual toggle locks out subsequent automatic updates for the same video.
	a.setMobileOrientation("landscape", true)
	a.handleMobilePlaybackUpdate(androidhost.PlaybackUpdate{Playing: true, VideoWidth: 1080, VideoHeight: 1920})
	if host.orientations[len(host.orientations)-1] != "landscape" || !ms.orientLocked {
		t.Fatalf("expected manual lock to stay landscape, got %v", host.orientations)
	}
	// Exiting via mobileBack restores orientation to auto and exits immersive cutout mode.
	a.mobileBack()
	if host.orientations[len(host.orientations)-1] != "auto" || ms.landscape || ms.orientLocked {
		t.Fatalf("expected auto orientation after exit, got %v (locked=%v)", host.orientations, ms.orientLocked)
	}
	if len(host.immersive) < 2 || !host.immersive[0] || host.immersive[len(host.immersive)-1] {
		t.Fatalf("expected immersive [true, false], got %v", host.immersive)
	}

	// Starting a new video uses candidate dimensions immediately and resets orientLocked.
	a.startMobilePlayback(resolver.Candidate{
		MediaID:   identity.NewLocalMediaID(),
		EditionID: identity.NewEditionID(),
		FileID:    identity.NewFileID(),
		Width:     1080,
		Height:    1920,
	})
	if host.orientations[len(host.orientations)-1] != "portrait" || !ms.immersive || ms.orientLocked {
		t.Fatalf("expected portrait + immersive on new vertical video, orient=%v immersive=%v locked=%v", host.orientations, ms.immersive, ms.orientLocked)
	}

	// 2. Player bleed covers the full physical window including cutout insets,
	// while the HUD back button stays clear of the left/top cutout.
	tt := ui.NewTester(a.MobileView, 844, 390)
	tt.SetLocale("en")
	tt.SetInsets(24, 44, 20, 48)
	tt.Frame()
	en := L.In("en")
	tapRect, ok := tt.Find(en.MobPlayerToggleControls())
	if !ok {
		t.Fatal("mob-pl-tap missing")
	}
	if tapRect.X != 0 || tapRect.Y != 0 || tapRect.W != 844 || tapRect.H != 390 {
		t.Fatalf("expected mob-pl-tap full bleed (0,0,844,390), got %+v", tapRect)
	}
	backRect, ok := tt.Find(en.ActionBack())
	if !ok {
		t.Fatal("mob-pl-back missing")
	}
	if backRect.X < 48 || backRect.Y < 24 {
		t.Fatalf("expected back button padded clear of cutout (left=48,top=24), got %+v", backRect)
	}
}
