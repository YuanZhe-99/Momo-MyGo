package gui

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"github.com/YuanZhe-99/Momo-MyGo/internal/androidhost"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// Mobile Material Design 3 Expressive geometry tokens matching design/Mobile.html
// and Kyokai's adaptive Android shell.
const (
	mobileSplitMinW         float32 = 600
	mobileSplitMinH         float32 = 480
	mobileSplitMinRatio     float32 = 0.82
	mobileKeyboardThreshold float32 = 120
	mobileDockH             float32 = 64
	mobileDockBottom        float32 = 12
	mobileRailW             float32 = 84
	mobileTopBarH           float32 = 58
	mobileFoldLeftW         float32 = 340
	mobileCardRadius        float32 = 22
	mobileBtnRadius         float32 = 25
	mobileChipRadius        float32 = 16
	mobileTileRadius        float32 = 16
	mobilePillRadius        float32 = 999
)

var (
	mobileDockShadow   = s.BoxShadow{Y: 4, Blur: 14, Color: s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(0, 0, 0, 0.52))}
	mobilePosterShadow = s.BoxShadow{Y: 3, Blur: 10, Color: s.LightDark(s.RGBA(16, 20, 28, 0.16), s.RGBA(0, 0, 0, 0.48))}
	mobileFavRed       = s.Hex("#E2466D")
	mobileStarGold     = s.LightDark(s.Hex("#D97706"), s.Hex("#FBBF24"))
	mobilePlayerBg     = s.Hex("#090A0F")
)

// m3Morph applies Material 3 Expressive press-shape morphing: a rounded rest
// corner that smoothly tightens to 12 dp while pressed.
func m3Morph(rest float32) s.Attr {
	return s.Of(
		s.Radius(rest),
		s.Pressed(s.Radius(12)),
		ui.Animate(&ui.Transition{
			Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut},
			Radius:    true,
		}),
	)
}

// mobileColors holds the full Material Design 3 tonal palette for Android views.
type mobileColors struct {
	Dark bool

	Primary              s.Color
	OnPrimary            s.Color
	PrimaryContainer     s.Color
	OnPrimaryContainer   s.Color
	SecondaryContainer   s.Color
	OnSecondaryContainer s.Color

	Surface                 s.Color
	SurfaceContainerLowest  s.Color
	SurfaceContainerLow     s.Color
	SurfaceContainer        s.Color
	SurfaceContainerHigh    s.Color
	SurfaceContainerHighest s.Color
	OnSurface               s.Color
	OnSurfaceVariant        s.Color
	Outline                 s.Color
	OutlineVariant          s.Color

	Success          s.Color
	Warning          s.Color
	Error            s.Color
	ErrorContainer   s.Color
	OnErrorContainer s.Color
}

// argbToColor converts a packed 0xAARRGGBB Android Material You integer into an
// s.Color value.
func argbToColor(v uint32) s.Color {
	return s.RGBA(uint8(v>>16), uint8(v>>8), uint8(v), float32(uint8(v>>24))/255)
}

// resolveMobileColors returns Android 12+ Material You dynamic colors when
// pal.Available is true, otherwise Momo MyGo's Material 3 Expressive peach
// palette (#FCF8F8/#A2385A light, #161213/#FFB0C5 dark from design/README.md).
func resolveMobileColors(dark bool, pal androidhost.MaterialPalette) mobileColors {
	return resolveMobileColorsForAccent(dark, pal, accentSystem)
}

