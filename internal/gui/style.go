package gui

import (
	"runtime"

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
	icMark       = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"><path d="M12 6.5c-2.6-1.9-6.6-.4-6.8 3.6-.2 3.8 2.9 7.1 6.8 9.2 3.9-2.1 7-5.4 6.8-9.2-.2-4-4.2-5.5-6.8-3.6Z" fill="#fff" opacity=".95"/><path d="M12.2 6.4c.5-2 2.1-3.1 4-3-.3 1.8-1.6 3-3.6 3.1" stroke="#fff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"/></svg>`))
	icSidebar    = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M9 3v18"/>`)
	icPlus       = svg(`<path d="M5 12h14"/><path d="M12 5v14"/>`)
	icSearch     = svg(`<circle cx="11" cy="11" r="8"/><path d="m21 21-4.3-4.3"/>`)
	icHome       = svg(`<path d="M15 21v-8a1 1 0 0 0-1-1h-4a1 1 0 0 0-1 1v8"/><path d="M3 10a2 2 0 0 1 .709-1.528l7-5.999a2 2 0 0 1 2.582 0l7 5.999A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>`)
	icFilm       = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M7 3v18M17 3v18M3 7.5h4M17 7.5h4M3 12h18M3 16.5h4M17 16.5h4"/>`)
	icCompass    = svg(`<circle cx="12" cy="12" r="10"/><polygon points="16.24 7.76 14.12 14.12 7.76 16.24 9.88 9.88 16.24 7.76"/>`)
	icHeart      = svg(`<path d="M19 14c1.49-1.46 3-3.21 3-5.5A5.5 5.5 0 0 0 16.5 3c-1.76 0-3 .5-4.5 2-1.5-1.5-2.74-2-4.5-2A5.5 5.5 0 0 0 2 8.5c0 2.3 1.5 4.05 3 5.5l7 7Z"/>`)
	icHistory    = svg(`<path d="M3 12a9 9 0 1 0 9-9 9.75 9.75 0 0 0-6.74 2.74L3 8"/><path d="M3 3v5h5"/><path d="M12 7v5l4 2"/>`)
	icInbox      = svg(`<polyline points="22 12 16 12 14 15 10 15 8 12 2 12"/><path d="M5.45 5.11 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/>`)
	icFolderTree = svg(`<path d="M20 10a1 1 0 0 0 1-1V6a1 1 0 0 0-1-1h-2.5a1 1 0 0 1-.8-.4l-.9-1.2A1 1 0 0 0 15 3h-2a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z"/><path d="M20 21a1 1 0 0 0 1-1v-3a1 1 0 0 0-1-1h-2.9a1 1 0 0 1-.88-.55l-.42-.85a1 1 0 0 0-.92-.6H13a1 1 0 0 0-1 1v5a1 1 0 0 0 1 1Z"/><path d="M3 5a2 2 0 0 0 2 2h3"/><path d="M3 3v13a2 2 0 0 0 2 2h3"/>`)
	icGlobe      = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 2a14.5 14.5 0 0 0 0 20 14.5 14.5 0 0 0 0-20"/><path d="M2 12h20"/>`)
	icDownload   = svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/>`)
	icArchive    = svg(`<rect width="20" height="5" x="2" y="3" rx="1"/><path d="M4 8v11a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8"/><path d="M10 12h4"/>`)
	icZap        = svg(`<path d="M4 14a1 1 0 0 1-.78-1.63l9.9-10.2a.5.5 0 0 1 .86.46l-1.92 6.02A1 1 0 0 0 13 10h7a1 1 0 0 1 .78 1.63l-9.9 10.2a.5.5 0 0 1-.86-.46l1.92-6.02A1 1 0 0 0 11 14z"/>`)
	icServer     = svg(`<rect width="20" height="8" x="2" y="2" rx="2" ry="2"/><rect width="20" height="8" x="2" y="14" rx="2" ry="2"/><path d="M6 6h.01M6 18h.01"/>`)
	icActivity   = svg(`<path d="M22 12h-2.48a2 2 0 0 0-1.93 1.46l-2.35 8.36a.25.25 0 0 1-.48 0L9.24 2.18a.25.25 0 0 0-.48 0l-2.35 8.36A2 2 0 0 1 4.49 12H2"/>`)
	icEye        = svg(`<path d="M2.062 12.348a1 1 0 0 1 0-.696 10.75 10.75 0 0 1 19.876 0 1 1 0 0 1 0 .696 10.75 10.75 0 0 1-19.876 0"/><circle cx="12" cy="12" r="3"/>`)
	icEyeOff     = svg(`<path d="M10.733 5.076a10.744 10.744 0 0 1 11.205 6.575 1 1 0 0 1 0 .696 10.747 10.747 0 0 1-1.444 2.49"/><path d="M14.084 14.158a3 3 0 0 1-4.242-4.242"/><path d="M17.479 17.499a10.75 10.75 0 0 1-15.417-5.151 1 1 0 0 1 0-.696 10.75 10.75 0 0 1 4.446-5.143"/><path d="m2 2 20 20"/>`)
	icSun        = svg(`<circle cx="12" cy="12" r="4"/><path d="M12 2v2M12 20v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2 12h2M20 12h2M6.34 17.66l-1.41 1.41M19.07 4.93l-1.41 1.41"/>`)
	icMoon       = svg(`<path d="M12 3a6 6 0 0 0 9 9 9 9 0 1 1-9-9Z"/>`)
	icGear       = svg(`<path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z"/><circle cx="12" cy="12" r="3"/>`)
	icPlay       = svg(`<polygon points="6 3 20 12 6 21 6 3"/>`)
	icLock       = svg(`<rect width="18" height="11" x="3" y="11" rx="2" ry="2"/><path d="M7 11V7a5 5 0 0 1 10 0v4"/>`)
	icClose      = svg(`<path d="M18 6 6 18"/><path d="m6 6 12 12"/>`)
	icExternal   = svg(`<path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/>`)
	icMonitor    = svg(`<rect width="20" height="14" x="2" y="3" rx="2"/><path d="M8 21h8"/><path d="M12 17v4"/>`)
	icShield     = svg(`<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/>`)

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
