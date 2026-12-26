package gui

import (
	"fmt"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-UI/reactive"
	"github.com/YuanZhe-99/MyGo-UI/theme"
	"runtime"
	"strings"
	"unicode"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// palette holds Momo MyGo's named colour tokens matching design/momo.css v0.2.
// Views always read from palFor(accent), never raw hex literals.
type palette struct {
	base, pane, surface, surface2                  s.Color
	border, borderStrong, hairline                 s.Color
	subtle, hover, tileBg, selected, segOn         s.Color
	text, muted, faint                             s.Color
	accent, onAccent, accentText, tint, tintBorder s.Color
	success, successDot, successBg                 s.Color
	warn, warnDot, warnBg, warnBorder              s.Color
	danger, dangerDot, dangerBg, dangerBorder      s.Color
	scrim                                          s.Color
}

// baseColorForOS returns the window backdrop token for goos (slightly cooler on
// macOS sidebar vibrancy than Windows/Linux Mica).
func baseColorForOS(goos string) s.Color {
	return theme.BaseColor(goos)
}

var (
	// systemPal follows Momo MyGo's default zinc + system-blue v0.2 tokens with
	// WCAG AA dark-mode accent text (#93C5FD) and translucent hairline layering.
	systemPal = palette{
		base:         baseColorForOS(runtime.GOOS),
		pane:         s.LightDark(s.Hex("#FFFFFF"), s.Hex("#18181B")),
		surface:      s.LightDark(s.Hex("#F7F7F8"), s.Hex("#202024")),
		surface2:     s.LightDark(s.Hex("#EFEFF2"), s.Hex("#2A2A30")),
		border:       s.LightDark(s.RGBA(24, 24, 27, 0.11), s.RGBA(255, 255, 255, 0.095)),
		borderStrong: s.LightDark(s.RGBA(24, 24, 27, 0.18), s.RGBA(255, 255, 255, 0.16)),
		hairline:     s.LightDark(s.RGBA(24, 24, 27, 0.075), s.RGBA(255, 255, 255, 0.065)),
		subtle:       s.LightDark(s.Hex("#F7F7F8"), s.Hex("#202024")),
		hover:        s.LightDark(s.RGBA(24, 24, 27, 0.048), s.RGBA(255, 255, 255, 0.065)),
		tileBg:       s.LightDark(s.RGBA(24, 24, 27, 0.05), s.RGBA(255, 255, 255, 0.065)),
		selected:     s.LightDark(s.Hex("#FFFFFF"), s.RGBA(255, 255, 255, 0.095)),
		segOn:        s.LightDark(s.Hex("#FFFFFF"), s.Hex("#3A3A42")),
		text:         s.LightDark(s.Hex("#18181B"), s.Hex("#FAFAFA")),
		muted:        s.LightDark(s.Hex("#52525B"), s.Hex("#A1A1AA")),
		faint:        s.LightDark(s.Hex("#71717A"), s.Hex("#84848E")),
		accent:       s.LightDark(s.Hex("#2563EB"), s.Hex("#3B82F6")),
		onAccent:     s.Hex("#FFFFFF"),
		accentText:   s.LightDark(s.Hex("#1D4ED8"), s.Hex("#93C5FD")),
		tint:         s.LightDark(s.RGBA(37, 99, 235, 0.10), s.RGBA(59, 130, 246, 0.20)),
		tintBorder:   s.LightDark(s.RGBA(37, 99, 235, 0.28), s.RGBA(147, 197, 253, 0.34)),
		success:      s.LightDark(s.Hex("#15803D"), s.Hex("#6EE7A0")),
		successDot:   s.LightDark(s.Hex("#16A34A"), s.Hex("#22C55E")),
		successBg:    s.LightDark(s.RGBA(22, 163, 74, 0.11), s.RGBA(34, 197, 94, 0.16)),
		warn:         s.LightDark(s.Hex("#B45309"), s.Hex("#FCD34D")),
		warnDot:      s.LightDark(s.Hex("#D97706"), s.Hex("#F59E0B")),
		warnBg:       s.LightDark(s.RGBA(217, 119, 6, 0.10), s.RGBA(245, 158, 11, 0.15)),
		warnBorder:   s.LightDark(s.RGBA(217, 119, 6, 0.34), s.RGBA(252, 211, 77, 0.34)),
		danger:       s.LightDark(s.Hex("#B91C1C"), s.Hex("#FCA5A5")),
		dangerDot:    s.LightDark(s.Hex("#DC2626"), s.Hex("#EF4444")),
		dangerBg:     s.LightDark(s.RGBA(220, 38, 38, 0.09), s.RGBA(239, 68, 68, 0.16)),
		dangerBorder: s.LightDark(s.RGBA(220, 38, 38, 0.32), s.RGBA(252, 165, 165, 0.34)),
		scrim:        s.LightDark(s.RGBA(0, 0, 0, 0.38), s.RGBA(0, 0, 0, 0.58)),
	}

	// peachPal applies the Momo Peach accent tokens from design/momo.css v0.2
	// with WCAG AA dark-mode accent text (#FBCFE0).
	peachPal = palette{
		base:         systemPal.base,
		pane:         systemPal.pane,
		surface:      systemPal.surface,
		surface2:     systemPal.surface2,
		border:       systemPal.border,
		borderStrong: systemPal.borderStrong,
		hairline:     systemPal.hairline,
		subtle:       systemPal.subtle,
		hover:        systemPal.hover,
		tileBg:       systemPal.tileBg,
		selected:     systemPal.selected,
		segOn:        systemPal.segOn,
		text:         systemPal.text,
		muted:        systemPal.muted,
		faint:        systemPal.faint,
		accent:       s.LightDark(s.Hex("#E2466D"), s.Hex("#F0627E")),
		onAccent:     s.Hex("#FFFFFF"),
		accentText:   s.LightDark(s.Hex("#B8264F"), s.Hex("#FBCFE0")),
		tint:         s.LightDark(s.RGBA(226, 70, 109, 0.11), s.RGBA(240, 98, 126, 0.22)),
		tintBorder:   s.LightDark(s.RGBA(226, 70, 109, 0.30), s.RGBA(251, 207, 224, 0.34)),
		success:      systemPal.success,
		successDot:   systemPal.successDot,
		successBg:    systemPal.successBg,
		warn:         systemPal.warn,
		warnDot:      systemPal.warnDot,
		warnBg:       systemPal.warnBg,
		warnBorder:   systemPal.warnBorder,
		danger:       systemPal.danger,
		dangerDot:    systemPal.dangerDot,
		dangerBg:     systemPal.dangerBg,
		dangerBorder: systemPal.dangerBorder,
		scrim:        systemPal.scrim,
	}

	brandPeach  = s.Hex("#F0627E")
	brandPeach2 = s.Hex("#FFB38A")
)

// palFor returns the static palette for accent ("peach" or default system).
func palFor(accent string) *palette {
	if accent == accentPeach {
		return &peachPal
	}
	return &systemPal
}

// desktopUITheme builds a single light or dark *ui.Theme derived from base so
// built-in MyGo controls (Switch, Select, TextInput, Slider, focus rings)
// inherit Momo MyGo's v0.2 neutrals and active accent.
func desktopUITheme(base *ui.Theme, dark bool, accent string) *ui.Theme {
	r := *base
	r.DisabledOpacity = 0.42
	r.Radius = radiusCtl
	if dark {
		r.Background = s.Hex("#18181B")
		r.Surface = s.Hex("#202024")
		r.SurfaceHover = s.Hex("#2A2A30")
		r.SurfacePressed = s.Hex("#32323A")
		r.Border = s.RGBA(255, 255, 255, 0.095)
		r.BorderStrong = s.RGBA(255, 255, 255, 0.16)
		r.Text = s.Hex("#FAFAFA")
		r.TextMuted = s.Hex("#A1A1AA")
		r.Success = s.Hex("#22C55E")
		r.Warning = s.Hex("#F59E0B")
		r.Danger = s.Hex("#EF4444")
	} else {
		r.Background = s.Hex("#FFFFFF")
		r.Surface = s.Hex("#F7F7F8")
		r.SurfaceHover = s.Hex("#EFEFF2")
		r.SurfacePressed = s.Hex("#E4E4E7")
		r.Border = s.RGBA(24, 24, 27, 0.11)
		r.BorderStrong = s.RGBA(24, 24, 27, 0.18)
		r.Text = s.Hex("#18181B")
		r.TextMuted = s.Hex("#52525B")
		r.Success = s.Hex("#16A34A")
		r.Warning = s.Hex("#D97706")
		r.Danger = s.Hex("#DC2626")
	}
	if accent == accentPeach {
		if dark {
			r.Accent = s.Hex("#F0627E")
			r.AccentHover = s.Hex("#F47B93")
			r.AccentPressed = s.Hex("#E2466D")
			r.Selection = s.RGBA(240, 98, 126, 0.36)
			r.Focus = s.RGBA(251, 207, 224, 0.55)
		} else {
			r.Accent = s.Hex("#E2466D")
			r.AccentHover = s.Hex("#CC355B")
			r.AccentPressed = s.Hex("#B8264F")
			r.Selection = s.RGBA(226, 70, 109, 0.24)
			r.Focus = s.RGBA(226, 70, 109, 0.50)
		}
		r.AccentText = s.Hex("#FFFFFF")
	}
	return &r
}

// applyDesktopThemes installs Momo MyGo's light and dark themes on c so
// built-in controls follow accent ("peach" or default system blue).
// Side effects: calls c.SetThemes for the current window context.
func applyDesktopThemes(accent string) {
	c := ui.Current()
	if c == nil {
		return
	}
	c.SetThemes(
		desktopUITheme(ui.LightTheme(), false, accent),
		desktopUITheme(ui.DarkTheme(), true, accent),
	)
}

// syncedSignal creates a *ui.Signal[T] initialized without subscribing the
// enclosing scope and keeps it updated whenever read's reactive dependencies
// change, skipping writes when the value is unchanged.
// Notes: read should access at least one reactive source (signal/memo/reader)
// so MyGo's static-watch diagnostic is not triggered.
func syncedSignal[T comparable](read func() T) *ui.Signal[T] {
	return reactive.SyncedSignal(read)
}

// Layout tokens matching design/momo.css v0.2 and Kyokai / Nextcloud MyGo.
const (
	fontSmall   = 12
	fontBody    = 14
	fontSection = 16
	fontTitle   = 22

	radiusCtl  = 8
	radiusCard = 12
	radiusDlg  = 14

	sidebarW        float32 = 244
	railW           float32 = 56
	railWMac        float32 = 82
	sbTopH          float32 = 50
	paneMargin      float32 = 8
	paneHeaderH     float32 = 48
	paneButton      float32 = 28
	navIcon         float32 = 16
	topBarH         float32 = 44
	topBarHMac      float32 = 48
	winButtonW      float32 = 40
	winButtonH      float32 = 30
	winButtonGap    float32 = 4
	winGlyph        float32 = 10
	sheetX          float32 = 64
	sheetTop        float32 = 44
	sheetBottom     float32 = 30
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
	paneShadow  = s.BoxShadow{Y: 1, Blur: 3, Color: s.RGBA(16, 24, 40, 0.08)}
	segOnShadow = s.BoxShadow{Y: 1, Blur: 2, Color: s.RGBA(0, 0, 0, 0.14)}
	sheetShadow = s.BoxShadow{Y: 14, Blur: 38, Color: s.RGBA(0, 0, 0, 0.36)}
)

// posterPalettes holds 10 synthetic abstract poster tones matching
// design/frame.js (never real covers).
var posterPalettes = []s.Color{
	s.Hex("#E6677B"),
	s.Hex("#4F79C8"),
	s.Hex("#3AA58B"),
	s.Hex("#D6834B"),
	s.Hex("#7D67C9"),
	s.Hex("#C85A8B"),
	s.Hex("#4C97B8"),
	s.Hex("#879B58"),
	s.Hex("#B86958"),
	s.Hex("#5A758E"),
}

func svg(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + body + `</svg>`))
}