// resolveMobileColorsForAccent resolves the Material 3 palette while honoring
// the user's explicit Momo Peach accent choice on Android.
func resolveMobileColorsForAccent(dark bool, pal androidhost.MaterialPalette, accent string) mobileColors {
	if pal.Available && accent != accentPeach {
		if dark {
			surf := argbToColor(pal.SurfaceDark)
			high := argbToColor(pal.SurfaceContainerHighDark)
			outVar := argbToColor(pal.OutlineVariantDark)
			return mobileColors{
				Dark:                    true,
				Primary:                 argbToColor(pal.PrimaryDark),
				OnPrimary:               argbToColor(pal.OnPrimaryDark),
				PrimaryContainer:        argbToColor(pal.PrimaryContainerDark),
				OnPrimaryContainer:      argbToColor(pal.OnPrimaryContainerDark),
				SecondaryContainer:      argbToColor(pal.SecondaryContainerDark),
				OnSecondaryContainer:    argbToColor(pal.OnSecondaryContainerDark),
				Surface:                 surf,
				SurfaceContainerLowest:  surf.Mix(s.Hex("#000000"), 0.35),
				SurfaceContainerLow:     argbToColor(pal.SurfaceContainerLowDark),
				SurfaceContainer:        argbToColor(pal.SurfaceContainerDark),
				SurfaceContainerHigh:    high,
				SurfaceContainerHighest: high.Mix(s.Hex("#FFFFFF"), 0.08),
				OnSurface:               argbToColor(pal.OnSurfaceDark),
				OnSurfaceVariant:        argbToColor(pal.OnSurfaceVariantDark),
				Outline:                 outVar.Mix(argbToColor(pal.OnSurfaceVariantDark), 0.55),
				OutlineVariant:          outVar,
				Success:                 s.Hex("#6DD58C"),
				Warning:                 s.Hex("#FFB74D"),
				Error:                   s.Hex("#FFB4AB"),
				ErrorContainer:          s.Hex("#93000A"),
				OnErrorContainer:        s.Hex("#FFDAD6"),
			}
		}
		surf := argbToColor(pal.SurfaceLight)
		high := argbToColor(pal.SurfaceContainerHighLight)
		outVar := argbToColor(pal.OutlineVariantLight)
		return mobileColors{
			Dark:                    false,
			Primary:                 argbToColor(pal.PrimaryLight),
			OnPrimary:               argbToColor(pal.OnPrimaryLight),
			PrimaryContainer:        argbToColor(pal.PrimaryContainerLight),
			OnPrimaryContainer:      argbToColor(pal.OnPrimaryContainerLight),
			SecondaryContainer:      argbToColor(pal.SecondaryContainerLight),
			OnSecondaryContainer:    argbToColor(pal.OnSecondaryContainerLight),
			Surface:                 surf,
			SurfaceContainerLowest:  s.Hex("#FFFFFF"),
			SurfaceContainerLow:     argbToColor(pal.SurfaceContainerLowLight),
			SurfaceContainer:        argbToColor(pal.SurfaceContainerLight),
			SurfaceContainerHigh:    high,
			SurfaceContainerHighest: high.Mix(outVar, 0.25),
			OnSurface:               argbToColor(pal.OnSurfaceLight),
			OnSurfaceVariant:        argbToColor(pal.OnSurfaceVariantLight),
			Outline:                 outVar.Mix(argbToColor(pal.OnSurfaceVariantLight), 0.55),
			OutlineVariant:          outVar,
			Success:                 s.Hex("#146C2E"),
			Warning:                 s.Hex("#B25E00"),
			Error:                   s.Hex("#BA1A1A"),
			ErrorContainer:          s.Hex("#FFDAD6"),
			OnErrorContainer:        s.Hex("#410002"),
		}
	}
	if dark {
		return mobileColors{
			Dark:                    true,
			Primary:                 s.Hex("#FFB0C5"),
			OnPrimary:               s.Hex("#65052A"),
			PrimaryContainer:        s.Hex("#842043"),
			OnPrimaryContainer:      s.Hex("#FFD9E2"),
			SecondaryContainer:      s.Hex("#3B292E"),
			OnSecondaryContainer:    s.Hex("#F5DDE2"),
			Surface:                 s.Hex("#161213"),
			SurfaceContainerLowest:  s.Hex("#110D0E"),
			SurfaceContainerLow:     s.Hex("#1F1A1B"),
			SurfaceContainer:        s.Hex("#262022"),
			SurfaceContainerHigh:    s.Hex("#312A2C"),
			SurfaceContainerHighest: s.Hex("#3C3537"),
			OnSurface:               s.Hex("#EDE0E2"),
			OnSurfaceVariant:        s.Hex("#D5C2C6"),
			Outline:                 s.Hex("#9E8C90"),
			OutlineVariant:          s.Hex("#514347"),
			Success:                 s.Hex("#6DD58C"),
			Warning:                 s.Hex("#FBBF24"),
			Error:                   s.Hex("#FFB4AB"),
			ErrorContainer:          s.Hex("#93000A"),
			OnErrorContainer:        s.Hex("#FFDAD6"),
		}
	}
	return mobileColors{
		Dark:                    false,
		Primary:                 s.Hex("#A2385A"),
		OnPrimary:               s.Hex("#FFFFFF"),
		PrimaryContainer:        s.Hex("#FFD9E2"),
		OnPrimaryContainer:      s.Hex("#3E001A"),
		SecondaryContainer:      s.Hex("#F8E4E8"),
		OnSecondaryContainer:    s.Hex("#2B151B"),
		Surface:                 s.Hex("#FCF8F8"),
		SurfaceContainerLowest:  s.Hex("#FFFFFF"),
		SurfaceContainerLow:     s.Hex("#F7F1F2"),
		SurfaceContainer:        s.Hex("#F1E9EB"),
		SurfaceContainerHigh:    s.Hex("#EBE0E3"),
		SurfaceContainerHighest: s.Hex("#E4D8DB"),
		OnSurface:               s.Hex("#201A1B"),
		OnSurfaceVariant:        s.Hex("#514347"),
		Outline:                 s.Hex("#847377"),
		OutlineVariant:          s.Hex("#D5C2C6"),
		Success:                 s.Hex("#146C2E"),
		Warning:                 s.Hex("#B25E00"),
		Error:                   s.Hex("#BA1A1A"),
		ErrorContainer:          s.Hex("#FFDAD6"),
		OnErrorContainer:        s.Hex("#410002"),
	}
}

