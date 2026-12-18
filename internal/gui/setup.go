package gui

import (
	"os"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/core"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

// setupArtLabelsForApp builds the localized caption set for tourart.go's
// first-run illustration using artPlatform for the bottom computer caption.
func setupArtLabelsForApp() setupArtLabels {
	return setupArtLabels{
		localDrive: L.SetupArtLocalDrive(),
		appTitle:   L.AppTitle(),
		nasFolder:  L.SetupArtNasFolder(),
		private:    L.SetupArtPrivate(),
		importData: L.NavImport(),
		phone:      L.SetupArtPhone(),
		otherPC:    L.SetupArtOtherPC(),
		thisDevice: machineNameForOS(artPlatform),
	}
}

// setupView renders the first-run tour shell matching design/SetupWelcome.html
// and design/SetupMore.html: the axonometric illustration column on the window
// material beside the floating setup pane.
func (a *App) setupView() {
	c := ui.Current()
	p := a.pal()
	curLang := a.effectiveLanguage(c)
	isMore := a.setupStep == 1 && !a.addingLibrary

	ui.Row().Key("setup-shell").Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		// Left 3D axonometric illustration column on window material (tourart.go).
		a.setupArtColumn(setupArtLabelsForApp)

		// Right floating setup pane.
		ui.Column().Style(
			s.Grow(1), s.MinWidth(0), s.Padding(paneMargin, paneMargin, paneMargin, 0),
			s.PaddingTop(func() float32 { return paneTop(titleRoom()) }),
		).Children(func() {
			ui.Column().Key("setup-pane").Style(
				s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Radius(paneRadius), s.Overflow(s.Clip),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border), s.Shadow(paneShadow),
			).Children(func() {
				head := paneHead{
					actions: func() {
						if a.addingLibrary {
							return
						}
						if isMore {
							ui.Text(L.SetupOptional()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.NoWrap(true))
							return
						}
						segControl(p, "setup-lang", []segOpt{
							{key: "setup-lang-en", label: "EN", active: curLang == "en", onClick: func() { a.chooseLanguage("en") }},
							{key: "setup-lang-zh", label: "简中", active: curLang == "zh-Hans", onClick: func() { a.chooseLanguage("zh-Hans") }},
							{key: "setup-lang-tw", label: "繁中", active: curLang == "zh-Hant", onClick: func() { a.chooseLanguage("zh-Hant") }},
							{key: "setup-lang-ja", label: "日本語", active: curLang == "ja", onClick: func() { a.chooseLanguage("ja") }},
						})
					},
				}
				if a.addingLibrary {
					head.lead = func() { brandMark(18) }
					head.title = L.SetupAddLibraryTitle()
				} else {
					step := 0
					if isMore {
						step = 1
					}
					head.lead = func() { stepsDots(p, step, 2) }
				}
				a.paneHeader(head)

				a.scrollViewScoped("setup-scroll", strconv.Itoa(a.setupStep)).Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(28, 44, 24, 44), s.Align(s.Center),
					).Children(func() {
						if isMore {
							a.setupMoreBody()
							return
						}
						a.setupWelcomeBody()
					})
				})
			})
		})
	})
}

// setupWelcomeBody renders Step 1 of first-run setup (or Add Library when
// a.addingLibrary is true) matching design/SetupWelcome.html.
func (a *App) setupWelcomeBody() {
	p := a.pal()
	headTitle := L.SetupTitle()
	submitLabel := L.SetupContinue()
	if a.addingLibrary {
		headTitle = L.SetupAddLibraryTitle()
		submitLabel = L.ActionCreate()
	}

	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Gap(16)).Children(func() {
		brandMark(64)
		ui.Text(headTitle).Style(s.FontSize(26), s.FontWeight(700), s.TextColor(p.text))
		ui.Text(L.SetupSubtitle()).Style(s.FontSize(14.5), s.TextColor(p.muted))

		ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.PaddingTop(4)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(L.SetupLibNameLabel()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
				ui.TextInput(a.setupName).Key("setup-name").Label(L.SetupLibNameLabel()).Style(s.Width(s.Fill), s.Height(38))
			})

			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text(L.SetupRootLabel()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(a.setupRoot).Placeholder(L.SetupPathHint()).Key("setup-root").Label(L.SetupRootLabel()).Style(s.Grow(1), s.MinWidth(0), s.Height(38))
					btn(p, btnOpts{
						key:     "setup-browse",
						icon:    icFolderOpen,
						label:   L.SetupBrowse(),
						variant: btnDefault,
						onClick: func() { a.pickSetupFolder() },
					}).Style(s.Height(38))
				})
				ui.Text(L.SetupPathHint()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			})
		})

		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(L.SetupModeLabel()).Style(s.FontSize(12.5), s.FontWeight(600), s.TextColor(p.text))
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Stretch)).Children(func() {
				modeOptionCard(p, "mode-index", !a.setupOrganize, false, L.SetupModeIndex(), L.SetupModeIndexDesc(), a.act(func() {
					a.setupOrganize = false
				}))
				modeOptionCard(p, "mode-organize", a.setupOrganize, false, L.SetupModeOrganize(), L.SetupModeOrganizeDesc(), a.act(func() {
					a.setupOrganize = true
				}))
			})
		})

		a.region(func() any { return a.setupErr }, func() {
			if a.setupErr != "" {
				ui.Text(a.setupErr).Style(s.FontSize(13), s.TextColor(p.danger))
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.PaddingTop(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			btn(p, btnOpts{
				key:     "setup-skip",
				label:   L.ActionSkipSetup(),
				variant: btnGhost,
				onClick: a.act(func() {
					a.addingLibrary = false
					a.setupStep = 0
					pr := a.prefs
					pr.SkippedSetup = true
					a.savePrefs(pr)
				}),
			})
			ui.Box().Style(s.Grow(1))
			if !a.addingLibrary {
				btn(p, btnOpts{
					key:     "setup-next-more",
					label:   L.SetupOptional(),
					variant: btnDefault,
					onClick: a.act(func() { a.setupStep = 1 }),
				})
			}
			btn(p, btnOpts{
				key:       "setup-create",
				label:     submitLabel,
				trailIcon: icArrowRight,
				variant:   btnPrimary,
				onClick:   func() { a.submitSetup() },
			})
		})
	})
}