var (
	// icMark is the twin-leaf, curved-crease Momo peach silhouette matching
	// design/frame.js peachPaths and tourart.go artPeachMark.
	icMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"><path fill-rule="evenodd" d="M12 8.9 C10.3 6.8 6.5 7.0 4.9 9.9 C3.3 12.8 4.4 16.7 7.6 19.3 C9.2 20.6 10.9 21.5 12 22.0 C13.1 21.5 14.8 20.6 16.4 19.3 C19.6 16.7 20.7 12.8 19.1 9.9 C17.5 7.0 13.7 6.8 12 8.9 Z M12.2 10.3 C13.7 11.4 14.3 13.1 13.8 15.0 C13.6 15.5 13.0 15.6 12.7 15.2 C12.5 14.9 12.5 14.6 12.6 14.2 C12.9 13.0 12.5 11.9 11.6 11.2 C11.3 10.9 11.4 10.3 11.8 10.2 C12.0 10.1 12.1 10.2 12.2 10.3 Z" fill="currentColor"/><path d="M12.5 5.9 C12.8 3.5 15.1 2.2 17.8 2.5 C17.3 4.9 15.2 6.2 12.5 5.9 Z" fill="currentColor"/><path d="M11.3 6.1 C9.1 6.3 7.3 5.2 6.9 3.3 C9.2 3.1 11.0 4.2 11.3 6.1 Z" fill="currentColor"/></svg>`))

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
	icRefreshCw   = icRefresh
	icSync        = icRefresh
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

	// v0.2 Lucide line icons (ISC) and outlined ±10 s player transport icons
	// (vector paths avoid font-metric variance at 16-20 px).
	icRewind10      = svg(`<path d="M3 12a9 9 0 1 0 3-6.7L3 8"/><path d="M3 3v5h5"/><path d="M8.4 11.2 9.7 10v5.5"/><rect x="12" y="10" width="3.5" height="5.5" rx="1.75"/>`)
	icForward10     = svg(`<path d="M21 12a9 9 0 1 1-3-6.7L21 8"/><path d="M21 3v5h-5"/><path d="M8.4 11.2 9.7 10v5.5"/><rect x="12" y="10" width="3.5" height="5.5" rx="1.75"/>`)
	icLaptop        = svg(`<path d="M20 16V7a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v9m16 0H4m16 0 1.28 2.55a1 1 0 0 1-.9 1.45H3.62a1 1 0 0 1-.9-1.45L4 16"/>`)
	icSmartphone    = svg(`<rect width="14" height="20" x="5" y="2" rx="2" ry="2"/><path d="M12 18h.01"/>`)
	icAlertTriangle = svg(`<path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3"/><path d="M12 9v4"/><path d="M12 17h.01"/>`)
	icShieldAlert   = svg(`<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="M12 8v4"/><path d="M12 16h.01"/>`)
	icShieldCheck   = svg(`<path d="M20 13c0 5-3.5 7.5-7.66 8.95a1 1 0 0 1-.67-.01C7.5 20.5 4 18 4 13V6a1 1 0 0 1 1-1c2 0 4.5-1.2 6.24-2.72a1.17 1.17 0 0 1 1.52 0C14.51 3.81 17 5 19 5a1 1 0 0 1 1 1z"/><path d="m9 12 2 2 4-4"/>`)
	icArrowRight    = svg(`<path d="M5 12h14"/><path d="m12 5 7 7-7 7"/>`)
	icArrowUp       = svg(`<path d="m5 12 7-7 7 7"/><path d="M12 19V5"/>`)
	icArrowDown     = svg(`<path d="M12 5v14"/><path d="m19 12-7 7-7-7"/>`)
	icChevronDown   = svg(`<path d="m6 9 6 6 6-6"/>`)
	icCircleCheck   = svg(`<circle cx="12" cy="12" r="10"/><path d="m9 12 2 2 4-4"/>`)
	icClock         = svg(`<circle cx="12" cy="12" r="10"/><path d="M12 6v6l4 2"/>`)
	icFolderOpen    = svg(`<path d="m6 14 1.5-2.9A2 2 0 0 1 9.24 10H20a2 2 0 0 1 1.94 2.5l-1.54 6a2 2 0 0 1-1.95 1.5H4a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H18a2 2 0 0 1 2 2v2"/>`)
	icGrid          = svg(`<rect width="7" height="7" x="3" y="3" rx="1"/><rect width="7" height="7" x="14" y="3" rx="1"/><rect width="7" height="7" x="14" y="14" rx="1"/><rect width="7" height="7" x="3" y="14" rx="1"/>`)
	icGrip          = svg(`<circle cx="9" cy="5" r="1"/><circle cx="9" cy="12" r="1"/><circle cx="9" cy="19" r="1"/><circle cx="15" cy="5" r="1"/><circle cx="15" cy="12" r="1"/><circle cx="15" cy="19" r="1"/>`)
	icLayers        = svg(`<path d="m12.83 2.18a2 2 0 0 0-1.66 0L2.6 6.08a1 1 0 0 0 0 1.83l8.58 3.91a2 2 0 0 0 1.66 0l8.58-3.9a1 1 0 0 0 0-1.83Z"/><path d="m22 17.65-9.17 4.16a2 2 0 0 1-1.66 0L2 17.65"/><path d="m22 12.65-9.17 4.16a2 2 0 0 1-1.66 0L2 12.65"/>`)
	icLayout        = svg(`<rect width="18" height="18" x="3" y="3" rx="2"/><path d="M3 9h18"/>`)
	icFileText      = svg(`<path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/><path d="M10 9H8M16 13H8M16 17H8"/>`)
	icLog           = icFileText
	icLanguage      = svg(`<path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/>`)
	icMaximize      = svg(`<path d="M8 3H5a2 2 0 0 0-2 2v3M21 8V5a2 2 0 0 0-2-2h-3M3 16v3a2 2 0 0 0 2 2h3M16 21h3a2 2 0 0 0 2-2v-3"/>`)
	icMinimize      = svg(`<path d="M8 3v3a2 2 0 0 1-2 2H3m18 0h-3a2 2 0 0 1-2-2V3m0 18v-3a2 2 0 0 1 2-2h3M3 16h3a2 2 0 0 1 2 2v3"/>`)
	icPip           = svg(`<path d="M21 9V6a2 2 0 0 0-2-2H4a2 2 0 0 0-2 2v10c0 1.1.9 2 2 2h4"/><rect width="10" height="7" x="12" y="13" rx="2"/>`)
	icMore          = svg(`<circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/><circle cx="5" cy="12" r="1"/>`)
	icPencil        = svg(`<path d="M21.174 6.812a1 1 0 0 0-3.986-3.987L3.842 16.174a2 2 0 0 0-.5.83l-1.321 4.352a.5.5 0 0 0 .623.622l4.353-1.32a2 2 0 0 0 .83-.497z"/>`)
	icTag           = svg(`<path d="M12.586 2.586A2 2 0 0 0 11.172 2H4a2 2 0 0 0-2 2v7.172a2 2 0 0 0 .586 1.414l8.704 8.704a2.426 2.426 0 0 0 3.42 0l6.58-6.58a2.426 2.426 0 0 0 0-3.42z"/><circle cx="7.5" cy="7.5" r=".5" fill="currentColor"/>`)
	icUndo          = svg(`<path d="M3 7v6h6"/><path d="M21 17a9 9 0 0 0-9-9 9 9 0 0 0-6 2.3L3 13"/>`)
	icUpload        = svg(`<path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m17 8-5-5-5 5"/><path d="M12 3v12"/>`)
	icVolume        = svg(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><path d="M15.54 8.46a5 5 0 0 1 0 7.07"/><path d="M19.07 4.93a10 10 0 0 1 0 14.14"/>`)
	icVolumeX       = svg(`<polygon points="11 5 6 9 2 9 2 15 6 15 11 19 11 5"/><line x1="22" x2="16" y1="9" y2="15"/><line x1="16" x2="22" y1="9" y2="15"/>`)
	icWifi          = svg(`<path d="M12 20h.01"/><path d="M2 8.82a15 15 0 0 1 20 0"/><path d="M5 12.859a10 10 0 0 1 14 0"/><path d="M8.5 16.429a5 5 0 0 1 7 0"/>`)
	icBookmark      = svg(`<path d="m19 21-7-4-7 4V5a2 2 0 0 1 2-2h10a2 2 0 0 1 2 2v16z"/>`)
	icBuilding      = svg(`<rect width="16" height="20" x="4" y="2" rx="2"/><path d="M9 22v-4h6v4M8 6h.01M16 6h.01M12 6h.01M12 10h.01M12 14h.01M16 10h.01M16 14h.01M8 10h.01M8 14h.01"/>`)
	icContrast      = svg(`<circle cx="12" cy="12" r="9"/><path d="M12 3a9 9 0 0 1 0 18z" fill="currentColor"/>`)
	icDatabase      = svg(`<ellipse cx="12" cy="5" rx="9" ry="3"/><path d="M3 5V19A9 3 0 0 0 21 19V5"/><path d="M3 12A9 3 0 0 0 21 12"/>`)
	icDock          = svg(`<rect x="2" y="3" width="20" height="18" rx="2"/><path d="M2 15h20M7 18h.01M12 18h.01M17 18h.01"/>`)
	icMerge         = svg(`<circle cx="18" cy="18" r="3"/><circle cx="6" cy="6" r="3"/><path d="M6 21V9a9 9 0 0 0 9 9"/>`)
	icCopy          = svg(`<rect width="14" height="14" x="8" y="8" rx="2" ry="2"/><path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2"/>`)
	icSwitch        = svg(`<path d="m16 3 4 4-4 4"/><path d="M20 7H4"/><path d="m8 21-4-4 4-4"/><path d="M4 17h16"/>`)
	icWindow        = svg(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="M10 4v4M2 8h20M6 4v4"/>`)
	icUser          = svg(`<path d="M19 21v-2a4 4 0 0 0-4-4H9a4 4 0 0 0-4 4v2"/><circle cx="12" cy="7" r="4"/>`)
	icFolderInput   = svg(`<path d="M2 9V5a2 2 0 0 1 2-2h3.9a2 2 0 0 1 1.69.9l.81 1.2a2 2 0 0 0 1.67.9H20a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2v-1"/><path d="M2 13h10"/><path d="m9 16 3-3-3-3"/>`)

	winMin   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0 5.5h10" stroke="currentColor"/></svg>`))
	winMax   = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><rect x="0.5" y="0.5" width="9" height="9" rx="1.5" fill="none" stroke="currentColor"/></svg>`))
	winRest  = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10" fill="none" stroke="currentColor"><rect x="0.5" y="2.5" width="7" height="7" rx="1.2"/><path d="M2.5 2.5V1.8A1.3 1.3 0 0 1 3.8 0.5h4.4a1.3 1.3 0 0 1 1.3 1.3v4.4a1.3 1.3 0 0 1-1.3 1.3H7.5"/></svg>`))
	winClose = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 10 10"><path d="M0.5 0.5l9 9M9.5 0.5l-9 9" stroke="currentColor"/></svg>`))
)

