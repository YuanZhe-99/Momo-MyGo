package gui

import (
	"cmp"
	"math"
	"runtime"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Layout and timing of the first-run setup illustrations (design/frame.js,
// design/momo.css). Each scene is drawn in an artW×artH logical space and
// scaled to fit its column. The axonometric computer model and drawing helpers
// are ported from Kyokai (internal/gui/tourart.go) and Nextcloud MyGo
// (internal/gui/setupart.go), same author, AGPL-3.0-only (originally from
// EasyTier MyGo's tour, relicensed AGPL-3.0-only).
const (
	artW        float32 = 320
	artH        float32 = 560
	setupArtW   float32 = 380 // left illustration column width matching design/momo.css
	setupArtPad float32 = 20  // inset around the scaled illustration inside setupArtW
	artPeerR    float32 = 22  // round source/device node radius
	artDash     float32 = 3   // flow line dash length
	artDashGap  float32 = 7   // flow line gap length
	artFlowW    float32 = 2   // flow line stroke width

	artFlowTime = 900 * time.Millisecond
	artBob      = 5 * time.Second
)

// Fixed illustration colors: the computers are physical objects and keep their
// finish in both light and dark appearances, as do the status LED and the Momo
// peach gradient highlight.
var (
	artLED        = s.Hex("#34D399")
	artWhite      = s.Hex("#FFFFFF")
	artBrandStart = s.Hex("#FFB38A")
)

// artPlatform selects which operating system's computer computerModel draws;
// tests override it to exercise darwin, windows, and linux on one host.
var artPlatform = runtime.GOOS

// artPeachMark is the twin-leaf, curved-crease Momo peach silhouette from
// design/frame.js, drawn white on the step-0 brand tile.
var artPeachMark = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"><path fill-rule="evenodd" d="M12 8.9 C10.3 6.8 6.5 7.0 4.9 9.9 C3.3 12.8 4.4 16.7 7.6 19.3 C9.2 20.6 10.9 21.5 12 22.0 C13.1 21.5 14.8 20.6 16.4 19.3 C19.6 16.7 20.7 12.8 19.1 9.9 C17.5 7.0 13.7 6.8 12 8.9 Z M12.2 10.3 C13.7 11.4 14.3 13.1 13.8 15.0 C13.6 15.5 13.0 15.6 12.7 15.2 C12.5 14.9 12.5 14.6 12.6 14.2 C12.9 13.0 12.5 11.9 11.6 11.2 C11.3 10.9 11.4 10.3 11.8 10.2 C12.0 10.1 12.1 10.2 12.2 10.3 Z" fill="currentColor"/><path d="M12.5 5.9 C12.8 3.5 15.1 2.2 17.8 2.5 C17.3 4.9 15.2 6.2 12.5 5.9 Z" fill="currentColor"/><path d="M11.3 6.1 C9.1 6.3 7.3 5.2 6.9 3.3 C9.2 3.1 11.0 4.2 11.3 6.1 Z" fill="currentColor"/></svg>`))

// icArtPhone is the Lucide smartphone icon (ISC), shown on the step-1 Phone
// peer node.
var icArtPhone = svg(`<rect width="14" height="20" x="5" y="2" rx="2" ry="2"/><path d="M12 18h.01"/>`)

// appleLogo is Apple's mark from Simple Icons (icons/apple.svg, CC0 1.0),
// a trademark of Apple, shown only on this Mac's drawing.
var appleLogo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12.152 6.896c-.948 0-2.415-1.078-3.96-1.04-2.04.027-3.91 1.183-4.961 3.014-2.117 3.675-.546 9.103 1.519 12.09 1.013 1.454 2.208 3.09 3.792 3.039 1.52-.065 2.09-.987 3.935-.987 1.831 0 2.35.987 3.96.948 1.637-.026 2.676-1.48 3.676-2.948 1.156-1.688 1.636-3.325 1.662-3.415-.039-.013-3.182-1.221-3.22-4.857-.026-3.04 2.48-4.494 2.597-4.559-1.429-2.09-3.623-2.324-4.39-2.376-2-.156-3.675 1.09-4.61 1.09zM15.53 3.83c.843-1.012 1.4-2.427 1.245-3.83-1.207.052-2.662.805-3.532 1.818-.78.896-1.454 2.338-1.273 3.714 1.338.104 2.715-.688 3.559-1.701"/></svg>`))

// windowsLogo is the four-pane Windows mark (Wikimedia Commons, Windows logo -
// 2021.svg, public domain simple geometry), a trademark of Microsoft, shown
// only on this PC's drawing.
var windowsLogo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 4875 4875"><path fill="currentColor" d="M0 0h2311v2310H0zm2564 0h2311v2310H2564zM0 2564h2311v2311H0zm2564 0h2311v2311H2564"/></svg>`))

// linuxLogo is the Linux Tux mark from Simple Icons (icons/linux.svg, 16.36.0,
// CC0 1.0), a trademark of Linus Torvalds, shown only on Linux's drawing.
var linuxLogo = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="currentColor" d="M12.504 0c-.155 0-.315.008-.48.021-4.226.333-3.105 4.807-3.17 6.298-.076 1.092-.3 1.953-1.05 3.02-.885 1.051-2.127 2.75-2.716 4.521-.278.832-.41 1.684-.287 2.489a.424.424 0 00-.11.135c-.26.268-.45.6-.663.839-.199.199-.485.267-.797.4-.313.136-.658.269-.864.68-.09.189-.136.394-.132.602 0 .199.027.4.055.536.058.399.116.728.04.97-.249.68-.28 1.145-.106 1.484.174.334.535.47.94.601.81.2 1.91.135 2.774.6.926.466 1.866.67 2.616.47.526-.116.97-.464 1.208-.946.587-.003 1.23-.269 2.26-.334.699-.058 1.574.267 2.577.2.025.134.063.198.114.333l.003.003c.391.778 1.113 1.132 1.884 1.071.771-.06 1.592-.536 2.257-1.306.631-.765 1.683-1.084 2.378-1.503.348-.199.629-.469.649-.853.023-.4-.2-.811-.714-1.376v-.097l-.003-.003c-.17-.2-.25-.535-.338-.926-.085-.401-.182-.786-.492-1.046h-.003c-.059-.054-.123-.067-.188-.135a.357.357 0 00-.19-.064c.431-1.278.264-2.55-.173-3.694-.533-1.41-1.465-2.638-2.175-3.483-.796-1.005-1.576-1.957-1.56-3.368.026-2.152.236-6.133-3.544-6.139zm.529 3.405h.013c.213 0 .396.062.584.198.19.135.33.332.438.533.105.259.158.459.166.724 0-.02.006-.04.006-.06v.105a.086.086 0 01-.004-.021l-.004-.024a1.807 1.807 0 01-.15.706.953.953 0 01-.213.335.71.71 0 00-.088-.042c-.104-.045-.198-.064-.284-.133a1.312 1.312 0 00-.22-.066c.05-.06.146-.133.183-.198.053-.128.082-.264.088-.402v-.02a1.21 1.21 0 00-.061-.4c-.045-.134-.101-.2-.183-.333-.084-.066-.167-.132-.267-.132h-.016c-.093 0-.176.03-.262.132a.8.8 0 00-.205.334 1.18 1.18 0 00-.09.4v.019c.002.089.008.179.02.267-.193-.067-.438-.135-.607-.202a1.635 1.635 0 01-.018-.2v-.02a1.772 1.772 0 01.15-.768c.082-.22.232-.406.43-.533a.985.985 0 01.594-.2zm-2.962.059h.036c.142 0 .27.048.399.135.146.129.264.288.344.465.09.199.14.4.153.667v.004c.007.134.006.2-.002.266v.08c-.03.007-.056.018-.083.024-.152.055-.274.135-.393.2.012-.09.013-.18.003-.267v-.015c-.012-.133-.04-.2-.082-.333a.613.613 0 00-.166-.267.248.248 0 00-.183-.064h-.021c-.071.006-.13.04-.186.132a.552.552 0 00-.12.27.944.944 0 00-.023.33v.015c.012.135.037.2.08.334.046.134.098.2.166.268.01.009.02.018.034.024-.07.057-.117.07-.176.136a.304.304 0 01-.131.068 2.62 2.62 0 01-.275-.402 1.772 1.772 0 01-.155-.667 1.759 1.759 0 01.08-.668 1.43 1.43 0 01.283-.535c.128-.133.26-.2.418-.2zm1.37 1.706c.332 0 .733.065 1.216.399.293.2.523.269 1.052.468h.003c.255.136.405.266.478.399v-.131a.571.571 0 01.016.47c-.123.31-.516.643-1.063.842v.002c-.268.135-.501.333-.775.465-.276.135-.588.292-1.012.267a1.139 1.139 0 01-.448-.067 3.566 3.566 0 01-.322-.198c-.195-.135-.363-.332-.612-.465v-.005h-.005c-.4-.246-.616-.512-.686-.71-.07-.268-.005-.47.193-.6.224-.135.38-.271.483-.336.104-.074.143-.102.176-.131h.002v-.003c.169-.202.436-.47.839-.601.139-.036.294-.065.466-.065zm2.8 2.142c.358 1.417 1.196 3.475 1.735 4.473.286.534.855 1.659 1.102 3.024.156-.005.33.018.513.064.646-1.671-.546-3.467-1.089-3.966-.22-.2-.232-.335-.123-.335.59.534 1.365 1.572 1.646 2.757.13.535.16 1.104.021 1.67.067.028.135.06.205.067 1.032.534 1.413.938 1.23 1.537v-.043c-.06-.003-.12 0-.18 0h-.016c.151-.467-.182-.825-1.065-1.224-.915-.4-1.646-.336-1.77.465-.008.043-.013.066-.018.135-.068.023-.139.053-.209.064-.43.268-.662.669-.793 1.187-.13.533-.17 1.156-.205 1.869v.003c-.02.334-.17.838-.319 1.35-1.5 1.072-3.58 1.538-5.348.334a2.645 2.645 0 00-.402-.533 1.45 1.45 0 00-.275-.333c.182 0 .338-.03.465-.067a.615.615 0 00.314-.334c.108-.267 0-.697-.345-1.163-.345-.467-.931-.995-1.788-1.521-.63-.4-.986-.87-1.15-1.396-.165-.534-.143-1.085-.015-1.645.245-1.07.873-2.11 1.274-2.763.107-.065.037.135-.408.974-.396.751-1.14 2.497-.122 3.854a8.123 8.123 0 01.647-2.876c.564-1.278 1.743-3.504 1.836-5.268.048.036.217.135.289.202.218.133.38.333.59.465.21.201.477.335.876.335.039.003.075.006.11.006.412 0 .73-.134.997-.268.29-.134.52-.334.74-.4h.005c.467-.135.835-.402 1.044-.7zm2.185 8.958c.037.6.343 1.245.882 1.377.588.134 1.434-.333 1.791-.765l.211-.01c.315-.007.577.01.847.268l.003.003c.208.199.305.53.391.876.085.4.154.78.409 1.066.486.527.645.906.636 1.14l.003-.007v.018l-.003-.012c-.015.262-.185.396-.498.595-.63.401-1.746.712-2.457 1.57-.618.737-1.37 1.14-2.036 1.191-.664.053-1.237-.2-1.574-.898l-.005-.003c-.21-.4-.12-1.025.056-1.69.176-.668.428-1.344.463-1.897.037-.714.076-1.335.195-1.814.12-.465.308-.797.641-.984l.045-.022zm-10.814.049h.01c.053 0 .105.005.157.014.376.055.706.333 1.023.752l.91 1.664.003.003c.243.533.754 1.064 1.189 1.637.434.598.77 1.131.729 1.57v.006c-.057.744-.48 1.148-1.125 1.294-.645.135-1.52.002-2.395-.464-.968-.536-2.118-.469-2.857-.602-.369-.066-.61-.2-.723-.4-.11-.2-.113-.602.123-1.23v-.004l.002-.003c.117-.334.03-.752-.027-1.118-.055-.401-.083-.71.043-.94.16-.334.396-.4.69-.533.294-.135.64-.202.915-.47h.002v-.002c.256-.268.445-.601.668-.838.19-.201.38-.336.663-.336zm7.159-9.074c-.435.201-.945.535-1.488.535-.542 0-.97-.267-1.28-.466-.154-.134-.28-.268-.373-.335-.164-.134-.144-.333-.074-.333.109.016.129.134.199.2.096.066.215.2.36.333.292.2.68.467 1.167.467.485 0 1.053-.267 1.398-.466.195-.135.445-.334.648-.467.156-.136.149-.267.279-.267.128.016.034.134-.147.332a8.097 8.097 0 01-.69.468zm-1.082-1.583V5.64c-.006-.02.013-.042.029-.05.074-.043.18-.027.26.004.063 0 .16.067.15.135-.006.049-.085.066-.135.066-.055 0-.092-.043-.141-.068-.052-.018-.146-.008-.163-.065zm-.551 0c-.02.058-.113.049-.166.066-.047.025-.086.068-.14.068-.05 0-.13-.02-.136-.068-.01-.066.088-.133.15-.133.08-.031.184-.047.259-.005.019.009.036.03.03.05v.02h.003z"/></svg>`))

// setupArtLabels carries localized captions for the first-run setup
// illustration supplied by the caller from the ARB locale catalogs.
type setupArtLabels struct {
	localDrive string // step 0 left node caption
	appTitle   string // step 0 center brand tile caption
	nasFolder  string // step 0 right node caption
	private    string // step 0 center chip caption
	importData string // step 1 left node caption
	phone      string // step 1 center node caption
	otherPC    string // step 1 right node caption
	thisDevice string // bottom computer caption
}

// setupArtState describes the first-run setup illustration to draw.
type setupArtState struct {
	step   int            // 0: Welcome / add library; 1: optional connections
	labels setupArtLabels // localized captions for the active locale
	still  bool           // Reduce Motion: disables bobbing and moving dashes
}

// artColors holds the resolved theme colors for a single illustration frame.
type artColors struct {
	text, muted, card, edge, flow, brand s.Color
}

// artPainter draws setup illustration primitives inside the artW×artH space.
type artPainter struct {
	p   *ui.Painter
	col artColors
	now time.Time
	st  setupArtState
}

// setupArtColumn builds the left illustration column beside the setup pane on
// the window material, clearing macOS traffic-light buttons when present.
//
// Inputs:
//   - labels: returns localized captions for the active locale; when nil,
//     captions are omitted.
//
// Side effects: subscribes to a.rev via show so changes to setupStep,
// addingLibrary, accent, theme, or language rebuild the illustration canvas.
func (a *App) setupArtColumn(labels func() setupArtLabels) {
	type artKey struct {
		step   int
		labels setupArtLabels
		accent string
		theme  string
	}
	ui.Column().Key("setup-art").Style(
		s.Width(setupArtW), s.NoShrink(true), s.Height(s.Fill),
		s.PaddingTop(func() float32 { return titleRoom().Bottom }),
	).DragWindow().Children(func() {
		ui.Box().Key("setup-art-stage").Style(
			s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Overflow(s.Clip),
		).Children(func() {
			show(a, func() artKey {
				step := 0
				if a.setupStep == 1 && !a.addingLibrary {
					step = 1
				}
				var lbl setupArtLabels
				if labels != nil {
					lbl = labels()
				}
				return artKey{
					step:   step,
					labels: lbl,
					accent: a.prefs.Accent,
					theme:  a.prefs.Theme,
				}
			}, func(k artKey) {
				pal := palFor(k.accent)
				st := setupArtState{step: k.step, labels: k.labels}
				art := ui.Box().Key("setup-art-canvas").Style(
					s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				)
				art.Draw(func(p *ui.Painter, r ui.Rect) {
					cur := st
					cur.still = p.ReduceMotion()
					drawSetupArt(p, ui.Rect{
						X: r.X + setupArtPad,
						Y: r.Y + setupArtPad,
						W: r.W - 2*setupArtPad,
						H: r.H - 2*setupArtPad,
					}, cur, pal)
				})
			})
		})
	})
}

// drawSetupArt renders the setup illustration for st centered and scaled to
// fit inside r using colors from pal resolved against p.Theme().
//
// Inputs:
//   - p: target painter for the current frame.
//   - r: destination bounds in DIPs; empty or negative bounds are a no-op.
//   - st: step, localized labels, and Reduce Motion flag.
//   - pal: active palette; defaults to systemPal when nil.
//
// Side effects: calls p.AnimationFrame while st.still is false so moving flow
// dashes and the gentle 5 s computer bob keep advancing.
func drawSetupArt(p *ui.Painter, r ui.Rect, st setupArtState, pal *palette) {
	scale := min(r.W/artW, r.H/artH)
	if scale <= 0 {
		return
	}
	if pal == nil {
		pal = &systemPal
	}
	th := p.Theme()
	resolve := func(c s.Color) s.Color {
		if th == nil {
			return c
		}
		return th.Resolve(c)
	}
	col := artColors{
		text:  resolve(pal.text),
		muted: resolve(pal.muted),
		card:  resolve(pal.pane),
		edge:  resolve(pal.border),
		flow:  resolve(pal.accent),
		brand: resolve(brandPeach),
	}
	if !st.still {
		p.AnimationFrame()
	}
	ox, oy := r.X+(r.W-artW*scale)/2, r.Y+(r.H-artH*scale)/2
	d := artPainter{p: p, col: col, now: p.Now(), st: st}
	p.Transform(ui.Scaling(scale, scale).Then(ui.Translation(ox, oy)).Around(0, 0), func() {
		d.scene()
	})
}

// phase returns normalized loop progress in [0, 1) for period, or 0 when still.
func (d artPainter) phase(period time.Duration) float32 {
	if d.st.still {
		return 0
	}
	pm := period.Milliseconds()
	if pm <= 0 {
		return 0
	}
	m := d.now.UnixMilli() % pm
	if m < 0 {
		m += pm
	}
	return float32(m) / float32(pm)
}

// bob returns the vertical float offset of the computer in logical units,
// oscillating smoothly between 0 and -5 over artBob (0 when still).
func (d artPainter) bob() float32 {
	if d.st.still {
		return 0
	}
	return -2.5 + 2.5*float32(math.Cos(2*math.Pi*float64(d.phase(artBob))))
}

// text draws label centered horizontally on x with its top at y, clamped inside
// the artW×artH canvas so long localized captions do not clip at the edges.
func (d artPainter) text(x, y float32, label string, size float32, weight int, c s.Color) {
	if c.A == 0 || label == "" {
		return
	}
	l := d.p.ShapeText(label, s.Of(s.FontSize(size), s.FontWeight(s.Weight(weight))), artW-8)
	x0 := max(float32(4), min(x-l.Width/2, artW-4-l.Width))
	d.p.Text(l, x0, y, c)
}

// flow draws a 3/7 dashed line from (x0, y0) to (x1, y1); when moving is true
// and Reduce Motion is off, dashes travel toward the endpoint.
func (d artPainter) flow(x0, y0, x1, y1 float32, c s.Color, moving bool) {
	dx, dy := x1-x0, y1-y0
	n := float32(math.Hypot(float64(dx), float64(dy)))
	if n == 0 || c.A == 0 {
		return
	}
	period := artDash + artDashGap
	off := float32(0)
	if moving {
		off = d.phase(artFlowTime) * period
	}
	var path ui.Path
	for pos := off - period; pos < n; pos += period {
		a, b := max(pos, 0), min(pos+artDash, n)
		if b <= a {
			continue
		}
		path.MoveTo(x0+dx*a/n, y0+dy*a/n).LineTo(x0+dx*b/n, y0+dy*b/n)
	}
	d.p.StrokePath(&path, artFlowW, c)
}

// peer draws a circular source or device node centered at (x, y) with its icon
// tinted in tone and an optional muted caption above it.
func (d artPainter) peer(x, y float32, icon *ui.SVG, label string, tone s.Color) {
	node := (&ui.Path{}).Circle(x, y, artPeerR)
	d.p.FillPath(node, d.col.card)
	d.p.StrokePath(node, 1.5, d.col.edge)
	if icon != nil {
		d.p.Icon(icon, ui.Rect{X: x - 10, Y: y - 10, W: 20, H: 20}, tone)
	}
	if label != "" {
		d.text(x, y-42, label, fontSmall, 400, d.col.muted)
	}
}

// chip draws a pill-shaped label with an optional leading icon centered on
// (x, y), clamped within the artW canvas.
func (d artPainter) chip(x, y float32, icon *ui.SVG, label string, ink s.Color) {
	if label == "" {
		return
	}
	l := d.p.ShapeText(label, s.Of(s.FontSize(fontSmall), s.FontWeight(500)), 0)
	iw := float32(0)
	if icon != nil {
		iw = 19
	}
	cw := l.Width + 22 + iw
	x0 := max(float32(4), min(x-cw/2, artW-4-cw))
	box := ui.Rect{X: x0, Y: y - 13, W: cw, H: 26}
	d.p.Fill(box, d.col.card, 13)
	d.p.Border(box, d.col.edge, 1, 13)
	if icon != nil {
		d.p.Icon(icon, ui.Rect{X: x0 + 11, Y: y - 7, W: 14, H: 14}, ink)
	}
	d.p.Text(l, x0+11+iw, y-l.Height/2, d.col.text)
}

// computer draws the host computer for artPlatform with its top center at
// (x, y) and its green front status LED lit.
func (d artPainter) computer(x, y float32) {
	m := computerModel(artPlatform)
	m.draw(d.p, x, y)
	d.p.FillPath((&ui.Path{}).Circle(x+m.led[0], y+m.led[1], 2.4), artLED)
}

// scene draws the active setup step matching design/frame.js: step 0 shows
// Local drive, the Momo MyGo peach tile, NAS folder, and the privacy chip
// flowing into this computer; step 1 shows Import, Phone, and Other PC flowing
// into this computer.
func (d artPainter) scene() {
	c, l := d.col, d.st.labels
	const cx, cy float32 = 160, 350
	if d.st.step == 1 {
		d.flow(60, 192, cx-24, cy-28, c.brand, true)
		d.flow(160, 142, cx, cy-38, c.flow, true)
		d.flow(260, 192, cx+24, cy-28, c.flow, true)
		d.peer(60, 170, icDownload, l.importData, c.brand)
		d.peer(160, 120, icArtPhone, l.phone, c.text)
		d.peer(260, 170, icMonitor, l.otherPC, c.text)
	} else {
		d.flow(62, 192, cx-22, cy-30, c.flow, true)
		d.flow(160, 146, cx, cy-38, c.flow, true)
		d.flow(258, 192, cx+22, cy-30, c.flow, true)
		d.peer(62, 170, icHardDrive, l.localDrive, c.text)
		d.p.FillGradient(ui.Rect{X: 132, Y: 96, W: 56, H: 56}, ui.LinearGradient{
			From:  artBrandStart,
			To:    c.brand,
			Angle: 135,
		}, 16)
		d.p.Icon(artPeachMark, ui.Rect{X: 142, Y: 106, W: 36, H: 36}, artWhite)
		d.text(160, 72, l.appTitle, fontSmall, 600, c.muted)
		d.peer(258, 170, icFolder, l.nasFolder, c.text)
		d.chip(cx, 258, icLock, l.private, c.muted)
	}
	d.computer(cx, cy+d.bob())
	d.text(cx, cy+104, l.thisDevice, 13, 600, c.text)
}

// boxModel is a rounded box seen from the front left, above, without
// perspective: a computer. Sizes are in model units; the front is at -z and
// the top is at y = 0.
type boxModel struct {
	w, d, h, r float64
	zoom       float64
	top        [2]s.Color // top gradient, from back to front
	side       s.Color    // base side color before directional lighting
	edge       s.Color    // top rim stroke
	logo       *ui.SVG    // system mark laid flat on the top plane
	logoColor  s.Color
	logoSize   float32
}

// Axonometric projection basis shared by every computer model: a point
// (x, y, z) maps to (viewX·(x, z), viewY·(x, z) − y), raising the right side
// and bringing the front down toward the viewer.
var (
	viewX = [2]float64{0.906, -0.423}
	viewY = [2]float64{-0.211, -0.453}
)

// computerModel returns the projected computer geometry for goos: a Mac mini
// on darwin, a dark box with Tux on linux, and a Windows Dev Kit otherwise.
//
// Notes: the system's mark lies square on the top face with its top edge
// toward the back (+z), matching the physical hardware.
func computerModel(goos string) projectedBox {
	m := boxModel{
		w: 150, d: 110, h: 12, r: 10, zoom: 1.25,
		top:  [2]s.Color{s.Hex("#6E6E72"), s.Hex("#3A3A3D")},
		side: s.RGB(58, 58, 61),
		edge: s.RGBA(255, 255, 255, 0.18),
		logo: windowsLogo, logoColor: s.RGBA(18, 18, 20, 0.5), logoSize: 20,
	}
	led := [2]float64{55, -6} // front-face LED position: x and height
	if goos == "linux" {
		m.logo, m.logoSize = linuxLogo, 26
	}
	if goos == "darwin" {
		m = boxModel{
			w: 110, d: 110, h: 34, r: 20, zoom: 1.25,
			top:  [2]s.Color{s.Hex("#FBFBFC"), s.Hex("#D2D2D6")},
			side: s.RGB(230, 230, 234),
			edge: s.RGBA(0, 0, 0, 0.1),
			logo: appleLogo, logoColor: s.Hex("#1D1D1F"), logoSize: 30,
		}
		led = [2]float64{38, -19}
	}
	pb := m.project()
	pb.led = pb.at(led[0], led[1], -m.d/2-0.3)
	return pb
}

// projectedBox holds a projected boxModel in illustration units around the
// center of its top face.
type projectedBox struct {
	m      boxModel
	top    [][2]float32
	bottom [][2]float32
	quads  [][4][2]float32
	stops  []ui.GradientStop
	led    [2]float32
	logoT  ui.Matrix
	at     func(x, y, z float64) [2]float32
}

// project computes the top and bottom rounded outlines of m, the viewer-facing
// side quads with left-to-right directional shading stops, and the affine
// transform laying the top-face logo flat onto the box.
func (m boxModel) project() projectedBox {
	at := func(x, y, z float64) [2]float32 {
		return [2]float32{
			float32((viewX[0]*x + viewX[1]*z) * m.zoom),
			float32((viewY[0]*x + viewY[1]*z - y) * m.zoom),
		}
	}
	// Outline assembled from four quarter circles.
	const n = 6
	hw, hd, r := m.w/2, m.d/2, m.r
	var ring [][2]float64
	for _, k := range [][3]float64{
		{hw - r, hd - r, 0},
		{-(hw - r), hd - r, 90},
		{-(hw - r), -(hd - r), 180},
		{hw - r, -(hd - r), 270},
	} {
		for i := 0; i <= n; i++ {
			t := (k[2] + 90*float64(i)/n) * math.Pi / 180
			ring = append(ring, [2]float64{k[0] + r*math.Cos(t), k[1] + r*math.Sin(t)})
		}
	}
	pb := projectedBox{m: m, at: at}
	for _, q := range ring {
		pb.top = append(pb.top, at(q[0], 0, q[1]))
		pb.bottom = append(pb.bottom, at(q[0], -m.h, q[1]))
	}
	// Sides facing the viewer (outward normal points downward in image space),
	// lit from the front left.
	type lit struct {
		x float32
		c s.Color
	}
	var shades []lit
	lx, lz := -0.35, -0.94
	minX, maxX := float32(math.Inf(1)), float32(math.Inf(-1))
	for i := range ring {
		p, q := ring[i], ring[(i+1)%len(ring)]
		dx, dz := q[0]-p[0], q[1]-p[1]
		l := math.Hypot(dx, dz)
		if l < 0.01 {
			continue
		}
		nx, nz := dz/l, -dx/l
		if nx*(p[0]+q[0])+nz*(p[1]+q[1]) < 0 {
			nx, nz = -nx, -nz
		}
		if viewY[0]*nx+viewY[1]*nz <= 0 {
			continue
		}
		quad := [4][2]float32{
			at(p[0], 0, p[1]),
			at(q[0], 0, q[1]),
			at(q[0], -m.h, q[1]),
			at(p[0], -m.h, p[1]),
		}
		pb.quads = append(pb.quads, quad)
		mid := (quad[0][0] + quad[1][0] + quad[2][0] + quad[3][0]) / 4
		k := float32(0.62 + 0.42*max(0, nx*lx+nz*lz))
		shades = append(shades, lit{mid, scaleColor(m.side, k)})
		for _, v := range quad {
			minX, maxX = min(minX, v[0]), max(maxX, v[0])
		}
	}
	slices.SortFunc(shades, func(a, b lit) int { return cmp.Compare(a.x, b.x) })
	if span := maxX - minX; span > 0 {
		for _, sh := range shades {
			pb.stops = append(pb.stops, ui.GradientStop{Color: sh.c, At: (sh.x - minX) / span})
		}
	}
	// Affine transform for the top plane around its center (scale, horizontal
	// skew, then clockwise rotation), with the logo's top edge toward the back.
	o, ux, dv := at(0, 0, 0), at(10, 0, 0), at(0, 0, -10)
	sx, sy, skew, turn := affineParts(
		float64(ux[0]-o[0])/10, float64(ux[1]-o[1])/10,
		float64(dv[0]-o[0])/10, float64(dv[1]-o[1])/10,
	)
	pb.logoT = ui.Scaling(float32(sx), float32(sy)).
		Then(ui.Skewing(float32(skew), 0)).
		Then(ui.Rotation(float32(turn)))
	return pb
}

// affineParts decomposes the linear map x' = a·x + c·y, y' = b·x + d·y into a
// scale (sx, sy), followed by a horizontal skew of skew degrees, followed by a
// clockwise turn of turn degrees matching ui.Matrix builders.
//
// Notes: the map must preserve orientation (a·d − b·c > 0), as a top face seen
// from above does.
func affineParts(a, b, c, d float64) (sx, sy, skew, turn float64) {
	sx, theta := math.Hypot(a, b), math.Atan2(b, a)
	slant := math.Cos(theta)*c + math.Sin(theta)*d
	sy = -math.Sin(theta)*c + math.Cos(theta)*d
	return sx, sy, math.Atan(slant/sy) * 180 / math.Pi, theta * 180 / math.Pi
}

// scaleColor multiplies the RGB channels of c by k, clamping each to [0, 255]
// and preserving the original alpha channel.
func scaleColor(c s.Color, k float32) s.Color {
	f := func(v uint8) uint8 { return uint8(min(255, max(0, float32(v)*k+0.5))) }
	return s.RGBA(f(c.R), f(c.G), f(c.B), float32(c.A)/255)
}

// poly builds a closed ui.Path connecting pts translated by (x, y).
func poly(pts [][2]float32, x, y float32) *ui.Path {
	var p ui.Path
	for i, v := range pts {
		if i == 0 {
			p.MoveTo(x+v[0], y+v[1])
		} else {
			p.LineTo(x+v[0], y+v[1])
		}
	}
	return p.Close()
}

// draw paints pb onto p with its top center at (x, y): layered ground shadow,
// shaded sides, top gradient and rim, and the projected system mark.
func (pb projectedBox) draw(p *ui.Painter, x, y float32) {
	m := pb.m
	x0, x1, y1 := float32(math.Inf(1)), float32(math.Inf(-1)), float32(math.Inf(-1))
	for _, v := range pb.bottom {
		x0, x1, y1 = min(x0, v[0]), max(x1, v[0]), max(y1, v[1])
	}
	// Soft ground shadow composed from two concentric squashed ovals.
	cx, cy, rx := x+(x0+x1)/2, y+y1+3, (x1-x0)/2
	p.Transform(ui.Scaling(1, 0.13).Around(cx, cy), func() {
		p.FillPath((&ui.Path{}).Circle(cx, cy, rx*1.02), s.RGBA(0, 0, 0, 0.07))
		p.FillPath((&ui.Path{}).Circle(cx, cy, rx*0.82), s.RGBA(0, 0, 0, 0.08))
	})
	var sides ui.Path
	for _, q := range pb.quads {
		sides.MoveTo(x+q[0][0], y+q[0][1]).
			LineTo(x+q[1][0], y+q[1][1]).
			LineTo(x+q[2][0], y+q[2][1]).
			LineTo(x+q[3][0], y+q[3][1]).Close()
	}
	if len(pb.stops) > 0 {
		g := ui.LinearGradient{
			From:  pb.stops[0].Color,
			To:    pb.stops[len(pb.stops)-1].Color,
			Angle: 90,
			Stops: pb.stops,
		}
		p.FillPathGradient(&sides, g)
		p.StrokePathGradient(&sides, 0.6, g)
	}
	top := poly(pb.top, x, y)
	p.FillPathGradient(top, ui.LinearGradient{From: m.top[0], To: m.top[1], Angle: 180})
	p.StrokePath(top, 1, m.edge)
	if m.logo != nil {
		sz := m.logoSize
		p.Transform(pb.logoT.Around(x, y), func() {
			p.Icon(m.logo, ui.Rect{X: x - sz/2, Y: y - sz/2, W: sz, H: sz}, m.logoColor)
		})
	}
}