// mobileUITheme clones base and maps Material 3 tonal tokens from mc onto the
// MyGo widget theme fields.
func mobileUITheme(base *ui.Theme, mc mobileColors) *ui.Theme {
	r := *base
	r.Background = mc.Surface
	r.Surface = mc.SurfaceContainerLow
	r.SurfaceHover = mc.SurfaceContainerHigh
	r.SurfacePressed = mc.SurfaceContainerHighest
	r.Border = mc.OutlineVariant
	r.Text = mc.OnSurface
	r.TextMuted = mc.OnSurfaceVariant
	r.Accent = mc.Primary
	r.AccentHover = mc.Primary
	r.AccentPressed = mc.Primary
	r.AccentText = mc.OnPrimary
	r.Selection = mc.Primary.Alpha(0.25)
	r.Focus = mc.Primary.Alpha(0.50)
	r.Danger = mc.Error
	r.Warning = mc.Warning
	r.Success = mc.Success
	r.Radius = 16
	r.Spacing = 4
	return &r
}

// applyMobileThemes installs Material 3 light and dark themes on the current
// window context so built-in widgets (TextInput, Slider, mobile.Switch) inherit
// the active tonal palette.
func applyMobileThemes(pal androidhost.MaterialPalette, accent string) {
	c := ui.Current()
	c.SetThemes(
		mobileUITheme(ui.LightTheme(), resolveMobileColorsForAccent(false, pal, accent)),
		mobileUITheme(ui.DarkTheme(), resolveMobileColorsForAccent(true, pal, accent)),
	)
}

// isMobileSplitLayout reports whether the mobile viewport should render the
// Navigation Rail + 2-pane master-detail split (MyAnime's shape-based rule:
// width >= 600 dp, height >= 480 dp, aspect >= 0.82, or vertical folding hinge).
func isMobileSplitLayout(w, h float32, posture androidhost.Posture) bool {
	if posture.HalfOpened && posture.Vertical && w >= 520 {
		return true
	}
	if w < mobileSplitMinW || h < mobileSplitMinH || h <= 0 {
		return false
	}
	return w/h >= mobileSplitMinRatio
}

// mobileNavBottomPad returns the bottom scroll padding needed so content clears
// the floating navigation dock on phones while staying compact when the
// keyboard or side navigation rail is active.
func mobileNavBottomPad(split, detail bool) float32 {
	c := ui.Current()
	if split || detail || c.SafeArea().Get().Bottom > mobileKeyboardThreshold {
		return 24
	}
	return mobileDockH + mobileDockBottom + 24
}

// m3IconBtn renders a 42 dp circular Material 3 Expressive icon button with
// press-shape morphing, Ink ripple, and a human-readable accessibility label.
func m3IconBtn(key string, icon *ui.SVG, label string, fg, bg s.Color) ui.Element {
	b := ui.ButtonBase().Key(key).Label(label).Tooltip(label).Style(
		s.Width(42), s.Height(42), s.NoShrink(true),
		s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		m3Morph(21),
	)
	mobile.Ink(b)
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(20), s.Height(20), s.TextColor(fg))
	})
	return b
}