// brandMark draws Momo MyGo's rounded peach badge with the 150-degree
// #FFB38A -> #F0627E gradient and twin-leaf curved-crease peach glyph.
func brandMark(size float32) {
	rad := size * 0.28
	el := ui.Box().Style(
		s.Width(size), s.Height(size), s.Radius(rad), s.NoShrink(true),
	)
	if size >= 48 {
		el.Style(s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: s.RGBA(240, 98, 126, 0.30)}))
	}
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		p.FillGradient(r, ui.LinearGradient{
			From:  brandPeach2,
			To:    brandPeach,
			Angle: 150,
		}, rad)
		gs := r.W * 0.68
		p.Icon(icMark, ui.Rect{
			X: r.X + (r.W-gs)/2,
			Y: r.Y + (r.H-gs)/2,
			W: gs,
			H: gs,
		}, s.Hex("#FFFFFF"))
	})
}

// displayTitle picks the first non-blank string among title, code, and fallback
// for user-facing captions when a work has no catalog code or title yet.
func displayTitle(title, code, fallback string) string {
	for _, cand := range []string{title, code, fallback} {
		if t := strings.TrimSpace(cand); t != "" {
			return t
		}
	}
	return ""
}

// posterToneKey returns a deterministic non-empty seed for synthetic poster
// gradients, preferring mediaID, then title, then code, and never returning the
// legacy "LOCAL" placeholder so uncoded works receive varied tones.
func posterToneKey(mediaID, title, code string) string {
	for _, cand := range []string{mediaID, title, code} {
		if t := strings.TrimSpace(cand); t != "" && !strings.EqualFold(t, "LOCAL") {
			return t
		}
	}
	return "momo-work"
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

// btnVariant selects the visual style of a desktop button matching
// design/momo.css (.btn, .btn.primary, .btn.danger, .btn.ghost).
type btnVariant int

const (
	btnDefault btnVariant = iota
	btnPrimary
	btnDanger
	btnGhost
)

// btnOpts configures a v0.2 desktop button rendered by btn.
type btnOpts struct {
	key       string
	icon      *ui.SVG
	trailIcon *ui.SVG
	label     string
	variant   btnVariant
	small     bool
	wide      bool
	disabled  bool
	busy      bool
	onClick   func()
}

// btn renders a v0.2 desktop button with disabled and busy-spinner support,
// optional leading and trailing icons, and consistent hover states matching
// design/momo.css.
func btn(p *palette, o btnOpts) ui.Element {
	bg, fg, border, hoverBg, hoverBorder := p.surface, p.text, p.border, p.surface2, p.borderStrong
	weight := s.Weight(500)
	switch o.variant {
	case btnPrimary:
		bg, fg, border = p.accent, p.onAccent, s.Transparent
		hoverBg, hoverBorder = p.accent, s.Transparent
		weight = 600
	case btnDanger:
		bg, fg, border = s.Transparent, p.danger, p.dangerBorder
		hoverBg, hoverBorder = p.dangerBg, p.dangerBorder
	case btnGhost:
		bg, fg, border = s.Transparent, p.muted, s.Transparent
		hoverBg, hoverBorder = p.hover, s.Transparent
	}
	h, padX, fs := float32(32), float32(13), float32(13.5)
	if o.small {
		h, padX, fs = 28, 10, 12.5
	}
	var bw float32
	if border.IsSet() && border != s.Transparent {
		bw = 1
	}
	effDisabled := o.disabled || o.busy
	el := ui.ButtonBase().Key(o.key).Label(o.label).Disabled(effDisabled)
	st := []s.Attr{
		s.Height(h), s.Radius(radiusCtl), s.Background(bg),
		s.BorderWidth(bw), s.BorderColor(border),
		s.Align(s.Center), s.Justify(s.Center),
	}
	if o.label == "" {
		st = append(st, s.Width(h), s.Padding(0, 0), s.NoShrink(true))
	} else {
		st = append(st, s.Padding(0, padX))
		if o.wide {
			st = append(st, s.Width(s.Fill))
		} else {
			st = append(st, s.NoShrink(true))
		}
	}
	if !effDisabled {
		if o.variant == btnGhost {
			st = append(st, s.Hover(s.Background(hoverBg)))
		} else {
			st = append(st, s.Hover(s.Of(s.Background(hoverBg), s.BorderColor(hoverBorder))))
		}
	}
	el.Style(st...).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(7)).Children(func() {
			if o.busy {
				ui.Spinner().Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
			} else if o.icon != nil {
				ui.Icon(o.icon).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.NoShrink(true))
			}
			if o.label != "" {
				ui.Text(o.label).Style(s.FontSize(fs), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true))
			}
			if !o.busy && o.trailIcon != nil {
				ui.Icon(o.trailIcon).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.NoShrink(true))
			}
		})
	})
	if o.onClick != nil {
		el.OnClick(func() {
			if !effDisabled {
				o.onClick()
			}
		})
	}
	return el
}

