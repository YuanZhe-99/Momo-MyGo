package gui

import (
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// setupView renders the first-run tour shell matching design/SetupWelcome.html:
// a left illustration column on the window material beside the setup pane.
func (a *App) setupView() {
	p := a.pal()
	ui.Row().Key("setup-shell").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		// Left brand panel on window material.
		ui.Column().Style(
			s.Width(320), s.NoShrink(true), s.Height(s.Fill),
			s.Padding(32), s.Align(s.Center), s.Justify(s.Center), s.Gap(16),
		).DragWindow().Children(func() {
			brandMark(64)
			ui.Text(L.AppTitle()).Style(s.FontSize(24), s.FontWeight(700), s.TextColor(p.text))
			ui.Text(L.StatusLocalOnly()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		})

		// Right floating setup pane.
		ui.Column().Style(
			s.Grow(1), s.MinWidth(0), s.Padding(paneMargin),
			s.PaddingTop(func() float32 { return paneTop(titleRoom()) }),
		).Children(func() {
			ui.Column().Key("setup-pane").Style(
				s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(paneRadius), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(paneShadow),
			).Children(func() {
				a.paneHeader(paneHead{
					lead:  func() { brandMark(18) },
					title: L.SetupTitle(),
				})
				ui.ScrollView().Key("setup-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Padding(28), s.Gap(18)).Children(func() {
						ui.Text(L.SetupTitle()).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(p.text))
						ui.Text(L.SetupSubtitle()).Style(s.FontSize(fontBody), s.TextColor(p.muted))

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text(L.SetupLibNameLabel()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
							ui.TextInput(a.setupName).Key("setup-name").Style(s.Width(s.Fill))
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text(L.SetupRootLabel()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
							ui.TextInput(a.setupRoot).Placeholder("D:\\Media  /  /mnt/media").Key("setup-root").Style(s.Width(s.Fill))
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							ui.Text(L.SetupModeLabel()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
							a.modeCard("mode-index", !a.setupOrganize, L.SetupModeIndex(), L.SetupModeIndexDesc(), a.act(func() {
								a.setupOrganize = false
							}))
							a.modeCard("mode-organize", a.setupOrganize, L.SetupModeOrganize(), L.SetupModeOrganizeDesc(), a.act(func() {
								a.setupOrganize = true
							}))
						})

						a.region(func() any { return a.setupErr }, func() {
							if a.setupErr != "" {
								ui.Text(a.setupErr).Style(s.FontSize(13), s.TextColor(p.danger))
							}
						})

						ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
							ui.Button(L.ActionCreate()).Key("setup-create").Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(8, 16),
							).OnClick(func() { a.submitSetup() })
							ui.Button(L.ActionSkipSetup()).Key("setup-skip").Style(
								s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(8, 14),
							).OnClick(a.act(func() {
								pr := a.prefs
								pr.SkippedSetup = true
								a.savePrefs(pr)
							}))
						})
					})
				})
			})
		})
	})
}

func (a *App) modeCard(key string, selected bool, title, desc string, onClick func()) {
	p := a.pal()
	border := p.border
	bg := p.subtle
	if selected {
		border = p.tintBorder
		bg = p.tint
	}
	ui.ButtonBase().Key(key).Label(title).Style(
		s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(600), s.TextColor(p.text))
			ui.Text(desc).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
		})
	}).OnClick(onClick)
}

func (a *App) submitSetup() {
	name := strings.TrimSpace(a.setupName.Peek())
	if name == "" {
		name = L.SetupLibNameDefault()
	}
	root := strings.TrimSpace(a.setupRoot.Peek())
	info, err := os.Stat(root)
	if root == "" || err != nil || !info.IsDir() {
		a.setupErr = L.SetupErrorPath()
		a.changed()
		return
	}
	mode := storage.ModeIndexOnly
	if a.setupOrganize {
		mode = storage.ModeOrganize
	}
	a.setupErr = ""
	a.async(func() {
		_, err := a.node.CreateLibrary(a.ctx, core.CreateLibraryInput{
			Name:  name,
			Roots: []string{root},
			Mode:  mode,
		})
		a.later(func() {
			if err != nil {
				a.setupErr = L.SetupErrorPath()
				return
			}
			a.page = pageHome
		})
	})
}