// m3FilledBtn renders a 50 dp full-pill primary filled action button with an
// optional leading SVG icon.
func m3FilledBtn(mc mobileColors, key string, icon *ui.SVG, label string, disabled bool) ui.Element {
	bg, fg := mc.Primary, mc.OnPrimary
	if disabled {
		bg = mc.OnSurface.Alpha(0.12)
		fg = mc.OnSurface.Alpha(0.38)
	}
	b := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).Style(
		s.Height(50), s.Padding(0, 20), s.Align(s.Center), s.Justify(s.Center),
		s.Overflow(s.Clip), s.Background(bg), m3Morph(mobileBtnRadius),
	)
	mobile.Ink(b)
	b.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(19), s.Height(19), s.TextColor(fg), s.NoShrink(true))
			}
			ui.Text(label).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(fg), s.SingleLine(true))
		})
	})
	return b
}

// m3TonalBtn renders a 40 dp full-pill secondary tonal button with an optional
// leading icon.
func m3TonalBtn(mc mobileColors, key string, icon *ui.SVG, label string, disabled bool) ui.Element {
	bg, fg := mc.SecondaryContainer, mc.OnSecondaryContainer
	if disabled {
		bg = mc.OnSurface.Alpha(0.10)
		fg = mc.OnSurface.Alpha(0.38)
	}
	b := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).Style(
		s.Height(40), s.Padding(0, 14), s.Align(s.Center), s.Justify(s.Center),
		s.Overflow(s.Clip), s.Background(bg), m3Morph(20),
	)
	mobile.Ink(b)
	b.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(fg), s.NoShrink(true))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(fg), s.SingleLine(true))
		})
	})
	return b
}

// m3OutlinedBtn renders a 38 dp full-pill outlined button.
func m3OutlinedBtn(mc mobileColors, key string, icon *ui.SVG, label string, fg s.Color) ui.Element {
	if !fg.IsSet() {
		fg = mc.Primary
	}
	b := ui.ButtonBase().Key(key).Label(label).Style(
		s.Height(38), s.Padding(0, 14), s.Align(s.Center), s.Justify(s.Center),
		s.Overflow(s.Clip), s.Background(mc.SurfaceContainerLowest),
		s.BorderWidth(1), s.BorderColor(mc.OutlineVariant), m3Morph(19),
	)
	mobile.Ink(b)
	b.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
			if icon != nil {
				ui.Icon(icon).Style(s.Width(15), s.Height(15), s.TextColor(fg), s.NoShrink(true))
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(fg), s.SingleLine(true))
		})
	})
	return b
}

// m3FilterChip renders a Material 3 filter/choice chip with an optional leading
// icon (or checkmark when active), real Disabled semantics, and Ink ripple.
// Inputs: palette mc, stable widget key, optional icon, label, and active/disabled flags.
// Returns: the configured button element.
func m3FilterChip(mc mobileColors, key string, icon *ui.SVG, label string, active, disabled bool) ui.Element {
	bg, fg, border := mc.SurfaceContainerLow, mc.OnSurfaceVariant, mc.OutlineVariant.Alpha(0.7)
	var borderW float32 = 1
	switch {
	case disabled && active:
		bg = mc.OnSurface.Alpha(0.12)
		fg = mc.OnSurface.Alpha(0.38)
		borderW = 0
		border = s.Transparent
	case disabled:
		bg = mc.SurfaceContainerLow
		fg = mc.OnSurface.Alpha(0.38)
		border = mc.OutlineVariant.Alpha(0.35)
	case active:
		bg, fg = mc.SecondaryContainer, mc.OnSecondaryContainer
		borderW = 0
		border = s.Transparent
	}
	b := ui.ButtonBase().Key(key).Label(label).Checked(active).Disabled(disabled).Style(
		s.Height(34), s.Padding(0, 13), s.NoShrink(true),
		s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
		s.Background(bg), s.BorderWidth(borderW), s.BorderColor(border),
		s.Disabled(s.Opacity(1)),
		m3Morph(mobileChipRadius),
	)
	mobile.Ink(b)
	b.Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(5), s.MinWidth(0), s.MaxWidth(s.Fill)).Children(func() {
			if active && icon == nil {
				ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
			} else if icon != nil {
				ui.Icon(icon).Style(s.Width(14), s.Height(14), s.TextColor(fg), s.NoShrink(true))
			}
			weight := s.Weight(500)
			if active {
				weight = 600
			}
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(weight), s.TextColor(fg), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		})
	})
	return b
}