// setupMoreBody renders Step 2 of the first-run setup tour matching
// design/SetupMore.html: one inset list of optional shortcuts (Import from
// Peach or Jellyfin, Connect another device, Choose metadata sources) plus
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
	actionChip := func(label string) func() {
		return func() {
			ui.Box().Style(
				s.Height(28), s.Padding(0, 10), s.Radius(radiusCtl),
				s.Background(p.pane), s.BorderWidth(1), s.BorderColor(p.border),
				s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
			).Children(func() {
				ui.Text(label).Style(s.FontSize(12.5), s.FontWeight(500), s.TextColor(p.text), s.NoWrap(true))
			})
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(560), s.Gap(16), s.PaddingTop(24)).Children(func() {
		ui.Text(L.SetupMoreTitle()).Style(s.FontSize(26), s.FontWeight(700), s.TextColor(p.text))
		ui.Text(L.SetupMoreLead()).Style(s.FontSize(14.5), s.TextColor(p.muted))

		insetList(p, false,
			func() {
				insetRowBtn(
					p, "setup-more-import",
					func() { iconTile(p, icDownload, 34, "accent") },
					L.SetupMoreImport(), L.SetupMoreImportDesc(),
					actionChip(L.SetupMoreImportBtn()),
					enterPage(pageImport, false),
				)
			},
			func() {
				insetRowBtn(
					p, "setup-more-pair",
					func() { iconTile(p, icQrCode, 34, "ok") },
					L.SetupMorePair(), L.SetupMorePairDesc(),
					actionChip(L.SetupMorePairBtn()),
					enterPage(pageNodes, true),
				)
			},
			func() {
				insetRowBtn(
					p, "setup-more-fetch",
					func() { iconTile(p, icGlobe, 34, "") },
					L.SetupMoreFetch(), L.SetupMoreFetchDesc(),
					actionChip(L.SetupMoreFetchBtn()),
					enterPage(pageSources, false),
				)
			},
		)

		ui.Row().Style(
			s.Width(s.Fill), s.Padding(11, 14), s.Radius(radiusCard),
			s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
			s.Align(s.Center), s.Gap(10),
		).Children(func() {
			ui.Icon(icShieldCheck).Style(s.Width(16), s.Height(16), s.TextColor(p.success), s.NoShrink(true))
			ui.Text(L.SetupMoreAV1Note()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.Grow(1))
		})

		ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.PaddingTop(8), s.Align(s.Center)).Children(func() {
			btn(p, btnOpts{
				key:     "setup-more-back",
				icon:    icArrowLeft,
				label:   L.ActionBack(),
				variant: btnDefault,
				onClick: a.act(func() { a.setupStep = 0 }),
			})
			ui.Box().Style(s.Grow(1))
			btn(p, btnOpts{
				key:       "setup-more-open",
				label:     L.SetupOpenApp(),
				trailIcon: icArrowRight,
				variant:   btnPrimary,
				onClick:   enterPage(pageHome, false),
			})
		})
	})
}

// modeCard delegates to modeOptionCard to preserve compatibility with existing
// callers inside package gui.
func (a *App) modeCard(key string, selected bool, title, desc string, onClick func()) {
	modeOptionCard(a.pal(), key, selected, false, title, desc, onClick)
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
			a.setupStep = 0
			a.page = pageHome
			a.Refresh()
		})
		if err == nil {
			_, _ = a.node.ScanLibrary(a.ctx, lib.LibraryID)
			a.later(func() { a.Refresh() })
		}
	})
}