// renderToneNoticeBanner renders a semantic dismissible feedback banner
// (tones: "ok", "warn", "danger", or default "info").
func (a *App) renderToneNoticeBanner(p *palette, key, tone, msg string, onClose func()) {
	if strings.TrimSpace(msg) == "" {
		return
	}
	bg, border, fg, ic := p.tint, p.tintBorder, p.accentText, icInfo
	switch tone {
	case "ok", "success":
		bg, border, fg, ic = p.successBg, p.successDot.Alpha(0.35), p.success, icCircleCheck
	case "warn", "warning":
		bg, border, fg, ic = p.warnBg, p.warnBorder, p.warn, icAlertTriangle
	case "danger", "error":
		bg, border, fg, ic = p.dangerBg, p.dangerBorder, p.danger, icAlertTriangle
	}
	ui.Row().Key(key).Style(
		s.Width(s.Fill), s.Padding(10, 14), s.Radius(radiusCard),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
		s.Align(s.Center), s.Gap(10),
	).Children(func() {
		ui.Icon(ic).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.NoShrink(true))
		ui.Text(msg).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1))
		if onClose != nil {
			a.iconBtn(key+"-close", icClose, L.WindowClose(), false, onClose)
		}
	})
}

// btnDis renders a compact desktop button with explicit colors and disabled
// state, preserving the deskLabelBtn geometry for callers migrating to v0.2.
func btnDis(key string, ic *ui.SVG, label string, bg, fg, border s.Color, disabled bool, fn func()) ui.Element {
	var bw float32
	if border.IsSet() && border != s.Transparent {
		bw = 1
	}
	el := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).Style(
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
	})
	if fn != nil {
		el.OnClick(fn)
	}
	return el
}

