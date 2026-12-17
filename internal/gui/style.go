package gui

import (
	"fmt"
	"runtime"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// palette holds Momo MyGo's named colour tokens matching design/README.md.
// Views always read from palFor(accent), never raw hex literals.
type palette struct {
	base, pane, border, subtle, hover, tileBg, text, muted s.Color
	accent, onAccent, accentText, tint, tintBorder         s.Color
	success, successBg                                     s.Color
	warn, warnBg, warnBorder                               s.Color
	danger, dangerBg, dangerBorder                         s.Color
	scrim                                                  s.Color
}

var (
	// systemPal follows the desktop's accent color (MyGo blue by default).
	systemPal = palette{
		base:         s.LightDark(s.Hex("#F4F4F5"), s.Hex("#111113")),
		pane:         s.LightDark(s.Hex("#FFFFFF"), s.Hex("#18181B")),
		border:       s.LightDark(s.Hex("#E4E4E7"), s.Hex("#3F3F46")),
		subtle:       s.LightDark(s.Hex("#F4F4F5"), s.Hex("#27272A")),
		hover:        s.Palette.SurfaceHover,
		tileBg:       s.LightDark(s.RGBA(9, 9, 11, 0.045), s.RGBA(255, 255, 255, 0.06)),
		text:         s.LightDark(s.Hex("#18181B"), s.Hex("#FAFAFA")),
		muted:        s.LightDark(s.Hex("#52525B"), s.Hex("#A1A1AA")),
		accent:       s.Palette.Accent,
		onAccent:     s.Palette.AccentText,
		accentText:   s.Palette.Accent,
		tint:         s.Palette.Accent.Alpha(0.12),
		tintBorder:   s.Palette.Accent.Alpha(0.35),
		success:      s.LightDark(s.Hex("#15803D"), s.Hex("#4ADE80")),
		successBg:    s.Palette.Success.Alpha(0.12),
		warn:         s.LightDark(s.Hex("#B45309"), s.Hex("#FBBF24")),
		warnBg:       s.Palette.Warning.Alpha(0.12),
		warnBorder:   s.Palette.Warning.Alpha(0.35),
		danger:       s.LightDark(s.Hex("#B91C1C"), s.Hex("#F87171")),
		dangerBg:     s.Palette.Danger.Alpha(0.10),
		dangerBorder: s.Palette.Danger.Alpha(0.35),
		scrim:        s.RGBA(0, 0, 0, 0.42),
	}

	// peachPal applies the confirmed Momo Peach accent tokens from design/README.md.
	peachPal = palette{
		base:         systemPal.base,
		pane:         systemPal.pane,
		border:       systemPal.border,
		subtle:       systemPal.subtle,
		hover:        systemPal.hover,
		tileBg:       systemPal.tileBg,
		text:         systemPal.text,
		muted:        systemPal.muted,
		accent:       s.LightDark(s.Hex("#E2466D"), s.Hex("#F0627E")),
		onAccent:     s.Hex("#FFFFFF"),
		accentText:   s.LightDark(s.Hex("#B8264F"), s.Hex("#F79AB0")),
		tint:         s.LightDark(s.Hex("#E2466D").Alpha(0.12), s.Hex("#F0627E").Alpha(0.15)),
		tintBorder:   s.LightDark(s.Hex("#E2466D").Alpha(0.35), s.Hex("#F0627E").Alpha(0.38)),
		success:      systemPal.success,
		successBg:    systemPal.successBg,
		warn:         systemPal.warn,
		warnBg:       systemPal.warnBg,
		warnBorder:   systemPal.warnBorder,
		danger:       systemPal.danger,
		dangerBg:     systemPal.dangerBg,
		dangerBorder: systemPal.dangerBorder,
		scrim:        systemPal.scrim,
	}

	brandPeach = s.Hex("#F0627E")
)

// palFor returns the static palette for accent ("peach" or default system).
func palFor(accent string) *palette {
	if accent == accentPeach {
		return &peachPal
	}
	return &systemPal
}

// Layout tokens matching design/README.md and Kyokai / Nextcloud MyGo.
const (
	fontSmall   = 12
	fontBody    = 14
	fontSection = 16
	fontTitle   = 22

	radiusCtl  = 8
	radiusCard = 12
	radiusDlg  = 14

	sidebarW        float32 = 248
	railW           float32 = 56
	sbTopH          float32 = 40
	paneMargin      float32 = 8
	paneHeaderH     float32 = 44
	paneButton      float32 = 28
	navIcon         float32 = 16
	topBarH         float32 = 40
	winButtonW      float32 = 40
	winButtonH      float32 = 30
	winButtonGap    float32 = 4
	winGlyph        float32 = 10
	sheetX          float32 = 64
	sheetTop        float32 = 48
	sheetBottom     float32 = 32
	trafficLightDia float32 = 14
)

var paneRadius = paneCorner(runtime.GOOS)

// paneCorner returns the floating pane's corner radius for goos: 14 pt on
// macOS, 4 pt on Windows and Linux.
func paneCorner(goos string) float32 {
	if goos == "darwin" {
		return 14
	}
	return 4
}

var (
	paneShadow  = s.BoxShadow{Y: 1, Blur: 4, Color: s.RGBA(16, 24, 40, 0.08)}
	sheetShadow = s.BoxShadow{Y: 20, Blur: 60, Color: s.RGBA(0, 0, 0, 0.30)}
)

// posterPalettes holds synthetic abstract poster tones (never real covers).
var posterPalettes = []s.Color{
	s.Hex("#C85A8B"),
	s.Hex("#4F79C8"),
	s.Hex("#3AA58B"),
	s.Hex("#D6834B"),
	s.Hex("#7D67C9"),
	s.Hex("#4C97B8"),
}

func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	icMark        = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"><path d="M12 6.5c-2.6-1.9-6.6-.4-6.8 3.6-.2 3.8 2.9 7.1 6.8 9.2 3.9-2.1 7-5.4 6.8-9.2-.2-4-4.2-5.5-6.8-3.6Z" fill="#fff" opacity=".95"/><path d="M12.2 6.4c.5-2 2.1-3.1 4-3-.3 1.8-1.6 3-3.6 3.1" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	icSidebar     = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>`)
	icPlus        = svg(`<path d="M5 12h14"/><path d="M12 5v14"/>`)
	icSearch      = svg(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
	icHome        = svg(`<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	icFilm        = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M7 3v18M17 3v18M3 7.5h4M17 7.5h4M3 12h18M3 16.5h4M17 16.5h4"/>`)
	icCompass     = svg(`<circle cx="12" cy="12" r="10"/><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"/>`)
	icHeart       = svg(`<path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/>`)
	icHistory     = svg(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>`)
	icInbox       = svg(`<polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>`)
	icFolderTree  = svg(`<path d="M20 10a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-2.5a1 1 0 0 1-.8-.4l-.9-1.2A1 1 0 0 0 15 3h-2a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z"/><path d="M20 21a1 1 0 0 0 1-1v-3a1 1 0 0 0-1-1h-2.9a1 1 0 0 1-.88-.55l-.42-.85a1 1 0 0 0-.92-.6H13a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z"/><path d="M3 5a2 2 0 0 0 2 2h3"/><path d="M3 3v13a2 2 0 0 0 2 2h3"/>`)
	icGlobe       = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>`)
	icDownload    = svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>`)
	icArchive     = svg(`<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	icZap         = svg(`<path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z"/>`)
	icServer      = svg(`<rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><path d="M6 6h.01M6 18h.01"/>`)
	icActivity    = svg(`<path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2"/>`)
	icEye         = svg(`<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/>`)
	icEyeOff      = svg(`<path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/>`)
	icSun         = svg(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>`)
	icMoon        = svg(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	icGear        = svg(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	icPlay        = svg(`<polygon points="6 3 20 12 6 21 6 3"/>`)
	icLock        = svg(`<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>`)
	icClose       = svg(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icExternal    = svg(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	icMonitor     = svg(`<rect width="20" height="14" x="2" y="3" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>`)
	icShield      = svg(`<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>`)
	icArrowLeft   = svg(`<path d="m12 19-7-7 7-7"/><path d="M19 12H5"/>`)
	icChevronR    = svg(`<path d="m9 18 6-6-6-6"/>`)
	icCheck       = svg(`<path d="M20 6 9 17l-5-5"/>`)
	icRefresh     = svg(`<path d="M3 12a9 9 0 0 1 9-9 9.75 9.75 0 0 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/><path d="M21 12a9 9 0 0 1-9 9 9.75 9.75 0 0 1-6.74-2.74L3 16"/><path d="M8 16H3v5"/>`)
	icQrCode      = svg(`<rect width="5" height="5" x="3" y="3" rx="1"/><rect width="5" height="5" x="16" y="3" rx="1"/><rect width="5" height="5" x="3" y="16" rx="1"/><path d="M21 16h-3a2 2 0 0 0-2 2v3"/><path d="M21 21v.01"/><path d="M12 7v3a2 2 0 0 1-2 2H7"/><path d="M3 12h.01"/><path d="M12 3h.01"/><path d="M12 16v.01"/><path d="M16 12h1"/><path d="M21 12v.01"/><path d="M12 21v-1"/>`)
	icStar        = svg(`<path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.123 2.123 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.123 2.123 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.122 2.122 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.122 2.122 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.122 2.122 0 0 0 1.597-1.16z"/>`)
	icStarFilled  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M11.525 2.295a.53.53 0 0 1 .95 0l2.31 4.679a2.123 2.123 0 0 0 1.595 1.16l5.166.756a.53.53 0 0 1 .294.904l-3.736 3.638a2.123 2.123 0 0 0-.611 1.878l.882 5.14a.53.53 0 0 1-.771.56l-4.618-2.428a2.122 2.122 0 0 0-1.973 0L6.396 21.01a.53.53 0 0 1-.77-.56l.881-5.139a2.122 2.122 0 0 0-.611-1.879L2.16 9.795a.53.53 0 0 1 .294-.906l5.165-.755a2.122 2.122 0 0 0 1.597-1.16z"/></svg>`))
	icHeartFilled = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round"><path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/></svg>`))
	icPlayFilled  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><polygon points="6 3 20 12 6 21 6 3"/></svg>`))
	icPause       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor"><rect x="6" y="4" width="4" height="16" rx="1"/><rect x="14" y="4" width="4" height="16" rx="1"/></svg>`))
	icSkipBack    = svg(`<polygon points="19 20 9 12 19 4 19 20"/><line x1="5" x2="5" y1="19" y2="5"/>`)
	icSkipForward = svg(`<polygon points="5 4 15 12 5 20 5 4"/><line x1="19" x2="19" y1="5" y2="19"/>`)
	icSubtitles   = svg(`<path d="M7 13h4"/><path d="M15 13h2"/><path d="M7 17h2"/><path d="M13 17h4"/><rect width="18" height="14" x="3" y="5" rx="2"/>`)
	icRotateCw    = svg(`<path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/>`)
	icUnlock      = svg(`<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 9.9-1"/>`)
	icFingerprint = svg(`<path d="M12 10a2 2 0 0 0-2 2c0 1.02-.1 2.51-.26 4"/><path d="M14 13.12c0 2.38 0 6.38-1 8.88"/><path d="M17.29 21.02c.12-.6.43-2.3.5-3.02"/><path d="M2 12a10 10 0 0 1 18-6"/><path d="M2 16h.01"/><path d="M21.8 16c.2-2 .131-5.354 0-6"/><path d="M5 19.5C5.5 18 6 15 6 12a6 6 0 0 1 .34-2"/><path d="M8.65 22c.21-.66.45-1.32.57-2"/><path d="M9 6.8a6 6 0 0 1 9 5.2v2"/>`)
	icFolder      = svg(`<path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/>`)
	icBell        = svg(`<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>`)
	icInfo        = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 16v-4"/><path d="M12 8h.01"/>`)
	icPower       = svg(`<path d="M12 2v10"/><path d="M18.4 6.6a9 9 0 1 1-12.77.04"/>`)
	icSparkles    = svg(`<path d="M9.937 15.5A2 2 0 0 0 8.5 14.063l-6.135-1.582a.5.5 0 0 1 0-.962L8.5 9.936A2 2 0 0 0 9.937 8.5l1.582-6.135a.5.5 0 0 1 .963 0L14.063 8.5A2 2 0 0 0 15.5 9.937l6.135 1.581a.5.5 0 0 1 0 .964L15.5 14.063a2 2 0 0 0-1.437 1.437l-1.582 6.135a.5.5 0 0 1-.963 0z"/>`)
	icHardDrive   = svg(`<line x1="22" x2="2" y1="12" y2="12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/><line x1="6" x2="6.01" y1="16" y2="16"/><line x1="10" x2="10.01" y1="16" y2="16"/>`)
	icList        = svg(`<path d="M3 12h.01M3 18h.01M3 6h.01M8 12h13M8 18h13M8 6h13"/>`)
	icLink        = svg(`<path d="M10 13a5 5 0 0 0 7.54.54l3-3a5 5 0 0 0-7.07-7.07l-1.72 1.71"/><path d="M14 11a5 5 0 0 0-7.54-.54l-3 3a5 5 0 0 0 7.07 7.07l1.71-1.71"/>`)
	icKey         = svg(`<path d="m15.5 7.5 2.3 2.3a1 1 0 0 0 1.4 0l2.1-2.1a1 1 0 0 0 0-1.4L19 4"/><path d="m21 2-9.6 9.6"/><circle cx="7.5" cy="15.5" r="5.5"/>`)
	icXCircle     = svg(`<circle cx="12" cy="12" r="10"/><path d="m15 9-6 6"/><path d="m9 9 6 6"/>`)
	icSliders     = svg(`<line x1="21" x2="14" y1="4" y2="4"/><line x1="10" x2="3" y1="4" y2="4"/><line x1="21" x2="12" y1="12" y2="12"/><line x1="8" x2="3" y1="12" y2="12"/><line x1="21" x2="16" y1="20" y2="20"/><line x1="12" x2="3" y1="20" y2="20"/><line x1="14" x2="14" y1="2" y2="6"/><line x1="8" x2="8" y1="10" y2="14"/><line x1="16" x2="16" y1="18" y2="22"/>`)
	icTrash       = svg(`<path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/>`)

	winMin   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 5.5h10" stroke="currentColor"/></svg>`))
	winMax   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect x="0.5" y="0.5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg>`))
	winRest  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor"><rect x="0.5" y="2.5" width="7" height="7" rx="1.2"/><path d="M2.5 2.5V1.8A1.3 1.3 0 0 1 3.8 0.5h4.4a1.3 1.3 0 0 1 1.3 1.3v4.4a1.3 1.3 0 0 1-1.3 1.3H7.5"/></svg>`))
	winClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor"/></svg>`))
)