// m3ActionTile renders a 48 dp Material 3 Expressive rounded action tile with a
// leading icon, real Disabled semantics, and single-line ellipsis label for
// 2-column action grids.
// Inputs: palette mc, stable widget key, icon, label, and tonal/disabled flags.
// Returns: the configured button element.
func m3ActionTile(mc mobileColors, key string, icon *ui.SVG, label string, tonal, disabled bool) ui.Element {
	attrs := []s.Attr{
		s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(48),
		s.Padding(0, 12), s.Align(s.Center), s.Justify(s.Start),
		s.Overflow(s.Clip), s.Disabled(s.Opacity(0.52)), m3Morph(mobileTileRadius),
	}
	iconFg, textFg := mc.Primary, mc.OnSurface
	switch {
	case disabled:
		attrs = append(attrs, s.Background(mc.SurfaceContainer))
		iconFg, textFg = mc.OnSurfaceVariant, mc.OnSurfaceVariant
	case tonal:
		attrs = append(attrs, s.Background(mc.SecondaryContainer))
		iconFg, textFg = mc.OnSecondaryContainer, mc.OnSecondaryContainer
	default:
		attrs = append(attrs, s.Background(mc.SurfaceContainerHigh))
	}
	b := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).Style(attrs...)
	mobile.Ink(b)
	b.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(iconFg), s.NoShrink(true))
			ui.Text(label).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(textFg), s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0))
		})
	})
	return b
}

// m3Card returns a soft Material 3 container card with a subtle hairline border.
func m3Card(mc mobileColors, key string) ui.Element {
	return ui.Column().Key(key).Style(
		s.Width(s.Fill), s.Padding(16), s.Gap(12),
		s.Radius(mobileCardRadius), s.Background(mc.SurfaceContainerLow),
		s.BorderWidth(1), s.BorderColor(mc.OutlineVariant.Alpha(0.38)),
	)
}

// m3SectionLabel renders a muted section heading above a grouped card.
func m3SectionLabel(mc mobileColors, title string) {
	ui.Text(title).Style(
		s.FontSize(12), s.FontWeight(700), s.TextColor(mc.Primary),
		s.Padding(2, 4, 0, 4),
	)
}

// m3Segmented renders a Material 3 SegmentedButton pill backed by syncedSignal
// so external state changes update the selected segment without triggering
// spurious onChange callbacks or recreating the control.
// Inputs: palette mc, stable widget key, reactive selected reader (must read at
// least one reactive source), optional onChange handler, and segment labels.
func m3Segmented(mc mobileColors, key string, selected func() int, onChange func(int), labels ...string) {
	sel := syncedSignal(selected)
	parts := ui.SegmentedBase(sel)
	track := parts.Group.Key(key).Style(
		s.Width(s.Fill), s.Height(40), s.Radius(20),
		s.Background(mc.SurfaceContainerLow),
		s.BorderWidth(1), s.BorderColor(mc.OutlineVariant.Alpha(0.75)),
		s.Overflow(s.Clip),
	).OnChange(func() {
		if onChange != nil {
			if v := sel.Peek(); v != ui.Untrack(selected) {
				onChange(v)
			}
		}
	})
	track.Children(func() {
		for i, label := range labels {
			if i > 0 {
				ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(mc.OutlineVariant.Alpha(0.55)))
			}
			idx := i
			seg := parts.Segment().Label(label).Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill),
				s.Padding(0, 8), s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
				s.Checked(s.Background(mc.SecondaryContainer)),
			)
			mobile.Ink(seg)
			seg.Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(5)).Children(func() {
					ui.Show(func() bool { return sel.Get() == idx }, func() {
						ui.Icon(icCheck).Style(s.Width(14), s.Height(14), s.TextColor(mc.OnSecondaryContainer))
					})
					ui.Text(label).Style(
						s.FontSize(13),
						s.FontWeight(func() s.Weight {
							if sel.Get() == idx {
								return 600
							}
							return 500
						}),
						s.TextColor(func() s.Color {
							if sel.Get() == idx {
								return mc.OnSecondaryContainer
							}
							return mc.OnSurfaceVariant
						}),
						s.SingleLine(true),
					)
				})
			})
		}
	})
}