// deskLabelBtn renders a compact desktop button with an optional leading SVG
// icon and consistent border/padding, preserving accessible label text.
func deskLabelBtn(key string, ic *ui.SVG, label string, bg, fg, border s.Color, fn func()) {
	btnDis(key, ic, label, bg, fg, border, false, fn)
}

// toggleSwitch renders a native MyGo animated switch matching design/momo.css
// .switch, preserving keyboard, focus, disabled, and accessibility behavior.
// Returns: the underlying ui.Element so callers may attach a Label or Tooltip.
func toggleSwitch(key string, on bool, disabled bool, onChange func(bool)) ui.Element {
	sig := ui.NewSignal(on)
	el := ui.Switch(sig, "").Key(key).Disabled(disabled)
	if onChange != nil {
		el.OnChange(func() {
			if !disabled {
				onChange(sig.Peek())
			}
		})
	}
	return el
}

// toneColors resolves a semantic tone ("accent", "sync", "ok", "warn", "danger",
// or default "muted") into pill/tile dot, foreground text, and tint colors.
func toneColors(p *palette, tone string) (dot, fg, bg s.Color) {
	switch tone {
	case "ok", "success":
		return p.successDot, p.success, p.successBg
	case "sync", "accent":
		return p.accent, p.accentText, p.tint
	case "warn", "warning":
		return p.warnDot, p.warn, p.warnBg
	case "danger", "error":
		return p.dangerDot, p.danger, p.dangerBg
	default:
		return p.faint, p.muted, p.tileBg
	}
}

