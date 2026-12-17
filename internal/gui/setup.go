package gui

import (
	"os"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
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
				headTitle := L.SetupTitle()
				if a.addingLibrary {
					headTitle = L.SetupAddLibraryTitle()
				}
				a.paneHeader(paneHead{
					lead:  func() { brandMark(18) },
					title: headTitle,
					badge: func() {
						if !a.addingLibrary {
							step := "1"
							if a.setupStep == 1 {
								step = "2"
							}
							a.pill(L.SetupStepOf(step), p.accentText, p.tint)
						}
					},
					actions: func() {
						if !a.addingLibrary {
							a.segButtons([]choiceOpt{
								{key: "setup-lang-en", label: "EN", active: a.prefs.Language == "en" || a.prefs.Language == "", onClick: func() { a.setLanguage("en") }},
								{key: "setup-lang-zh", label: "简中", active: a.prefs.Language == "zh-Hans", onClick: func() { a.setLanguage("zh-Hans") }},
								{key: "setup-lang-tw", label: "繁中", active: a.prefs.Language == "zh-Hant", onClick: func() { a.setLanguage("zh-Hant") }},
								{key: "setup-lang-ja", label: "日本語", active: a.prefs.Language == "ja", onClick: func() { a.setLanguage("ja") }},
							})
						}
					},
				})
				ui.ScrollView().Key("setup-scroll").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
					if a.setupStep == 1 && !a.addingLibrary {
						a.setupMoreBody()
						return
					}
					ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Padding(28), s.Gap(18)).Children(func() {
						ui.Text(headTitle).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(p.text))
						ui.Text(L.SetupSubtitle()).Style(s.FontSize(fontBody), s.TextColor(p.muted))

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text(L.SetupLibNameLabel()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
							ui.TextInput(a.setupName).Key("setup-name").Style(s.Width(s.Fill))
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							ui.Text(L.SetupRootLabel()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
							ph := "D:\\Media  /  /mnt/media"
							if runtime.GOOS == "darwin" {
								ph = "/Users/you/Movies  /  /Volumes/Media"
							}
							ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
								ui.TextInput(a.setupRoot).Placeholder(ph).Key("setup-root").Style(s.Grow(1))
								ui.Button(L.ActionChooseFolder()).Key("setup-browse").Style(
									s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(7, 12),
									s.BorderWidth(1), s.BorderColor(p.border), s.NoShrink(true),
								).OnClick(func() {
									a.pickSetupFolder()
								})
							})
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

						ui.Row().Style(s.Gap(10), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.Button(L.ActionCreate()).Key("setup-create").Style(
								s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(8, 16),
							).OnClick(func() { a.submitSetup() })
							if !a.addingLibrary {
								ui.Button(L.SetupMoreTitle()).Key("setup-next-more").Style(
									s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(8, 14),
									s.BorderWidth(1), s.BorderColor(p.border),
								).OnClick(a.act(func() { a.setupStep = 1 }))
							}
							ui.Button(L.ActionSkipSetup()).Key("setup-skip").Style(
								s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(8, 14),
							).OnClick(a.act(func() {
								a.addingLibrary = false
								a.setupStep = 0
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

// setupMoreBody renders Step 2 of the first-run setup tour matching
// design/SetupMore.html: optional shortcuts to Import, Pair, and Fetch plus
// AV1-off-by-default reassurance.
func (a *App) setupMoreBody() {
	p := a.pal()
	enterPage := func(target page, openPair bool) func() {
		return a.act(func() {
			a.setupStep = 0
			a.addingLibrary = false
			pr := a.prefs
			pr.SkippedSetup = true
			a.savePrefs(pr)
			a.page = target
			if openPair {
				a.pairOpen = true
			}
		})
	}
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(640), s.Padding(28), s.Gap(16)).Children(func() {
		ui.Text(L.SetupMoreTitle()).Style(s.FontSize(fontTitle), s.FontWeight(700), s.TextColor(p.text))
		ui.Text(L.SetupMoreLead()).Style(s.FontSize(fontBody), s.TextColor(p.muted))

		a.modeCard("setup-more-import", false, L.SetupMoreImport(), L.SetupMoreImportDesc(), enterPage(pageImport, false))
		a.modeCard("setup-more-pair", false, L.SetupMorePair(), L.SetupMorePairDesc(), enterPage(pageNodes, true))
		a.modeCard("setup-more-fetch", false, L.SetupMoreFetch(), L.SetupMoreFetchDesc(), enterPage(pageSources, false))

		ui.Row().Style(
			s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCtl),
			s.Background(p.subtle), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Gap(10),
		).Children(func() {
			ui.Icon(icShield).Style(s.Width(16), s.Height(16), s.TextColor(p.success), s.NoShrink(true))
			ui.Text(L.SetupMoreAV1Note()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
		})

		ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Button(L.ActionBack()).Key("setup-more-back").Style(
				s.Background(p.subtle), s.TextColor(p.text), s.Radius(radiusCtl), s.Padding(8, 14),
			).OnClick(a.act(func() { a.setupStep = 0 }))
			ui.Button(L.SetupOpenApp()).Key("setup-more-open").Style(
				s.Background(p.accent), s.TextColor(p.onAccent), s.Radius(radiusCtl), s.Padding(8, 16),
			).OnClick(enterPage(pageHome, false))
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

func (a *App) pickSetupFolder() {
	if a.window == nil {
		return
	}
	win := a.window
	cur := strings.TrimSpace(a.setupRoot.Peek())
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             L.ActionChooseFolder(),
			DefaultPath:       cur,
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		chosen := paths[0]
		a.later(func() {
			a.setupRoot.Set(chosen)
			a.setupErr = ""
		})
	})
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
		lib, err := a.node.CreateLibrary(a.ctx, core.CreateLibraryInput{
			Name:  name,
			Roots: []string{root},
			Mode:  mode,
		})
		a.later(func() {
			if err != nil {
				a.setupErr = L.SetupErrorPath()
				return
			}
			a.addingLibrary = false
			a.page = pageHome
			a.Refresh()
		})
		if err == nil {
			_, _ = a.node.ScanLibrary(a.ctx, lib.LibraryID)
			a.later(func() { a.Refresh() })
		}
	})
}