// brandMark draws Momo MyGo's rounded peach badge.
func brandMark(size float32) {
	ui.Box().Style(
		s.Width(size), s.Height(size), s.Radius(size*0.28),
		s.Background(brandPeach), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Icon(icMark).Style(s.Width(size*0.72), s.Height(size*0.72), s.TextColor(s.Hex("#FFFFFF")))
	})
}

// fmtBytes formats a byte count as a concise human-readable size (B/KB/MB/GB/TB).
func fmtBytes(n int64) string {
	if n < 0 {
		n = 0
	}
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	val := float64(n)
	for _, suffix := range []string{"KB", "MB", "GB", "TB"} {
		val /= unit
		if val < unit || suffix == "TB" {
			if val >= 100 {
				return fmt.Sprintf("%.0f %s", val, suffix)
			}
			if val >= 10 {
				return fmt.Sprintf("%.1f %s", val, suffix)
			}
			return fmt.Sprintf("%.2f %s", val, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}

// humanizeToken converts a lowercase snake_case internal token (e.g. "waiting_auth")
// into a readable sentence-cased label ("Waiting auth").
func humanizeToken(raw string) string {
	t := strings.TrimSpace(strings.ReplaceAll(raw, "_", " "))
	if t == "" {
		return ""
	}
	rs := []rune(t)
	rs[0] = unicode.ToUpper(rs[0])
	return string(rs)
}

// deskLabelBtn renders a compact desktop button with an optional leading SVG
// icon and consistent border/padding, preserving accessible label text.
func deskLabelBtn(key string, ic *ui.SVG, label string, bg, fg, border s.Color, fn func()) {
	var bw float32
	if border.IsSet() && border != s.Transparent {
		bw = 1
	}
	ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(30), s.Padding(0, 11), s.Radius(radiusCtl), s.NoShrink(true),
		s.Background(bg), s.BorderWidth(bw), s.BorderColor(border),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			if ic != nil {
				ui.Icon(ic).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg), s.NoWrap(true))
		})
	}).OnClick(fn)
}