// statusPill renders a rounded semantic status pill with a leading 7 px dot
// matching design/momo.css .pill (tones: "ok", "sync", "warn", "danger", "muted").
func statusPill(p *palette, tone, label string) {
	dot, fg, bg := toneColors(p, tone)
	ui.Row().Style(
		s.Height(24), s.Padding(0, 10), s.Radius(999), s.Background(bg),
		s.Align(s.Center), s.Gap(6), s.NoShrink(true),
	).Children(func() {
		ui.Box().Style(s.Width(7), s.Height(7), s.Radius(4), s.Background(dot), s.NoShrink(true))
		ui.Text(label).Style(s.FontSize(fontSmall), s.FontWeight(600), s.TextColor(fg), s.NoWrap(true))
	})
}

// iconTile renders a square rounded icon container matching design/momo.css
// .tile (28, 34, or 40 pt) with an optional semantic tone.
func iconTile(p *palette, ic *ui.SVG, size float32, tone string) {
	_, fg, bg := toneColors(p, tone)
	rad := float32(8)
	iconSz := float32(16)
	if size >= 40 {
		rad, iconSz = 11, 20
	} else if size >= 34 {
		rad, iconSz = 9, 17
	}
	ui.Box().Style(
		s.Width(size), s.Height(size), s.Radius(rad), s.Background(bg),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		if ic != nil {
			ui.Icon(ic).Style(s.Width(iconSz), s.Height(iconSz), s.TextColor(fg))
		}
	})
}