// m3Switch renders Material's animated Switch widget backed by syncedSignal so
// external state changes update the control immediately without firing onChange.
// Inputs: stable widget key, reactive on reader (must read at least one reactive
// source), accessible label, and optional onChange callback.
// Returns: the underlying switch element.
func m3Switch(key string, on func() bool, label string, onChange func(bool)) ui.Element {
	sig := syncedSignal(on)
	sw := mobile.Switch(sig, label).Key(key)
	if onChange != nil {
		ui.Watch(sig.Get, func(v, _ bool) {
			if v != ui.Untrack(on) {
				onChange(v)
			}
		})
	}
	return sw
}

// m3TextField renders a borderless TextInput hosted inside a styled Material 3
// container with a leading icon and optional clear button so Android never
// shows double borders or raw clipped boxes.
func m3TextField(mc mobileColors, key string, sig *ui.Signal[string], icon *ui.SVG, placeholder string, isSearch, password bool, onSubmit func()) {
	radius := float32(16)
	bg := mc.SurfaceContainerLowest
	border := mc.OutlineVariant.Alpha(0.65)
	var borderW float32 = 1
	height := float32(48)
	if isSearch {
		radius = mobilePillRadius
		bg = mc.SurfaceContainerHigh.Alpha(0.75)
		border = s.Transparent
		borderW = 0
		height = 46
	}
	ui.Row().Key(key+"-wrap").Style(
		s.Width(s.Fill), s.Height(height), s.Padding(0, 12), s.Gap(9),
		s.Align(s.Center), s.Radius(radius), s.Background(bg),
		s.BorderWidth(borderW), s.BorderColor(border),
	).Children(func() {
		if icon != nil {
			ui.Icon(icon).Style(s.Width(18), s.Height(18), s.TextColor(mc.OnSurfaceVariant), s.NoShrink(true))
		}
		inp := ui.TextInput(sig).Placeholder(placeholder)
		if isSearch {
			inp = inp.Search()
		}
		if password {
			inp = inp.Password(true)
		}
		if onSubmit != nil {
			inp = inp.OnSubmit(onSubmit)
		}
		inp.Key(key).Label(placeholder).Style(
			s.Grow(1), s.MinWidth(0), s.Background(s.Transparent),
			s.BorderWidth(0), s.BorderColor(s.Transparent), s.Padding(0, 0),
			s.TextColor(mc.OnSurface), s.FontSize(13),
		)
		if isSearch {
			ui.Show(func() bool { return sig.Get() != "" }, func() {
				clr := ui.ButtonBase().Key(key+"-clr").Label(L.ActionClear()).Style(
					s.Width(28), s.Height(28), s.Radius(14), s.NoShrink(true),
					s.Align(s.Center), s.Justify(s.Center),
				).OnClick(func() {
					sig.Set("")
					if onSubmit != nil {
						onSubmit()
					}
				})
				clr.Children(func() {
					ui.Icon(icXCircle).Style(s.Width(17), s.Height(17), s.TextColor(mc.OnSurfaceVariant))
				})
			})
		}
	})
}

// m3DeliveryModeLabel converts an internal resolver delivery mode identifier
// into user-facing localized copy.
func m3DeliveryModeLabel(mode string) string {
	switch mode {
	case resolver.ModeDirectPlay:
		return L.MobDirectPlay()
	case resolver.ModeDirectStream:
		return L.MobDirectStream()
	case resolver.ModeLiveTranscode:
		return L.MobLiveTranscode()
	default:
		return strings.ReplaceAll(mode, "_", " ")
	}
}

// m3CodecLabel returns a clean uppercase display label for a codec name.
func m3CodecLabel(codec string) string {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "h264", "avc", "avc1":
		return "H.264"
	case "hevc", "h265", "hvc1":
		return "HEVC"
	case "av1", "av01":
		return "AV1"
	case "vp9":
		return "VP9"
	default:
		return strings.ToUpper(strings.TrimSpace(codec))
	}
}

// m3PosterTone deterministically picks a muted studio-poster accent color for a
// work code when no cover bitmap is available yet.
func m3PosterTone(code string) s.Color {
	h := fnv.New32a()
	_, _ = h.Write([]byte(code))
	return posterPalettes[int(h.Sum32())%len(posterPalettes)]
}