// deskSearchBar renders a desktop search input wrapped in a rounded subtle box
// with a leading magnifying-glass icon and an inline clear button.
func (a *App) deskSearchBar(key string, sig *ui.Signal[string], placeholder string, onSubmit func()) {
	p := a.pal()
	ui.Row().Key(key+"-wrap").Style(
		s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0, 10), s.Gap(8),
		s.Align(s.Center), s.Radius(radiusCtl), s.Background(p.subtle),
		s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		ui.Icon(icSearch).Style(s.Width(15), s.Height(15), s.TextColor(p.muted), s.NoShrink(true))
		inp := ui.TextInput(sig).Placeholder(placeholder).Search()
		if onSubmit != nil {
			inp = inp.OnSubmit(onSubmit).OnChange(onSubmit)
		}
		inp.Key(key).Label(placeholder).Style(
			s.Grow(1), s.MinWidth(0), s.Background(s.Transparent),
			s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0, 0),
			s.TextColor(p.text), s.FontSize(13),
		)
		ui.Show(func() bool { return sig.Get() != "" }, func() {
			ui.ButtonBase().Key(key+"-clr").Label("Clear").Style(
				s.Width(20), s.Height(20), s.Radius(10), s.NoShrink(true),
				s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				ui.Icon(icXCircle).Style(s.Width(14), s.Height(14), s.TextColor(p.muted))
			}).OnClick(func() {
				sig.Set("")
				if onSubmit != nil {
					onSubmit()
				}
			})
		})
	})
}