// scopeTag renders the compact uppercase-style scope label (.scope-tag).
func scopeTag(p *palette, tag string) {
	if tag == "" {
		return
	}
	ui.Box().Style(
		s.Padding(2, 7), s.Radius(5), s.Background(p.tileBg),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Text(strings.ToUpper(tag)).Style(
			s.FontSize(11), s.FontWeight(700), s.TextColor(p.muted), s.NoWrap(true),
		)
	})
}

// scopeBar renders a rounded surface bar announcing the active scope
// (App / Library / Device / Library × Device) alongside body controls.
func scopeBar(p *palette, tag string, body func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Wrap(true), s.Align(s.Center),
		s.Radius(radiusCard), s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		scopeTag(p, tag)
		if body != nil {
			body()
		}
	})
}

// taskColors maps the active application palette to media workflow controls.
func taskColors(p *palette) mediagui.TaskColors {
	track := s.LightDark(s.RGBA(37, 99, 235, 0.16), s.RGBA(255, 255, 255, 0.20))
	return mediagui.TaskColors{Text: p.text, Muted: p.muted, Pane: p.pane, Border: p.border, Accent: p.accent, Tint: p.tint, TintBorder: p.tintBorder, Track: track}
}

// scanBar renders the inline live scan progress banner matching
// design/Library.html .scan-bar. Pass pct in [0, 100] for a determinate meter,
// or pct < 0 to display only the animated spinner.
func scanBar(p *palette, key, title, subtitle, countText string, pct float64, onView func(), onCancel func()) {
	mediagui.ProgressBar(taskColors(p), key, title, subtitle, countText, pct, func() {
		if onView != nil {
			btn(p, btnOpts{key: key + "-view", label: L.NavTasks(), variant: btnGhost, small: true, onClick: onView})
		}
		if onCancel != nil {
			el := btn(p, btnOpts{key: key + "-cancel", icon: icClose, variant: btnGhost, small: true, onClick: onCancel})
			el.Label(L.ScanCancel()).Tooltip(L.ScanCancel())
		}
	})
}

// insetList renders a rounded grouped list container matching design/momo.css
// .list, inserting 1 px hairline dividers between non-nil rows.
func insetList(p *palette, onPane bool, rows ...func()) {
	bg := p.surface
	if onPane {
		bg = p.pane
	}
	ui.Column().Style(
		s.Width(s.Fill), s.Radius(radiusCard), s.Overflow(s.Clip),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(p.border),
	).Children(func() {
		shown := 0
		for _, r := range rows {
			if r == nil {
				continue
			}
			if shown > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(p.hairline))
			}
			r()
			shown++
		}
	})
}

// insetRow renders a single non-interactive row inside insetList (.srow / .item).
func insetRow(p *palette, lead func(), title, subtitle string, trail func()) {
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center),
	).Children(func() {
		insetRowContent(p, lead, title, subtitle, trail)
	})
}

// insetRowBtn renders a clickable row inside insetList with hover feedback.
func insetRowBtn(p *palette, key string, lead func(), title, subtitle string, trail func(), onClick func()) ui.Element {
	el := ui.ButtonBase().Key(key).Label(title).Style(
		s.Width(s.Fill), s.Padding(12, 16), s.Gap(12), s.Align(s.Center),
		s.Background(s.Transparent), s.Hover(s.Background(p.hover)),
	).Children(func() {
		insetRowContent(p, lead, title, subtitle, trail)
	})
	if onClick != nil {
		el.OnClick(onClick)
	}
	return el
}

func insetRowContent(p *palette, lead func(), title, subtitle string, trail func()) {
	if lead != nil {
		ui.Box().Style(s.NoShrink(true)).Children(lead)
	}
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
		ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		}
	})
	if trail != nil {
		ui.Box().Style(s.NoShrink(true)).Children(trail)
	}
}