// m3ScanBar renders a Material 3 inline scan progress banner with a spinner,
// title, optional detail line, and determinate progress meter when pct is in
// [0, 100]. Pass pct < 0 for an indeterminate scan.
func m3ScanBar(mc mobileColors, key, title, subtitle string, pct int) {
	ui.Column().Key(key).Style(
		s.Width(s.Fill), s.Padding(12, 14), s.Gap(8),
		s.Radius(18), s.Background(mc.PrimaryContainer.Alpha(0.7)),
		s.BorderWidth(1), s.BorderColor(mc.Primary.Alpha(0.22)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(mc.OnPrimaryContainer), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(
					s.FontSize(13), s.FontWeight(600), s.TextColor(mc.OnPrimaryContainer),
					s.SingleLine(true), s.Ellipsis("…"),
				)
				if subtitle != "" {
					ui.Text(subtitle).Style(
						s.FontSize(12), s.TextColor(mc.OnPrimaryContainer.Alpha(0.82)),
						s.SingleLine(true), s.Ellipsis("…"),
					)
				}
			})
			if pct >= 0 {
				clamped := max(0, min(100, pct))
				ui.Text(fmt.Sprintf("%d%%", clamped)).Style(
					s.FontSize(12), s.FontWeight(600), s.FontFeatures("tnum"),
					s.TextColor(mc.OnPrimaryContainer), s.NoWrap(true), s.NoShrink(true),
				)
			}
		})
		if pct >= 0 {
			clamped := max(0, min(100, pct))
			ui.Meter(float64(clamped), 0, 100, &ui.MeterLevels{NormalColor: mc.Primary}).Label(title).Style(
				s.Width(s.Fill), s.Height(5), s.Radius(3), s.Background(mc.OnPrimaryContainer.Alpha(0.16)),
			)
		}
	})
}

// m3SyncWarningBanner renders a Material 3 error-container warning card for
// paused library-sync warnings, with an optional action button (e.g. Devices).
func m3SyncWarningBanner(mc mobileColors, key, title, body, actionLabel string, onAction func()) {
	ui.Column().Key(key).Style(
		s.Width(s.Fill), s.Padding(12, 14), s.Gap(8),
		s.Radius(18), s.Background(mc.ErrorContainer),
		s.BorderWidth(1), s.BorderColor(mc.Error.Alpha(0.28)),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Gap(10)).Children(func() {
			ui.Icon(icShieldAlert).Style(s.Width(19), s.Height(19), s.TextColor(mc.OnErrorContainer), s.NoShrink(true))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(title).Style(s.FontSize(13.5), s.FontWeight(700), s.TextColor(mc.OnErrorContainer))
				if body != "" {
					ui.Text(body).Style(s.FontSize(12), s.TextColor(mc.OnErrorContainer.Alpha(0.88)))
				}
			})
		})
		if actionLabel != "" && onAction != nil {
			ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
				btn := ui.ButtonBase().Key(key+"-act").Label(actionLabel).Style(
					s.Height(32), s.Padding(0, 12), s.Align(s.Center), s.Justify(s.Center),
					s.Overflow(s.Clip), s.Background(mc.OnErrorContainer.Alpha(0.14)), m3Morph(16),
				).OnClick(onAction)
				mobile.Ink(btn)
				btn.Children(func() {
					ui.Text(actionLabel).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(mc.OnErrorContainer), s.NoWrap(true))
				})
			})
		}
	})
}

// m3EmptyState renders a centered editorial empty state with a tinted circular
// icon container, title, and muted description.
func m3EmptyState(mc mobileColors, key string, icon *ui.SVG, title, body string) {
	ui.Column().Key(key).Style(
		s.Width(s.Fill), s.Padding(44, 24), s.Gap(10), s.Align(s.Center),
	).Children(func() {
		ui.Box().Style(
			s.Width(58), s.Height(58), s.Radius(29),
			s.Background(mc.SurfaceContainerHigh), s.Align(s.Center), s.Justify(s.Center),
		).Children(func() {
			ui.Icon(icon).Style(s.Width(26), s.Height(26), s.TextColor(mc.OnSurfaceVariant))
		})
		if title != "" {
			ui.Text(title).Style(s.FontSize(16), s.FontWeight(600), s.TextColor(mc.OnSurface), s.TextAlign(s.Center))
		}
		if body != "" {
			ui.Text(body).Style(s.FontSize(13), s.TextColor(mc.OnSurfaceVariant), s.TextAlign(s.Center))
		}
	})
}
