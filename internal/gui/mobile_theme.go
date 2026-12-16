package gui

import (
	s "github.com/egoist/mygo/style"

	"github.com/YuanZhe-99/Momo-MyGo/internal/androidhost"
)

// Mobile Material Design 3 Expressive geometry tokens matching design/Mobile.html.
const (
	mobileSplitMinW     float32 = 600
	mobileSplitMinH     float32 = 480
	mobileSplitMinRatio float32 = 0.82
	mobileDockH         float32 = 62
	mobileDockBottom    float32 = 14
	mobileRailW         float32 = 76
	mobileFoldLeftW     float32 = 320
	mobileCardRadius    float32 = 20
	mobileChipRadius    float32 = 16
	mobilePillRadius    float32 = 999
)

// mobileColors holds the Material Design 3 tonal palette for Android views.
type mobileColors struct {
	Dark bool

	Primary              s.Color
	OnPrimary            s.Color
	PrimaryContainer     s.Color
	OnPrimaryContainer   s.Color
	SecondaryContainer   s.Color
	OnSecondaryContainer s.Color

	Surface              s.Color
	SurfaceContainerLow  s.Color
	SurfaceContainer     s.Color
	SurfaceContainerHigh s.Color
	OnSurface            s.Color
	OnSurfaceVariant     s.Color
	OutlineVariant       s.Color

	Success s.Color
	Warning s.Color
	Error   s.Color
}

func argbToColor(v uint32) s.Color {
	return s.RGBA(uint8(v>>16), uint8(v>>8), uint8(v), float32(uint8(v>>24))/255)
}

// resolveMobileColors returns Android 12+ Material You dynamic colors when
// pal.Available is true, otherwise Momo MyGo's Material 3 Expressive palette
// (#FCF8F8/#A2385A light, #161213/#FFB0C5 dark from design/README.md).
func resolveMobileColors(dark bool, pal androidhost.MaterialPalette) mobileColors {
	if pal.Available {
		if dark {
			return mobileColors{
				Dark:                 true,
				Primary:              argbToColor(pal.PrimaryDark),
				OnPrimary:            argbToColor(pal.OnPrimaryDark),
				PrimaryContainer:     argbToColor(pal.PrimaryContainerDark),
				OnPrimaryContainer:   argbToColor(pal.OnPrimaryContainerDark),
				SecondaryContainer:   argbToColor(pal.SecondaryContainerDark),
				OnSecondaryContainer: argbToColor(pal.OnSecondaryContainerDark),
				Surface:              argbToColor(pal.SurfaceDark),
				SurfaceContainerLow:  argbToColor(pal.SurfaceContainerLowDark),
				SurfaceContainer:     argbToColor(pal.SurfaceContainerDark),
				SurfaceContainerHigh: argbToColor(pal.SurfaceContainerHighDark),
				OnSurface:            argbToColor(pal.OnSurfaceDark),
				OnSurfaceVariant:     argbToColor(pal.OnSurfaceVariantDark),
				OutlineVariant:       argbToColor(pal.OutlineVariantDark),
				Success:              s.Hex("#4ADE80"),
				Warning:              s.Hex("#FBBF24"),
				Error:                s.Hex("#F87171"),
			}
		}
		return mobileColors{
			Dark:                 false,
			Primary:              argbToColor(pal.PrimaryLight),
			OnPrimary:            argbToColor(pal.OnPrimaryLight),
			PrimaryContainer:     argbToColor(pal.PrimaryContainerLight),
			OnPrimaryContainer:   argbToColor(pal.OnPrimaryContainerLight),
			SecondaryContainer:   argbToColor(pal.SecondaryContainerLight),
			OnSecondaryContainer: argbToColor(pal.OnSecondaryContainerLight),
			Surface:              argbToColor(pal.SurfaceLight),
			SurfaceContainerLow:  argbToColor(pal.SurfaceContainerLowLight),
			SurfaceContainer:     argbToColor(pal.SurfaceContainerLight),
			SurfaceContainerHigh: argbToColor(pal.SurfaceContainerHighLight),
			OnSurface:            argbToColor(pal.OnSurfaceLight),
			OnSurfaceVariant:     argbToColor(pal.OnSurfaceVariantLight),
			OutlineVariant:       argbToColor(pal.OutlineVariantLight),
			Success:              s.Hex("#16A34A"),
			Warning:              s.Hex("#D97706"),
			Error:                s.Hex("#DC2626"),
		}
	}
	if dark {
		return mobileColors{
			Dark:                 true,
			Primary:              s.Hex("#FFB0C5"),
			OnPrimary:            s.Hex("#65052A"),
			PrimaryContainer:     s.Hex("#842043"),
			OnPrimaryContainer:   s.Hex("#FFD9E2"),
			SecondaryContainer:   s.Hex("#3B292E"),
			OnSecondaryContainer: s.Hex("#F5DDE2"),
			Surface:              s.Hex("#161213"),
			SurfaceContainerLow:  s.Hex("#1F1A1B"),
			SurfaceContainer:     s.Hex("#262022"),
			SurfaceContainerHigh: s.Hex("#312A2C"),
			OnSurface:            s.Hex("#EDE0E2"),
			OnSurfaceVariant:     s.Hex("#D5C2C6"),
			OutlineVariant:       s.Hex("#514347"),
			Success:              s.Hex("#4ADE80"),
			Warning:              s.Hex("#FBBF24"),
			Error:                s.Hex("#F87171"),
		}
	}
	return mobileColors{
		Dark:                 false,
		Primary:              s.Hex("#A2385A"),
		OnPrimary:            s.Hex("#FFFFFF"),
		PrimaryContainer:     s.Hex("#FFD9E2"),
		OnPrimaryContainer:   s.Hex("#3E001A"),
		SecondaryContainer:   s.Hex("#F8E4E8"),
		OnSecondaryContainer: s.Hex("#2B151B"),
		Surface:              s.Hex("#FCF8F8"),
		SurfaceContainerLow:  s.Hex("#F7F1F2"),
		SurfaceContainer:     s.Hex("#F1E9EB"),
		SurfaceContainerHigh: s.Hex("#EBE0E3"),
		OnSurface:            s.Hex("#201A1B"),
		OnSurfaceVariant:     s.Hex("#514347"),
		OutlineVariant:       s.Hex("#D5C2C6"),
		Success:              s.Hex("#16A34A"),
		Warning:              s.Hex("#D97706"),
		Error:                s.Hex("#DC2626"),
	}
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