// emptyBox renders a dashed empty-state card matching design/momo.css .empty-box.
func emptyBox(p *palette, ic *ui.SVG, title, subtitle string, actions func()) {
	ui.Column().Style(
		s.Width(s.Fill), s.Padding(36, 24), s.Gap(10),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(radiusCard), s.Background(p.surface),
		s.BorderWidth(1), s.BorderStyle(s.Dashed), s.BorderColor(p.borderStrong),
	).Children(func() {
		if ic != nil {
			iconTile(p, ic, 40, "")
		}
		if title != "" {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(p.text), s.TextAlign(s.Center))
		}
		if subtitle != "" {
			ui.Text(subtitle).Style(s.FontSize(13), s.TextColor(p.muted), s.TextAlign(s.Center), s.MaxWidth(380))
		}
		if actions != nil {
			ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Wrap(true), s.PaddingTop(4)).Children(actions)
		}
	})
}

// modeOptionCard renders a selectable radio-style option card matching
// design/momo.css .option (used on SetupWelcome, Organize, and Sync dialogs).
func modeOptionCard(p *palette, key string, selected, disabled bool, title, desc string, onClick func()) ui.Element {
	bg, border, hoverBorder := p.surface, p.border, p.borderStrong
	var bw float32 = 1
	if selected {
		bg, border, hoverBorder = p.tint, p.accent, p.accent
		bw = 1.5
	}
	el := ui.ButtonBase().Key(key).Label(title).Disabled(disabled).Style(
		s.Grow(1), s.MinWidth(0), s.Padding(13, 14), s.Radius(radiusCard),
		s.Background(bg), s.BorderWidth(bw), s.BorderColor(border),
		s.Hover(s.BorderColor(hoverBorder)),
		s.Align(s.Start),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(12), s.Align(s.Start)).Children(func() {
			radioBg, radioBorder, radioW := s.Transparent, p.faint, float32(1.5)
			if selected {
				radioBg, radioBorder, radioW = p.pane, p.accent, 5
			}
			ui.Box().Style(
				s.Width(17), s.Height(17), s.Radius(9), s.MarginTop(2),
				s.Background(radioBg), s.BorderWidth(radioW), s.BorderColor(radioBorder),
				s.NoShrink(true),
			)
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(600), s.TextColor(p.text))
				if desc != "" {
					ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				}
			})
		})
	})
	if onClick != nil {
		el.OnClick(onClick)
	}
	return el
}

// segOpt describes one segment inside segControl.
type segOpt struct {
	key      string
	icon     *ui.SVG
	label    string
	count    string
	active   bool
	disabled bool
	onClick  func()
}

// segControl renders a compact segmented track with a raised active pill
// matching design/momo.css .seg.
func segControl(p *palette, key string, opts []segOpt) {
	ui.Row().Key(key).Style(
		s.Padding(2), s.Gap(1), s.Radius(radiusCtl),
		s.Background(p.surface2), s.BorderWidth(1), s.BorderColor(p.border),
		s.Align(s.Center), s.NoShrink(true),
	).Children(func() {
		for _, o := range opts {
			bg, fg := s.Transparent, p.muted
			weight := s.Weight(500)
			if o.active {
				bg, fg, weight = p.segOn, p.text, 600
			}
			el := ui.ButtonBase().Key(o.key).Label(o.label).Disabled(o.disabled).Style(
				s.Padding(4, 10), s.Radius(6), s.Background(bg),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			)
			if o.active {
				el.Style(s.Shadow(segOnShadow))
			} else if !o.disabled {
				el.Style(s.Hover(s.Background(p.hover)))
			}
			el.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
					if o.icon != nil {
						ui.Icon(o.icon).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
					}
					if o.label != "" {
						ui.Text(o.label).Style(s.FontSize(12.5), s.FontWeight(weight), s.TextColor(fg), s.NoWrap(true))
					}
					if o.count != "" {
						cCol := p.faint
						if o.active {
							cCol = p.muted
						}
						ui.Text(o.count).Style(s.FontSize(11), s.FontWeight(600), s.FontFeatures("tnum"), s.TextColor(cCol), s.NoWrap(true))
					}
				})
			})
			if o.onClick != nil {
				el.OnClick(o.onClick)
			}
		}
	})
}

// stepsDots renders a compact horizontal step indicator matching
// design/momo.css .steps-dots.
func stepsDots(p *palette, current, total int) {
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		for i := 0; i < total; i++ {
			w, col := float32(6), p.borderStrong
			switch {
			case i == current:
				w, col = 20, p.text
			case i < current:
				col = p.faint
			}
			ui.Box().Style(s.Width(w), s.Height(6), s.Radius(3), s.Background(col), s.NoShrink(true))
		}
	})
}

// deskSearchBar renders a desktop search input wrapped in a rounded surface box
// with a leading magnifying-glass icon and an inline clear button.
func (a *App) deskSearchBar(key string, sig *ui.Signal[string], placeholder string, onSubmit func()) {
	p := a.pal()
	ui.Row().Key(key+"-wrap").Style(
		s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0, 10), s.Gap(8),
		s.Align(s.Center), s.Radius(radiusCtl), s.Background(p.surface),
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
			ui.ButtonBase().Key(key+"-clr").Label(L.ActionClear()).Style(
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
