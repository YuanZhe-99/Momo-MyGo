package gui

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"weak"

	"github.com/egoist/mygo"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/mediagui"
	"github.com/YuanZhe-99/MyGo-MediaCore/platform"
	"github.com/YuanZhe-99/MyGo-MediaCore/resolver"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
	"github.com/YuanZhe-99/MyGo-MediaCore/updater"
)

const (
	settingsTabGeneral       = 0
	settingsTabPrivacy       = 1
	settingsTabLibraries     = 2
	settingsTabPlayback      = 3
	settingsTabNotifications = 4
	settingsTabUpdates       = 5
	settingsTabDownloads     = 6
	settingsTabNetwork       = 7
	settingsTabOptimizer     = 8
	settingsTabDiagnostics   = 9
)

// settingsViewState stores transient per-App Settings sheet UI state (inline
// library rename/delete confirmation, collapsible Diagnostics disclosure, and
// inline CRUD feedback) without modifying App's struct layout.
type settingsViewState struct {
	stopCopyNotice               func()
	pairedName                   string
	focus                        *ui.Signal[settingFocus]
	managementPage, previousPage page
	returning                    bool
	diagOpen                     bool
	editingDeviceName            bool
	editDeviceName               *ui.Signal[string]
	deviceNameNotice             string
	deviceNameErr                string
	editLibID                    identity.LibraryID
	editLibName                  *ui.Signal[string]
	confirmDelID                 identity.LibraryID
	confirmPruneID               identity.LibraryID
	confirmDelSnap               string
	confirmPruneSnap             bool
	libNotice                    string
	libErr                       string
	editPeerAddrID               identity.NodeID
	editPeerAddrName             string
	editPeerAddrSig              *ui.Signal[string]
	editPeerAddrBusy             bool
	editPeerAddrErr              string
	pairAdvAddrsSig              *ui.Signal[string]
	pairAdvBusy                  bool
	pairAdvErr                   string
	target                       *pairTarget
	localAddrOpen                bool
	localAddrRefreshBusy         bool
	nodeIDCopied                 bool
	copiedPeerNodeID             string
	discRefreshBusy              bool
	assistantToggleBusy          bool
	etFormOpen                   bool
	etEditID                     string
	etNameSig                    *ui.Signal[string]
	etSecretSig                  *ui.Signal[string]
	etPeersSig                   *ui.Signal[string]
	etEditHasSecret              bool
	etKeepSecret                 bool
	etJoinEnabled                bool
	etFormBusy                   bool
	etFormErr                    string
	etToggleBusy                 map[string]bool
	etDeleteBusy                 map[string]bool
	deviceNameBusy               bool
	nodesSyncBusy                bool
	remoteToggleBusy             bool
	pairSubmitting               bool
	pairCodeBusy                 bool
	probeBusy                    map[identity.NodeID]bool
	removePeerID                 identity.NodeID
	removePeerConfirmed          bool
	removePeerBusy               bool
	removePeerDowngradeBusy      bool
	downgradeLibID               identity.LibraryID
	downgradePeerID              identity.NodeID
	downgradeBusy                bool
	tasksNotice                  string
	tasksNoticeTone              string
	tasksBusy                    bool
	taskDismissBusy              map[string]bool
}

var (
	settingsStatesMu sync.Mutex
	settingsStates   = map[weak.Pointer[App]]*settingsViewState{}
)

// getSettingsState returns the lazily created settingsViewState for a and
// registers a cleanup callback to reclaim it when a is garbage-collected.
func (a *App) getSettingsState() *settingsViewState {
	wp := weak.Make(a)
	settingsStatesMu.Lock()
	defer settingsStatesMu.Unlock()
	if st, ok := settingsStates[wp]; ok {
		return st
	}
	st := &settingsViewState{focus: ui.NewSignal(settingFocus{}),
		editDeviceName:  ui.NewSignal(""),
		editLibName:     ui.NewSignal(""),
		editPeerAddrSig: ui.NewSignal(""),
		pairAdvAddrsSig: ui.NewSignal(""),
		etNameSig:       ui.NewSignal(""),
		etSecretSig:     ui.NewSignal(""),
		etPeersSig:      ui.NewSignal(""),
		etJoinEnabled:   true,
		etToggleBusy:    map[string]bool{},
		etDeleteBusy:    map[string]bool{},
		probeBusy:       map[identity.NodeID]bool{},
		taskDismissBusy: map[string]bool{},
	}
	settingsStates[wp] = st
	runtime.AddCleanup(a, func(k weak.Pointer[App]) {
		settingsStatesMu.Lock()
		delete(settingsStates, k)
		settingsStatesMu.Unlock()
	}, wp)
	return st
}

// settingsNetworkBody keeps device identity and network preferences in the sheet.
func (a *App) settingsNetworkBody() {
	p := a.pal()

	st := a.getSettingsState()
	localIcon := icMonitor
	if runtime.GOOS == "darwin" {
		localIcon = icLaptop
	}
	a.settingsGroup(L.ScopeThisDevice(), func() {
		a.settingsRow(localIcon, "accent", L.SettingsDeviceName(), L.SettingsDeviceNameDesc(), func() {
			if st.editingDeviceName && a.node != nil {
				ui.TextInput(st.editDeviceName).Placeholder(L.SettingsDeviceNameHint()).Key("st-dev-name-in").Style(s.Width(200), s.MaxWidth(s.Fill))
				btn(p, btnOpts{
					key: "st-dev-name-save", busy: st.deviceNameBusy,
					label:   L.ActionSave(),
					variant: btnPrimary,
					small:   true,
					onClick: func() { a.saveDeviceName(st.editDeviceName.Peek()) },
				})
				btn(p, btnOpts{
					key: "st-dev-name-cancel", disabled: st.deviceNameBusy,
					label:   L.ActionCancel(),
					variant: btnDefault,
					small:   true,
					onClick: a.act(func() {
						st.editingDeviceName = false
						st.deviceNameErr = ""
					}),
				})
			} else {
				ui.Text(a.machineName()).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
				if a.node != nil {
					btn(p, btnOpts{
						key:     "st-dev-name-edit",
						icon:    icPencil,
						label:   L.ActionEdit(),
						variant: btnDefault,
						small:   true,
						onClick: a.act(func() {
							st.editingDeviceName = true
							st.deviceNameErr = ""
							st.deviceNameNotice = ""
							st.editDeviceName.Set(a.machineName())
						}),
					})
				}
			}
		})
		if st.deviceNameErr != "" {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 58)).Children(func() {
				ui.Text(st.deviceNameErr).Style(s.FontSize(fontSmall), s.TextColor(p.warn))
			})
		} else if st.deviceNameNotice != "" {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 58)).Children(func() {
				ui.Text(st.deviceNameNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			})
		}
	})

	as := a.networkStatus.Assistant
	a.settingsGroup(L.SettingsNavNodeNetwork(), func() {
		_, status := assistantStatusBadge(as)
		a.settingsRow(icGlobe, "", L.NetAssistantTitle(), status+" · "+L.NetAssistantDesc(), func() {
			toggleSwitch("st-assistant", as.Enabled, st.assistantToggleBusy || a.node == nil, a.toggleAppAssistant).Label(L.NetAssistantTitle())
		})
		a.settingsDivider()
		a.settingsRow(icServer, "", L.DevicesAllowConn(), L.NetEasyTierTitle(), func() { a.settingsManagementLink(pageNodes, L.OpenDeviceManager()) })
	})
}

// settingsGeneralBody keeps startup and closing beside appearance preferences.
func (a *App) settingsGeneralBody() {
	a.settingsGroup(L.SettingsSecAppearance(), func() {
		a.settingsField(prefLanguage, L.SettingsLanguage(), L.SettingsLangDesc(), func() { a.languagePicker("st-lang-select") })
		a.settingsDivider()
		a.settingsField(prefSystem, L.SettingsTheme(), "", func() {
			preferenceChoices("st-theme-seg", L.SettingsTheme(), []segOpt{
				{label: L.SettingsThemeSystem(), active: a.prefs.Theme == "system", onClick: func() { a.setTheme("system") }},
				{label: L.SettingsThemeLight(), active: a.prefs.Theme == "light", onClick: func() { a.setTheme("light") }},
				{label: L.SettingsThemeDark(), active: a.prefs.Theme == "dark", onClick: func() { a.setTheme("dark") }},
			})
		})
		a.settingsDivider()
		a.settingsField(prefLayout, L.SettingsNavLayout(), "", func() {
			preferenceChoices("st-nav-seg", L.SettingsNavLayout(), []segOpt{
				{label: L.SettingsNavSidebar(), active: a.prefs.NavLayout != navTabs, onClick: func() { a.setNav(navSidebar, a.prefs.SidebarRail) }},
				{label: L.SettingsNavTabs(), active: a.prefs.NavLayout == navTabs, onClick: func() { a.setNav(navTabs, a.prefs.SidebarRail) }},
			})
		})
		a.settingsDivider()
		a.settingsField(icSparkles, L.SettingsAccent(), L.SettingsAccentDesc(), func() {
			preferenceChoices("st-accent-seg", L.SettingsAccent(), []segOpt{
				{key: "ac-sys", label: L.SettingsAccentSystem(), active: a.prefs.Accent == accentSystem, onClick: func() { a.setAccent(accentSystem) }},
				{key: "ac-peach", label: L.SettingsAccentPeach(), active: a.prefs.Accent == accentPeach, onClick: func() { a.setAccent(accentPeach) }},
			})
		})
	})

	a.settingsGroup(L.WebLanguage(), func() {
		a.websiteLanguageSettings(false)
	})

	a.settingsGroup(L.SettingsSecBackground(), func() {
		autoDesc := L.SettingsAutostartDescPC()
		startTrayTitle := L.SettingsStartTrayPC()
		keepLabel := L.SettingsKeepTray()
		if runtime.GOOS == "darwin" {
			autoDesc = L.SettingsAutostartDescMac()
			startTrayTitle = L.SettingsStartTrayMac()
			keepLabel = L.SettingsKeepMenuBar()
		}
		a.settingsRow(icPower, "", L.SettingsAutostart(), autoDesc, func() {
			toggleSwitch("st-autostart", a.prefs.Autostart, false, func(bool) { a.toggleAutostart() }).Label(L.SettingsAutostart())
		})
		a.settingsDivider()
		a.settingsRow(icWindow, "", startTrayTitle, L.SettingsStartTrayDesc(), func() {
			toggleSwitch("st-start-min", a.prefs.StartMinimized, false, func(next bool) {
				pr := a.prefs
				pr.StartMinimized = next
				a.savePrefs(pr)
			}).Label(startTrayTitle)
		})
		a.settingsDivider()
		a.settingsField(prefClose, L.SettingsCloseWindow(), L.SettingsCloseWindowDesc(), func() {
			preferenceChoices("st-close-seg", L.SettingsCloseWindow(), []segOpt{
				{key: "st-close-tray", label: keepLabel, active: !a.prefs.CloseQuits, onClick: func() {
					pr := a.prefs
					pr.CloseQuits = false
					a.savePrefs(pr)
				}},
				{key: "st-close-quit", label: L.SettingsQuitNode(), active: a.prefs.CloseQuits, onClick: func() {
					pr := a.prefs
					pr.CloseQuits = true
					a.savePrefs(pr)
				}},
			})
		})
		if runtime.GOOS == "darwin" {
			a.settingsDivider()
			a.settingsRow(icDock, "", L.SettingsHideDock(), L.SettingsHideDockDesc(), func() {
				toggleSwitch("st-hide-dock", a.prefs.HideDockWhenClosed, false, func(next bool) {
					pr := a.prefs
					pr.HideDockWhenClosed = next
					a.savePrefs(pr)
				}).Label(L.SettingsHideDock())
			})
		}
	})

	a.settingsLink(settingsTabPlayback, L.SettingsDefaultPlayer())
}

func (a *App) settingsPlaybackGroup() {

	a.settingsGroup(L.SettingsSecPlayback(), func() {
		a.settingsField(icPlay, L.SettingsDefaultPlayer(), L.SettingsDefaultPlayerDesc(), func() {
			preferenceChoices("pl-def-seg", L.SettingsDefaultPlayer(), []segOpt{
				{key: "pl-def-builtin", label: L.SettingsPlayerBuiltin(), active: !a.prefs.ExternalPlayerDefault, onClick: func() {
					pr := a.prefs
					pr.ExternalPlayerDefault = false
					a.savePrefs(pr)
				}},
				{key: "pl-def-ext", label: L.SettingsPlayerExternal(), active: a.prefs.ExternalPlayerDefault, onClick: func() {
					pr := a.prefs
					pr.ExternalPlayerDefault = true
					a.savePrefs(pr)
				}},
			})
		})
		a.settingsDivider()
		a.settingsField(icWindow, L.SettingsPlayerMode(), L.SettingsPlayerWindowDesc(), func() {
			preferenceChoices("pl-mode-seg", L.SettingsPlayerMode(), []segOpt{
				{key: "pl-pane", label: L.SettingsPlayerPane(), active: !a.prefs.PlayerDetached, onClick: func() {
					pr := a.prefs
					pr.PlayerDetached = false
					a.savePrefs(pr)
				}},
				{key: "pl-win", label: L.SettingsPlayerWindow(), active: a.prefs.PlayerDetached, onClick: func() {
					pr := a.prefs
					pr.PlayerDetached = true
					a.savePrefs(pr)
				}},
			})
		})
		a.settingsDivider()
		pol := a.prefs.effectiveSourcePolicy()
		a.settingsField(icSwitch, L.SettingsSourcePolicy(), L.SettingsSourcePolicyDesc(), func() {
			preferenceChoices("pl-pol-seg", L.SettingsSourcePolicy(), []segOpt{
				{key: "pl-pol-auto", label: L.SettingsSourceAuto(), active: pol == resolver.PolicyBestOverall, onClick: func() {
					pr := a.prefs
					pr.SourcePolicy = resolver.PolicyBestOverall
					a.savePrefs(pr)
				}},
				{key: "pl-pol-qual", label: L.SettingsSourceQuality(), active: pol == resolver.PolicyHighestQuality, onClick: func() {
					pr := a.prefs
					pr.SourcePolicy = resolver.PolicyHighestQuality
					a.savePrefs(pr)
				}},
				{key: "pl-pol-fast", label: L.SettingsSourceFastest(), active: pol == resolver.PolicyFastestStart, onClick: func() {
					pr := a.prefs
					pr.SourcePolicy = resolver.PolicyFastestStart
					a.savePrefs(pr)
				}},
			})
		})
	})
}

func (a *App) settingsLibrariesBody() {
	p := a.pal()
	st := a.getSettingsState()
	ui.Text(L.SettingsLibsLead()).Style(s.FontSize(13), s.TextColor(p.muted))

	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
		btn(p, btnOpts{
			key:     "st-lib-add",
			icon:    icPlus,
			label:   L.NavAddLibrary(),
			variant: btnPrimary,
			small:   true,
			onClick: a.act(func() {
				a.settingsOpen = false
				a.addingLibrary = true
				a.setupErr = ""
			}),
		})
		scanLbl := L.ActionScanNow()
		if a.scanning {
			scanLbl = L.ActionScanning()
		}
		btn(p, btnOpts{
			key:      "st-lib-scan-all",
			icon:     icRefresh,
			label:    scanLbl,
			variant:  btnDefault,
			small:    true,
			disabled: len(a.libraries) == 0 || a.scanning,
			onClick:  func() { a.triggerScanAll() },
		})
	})

	if st.libErr != "" {
		ui.Text(st.libErr).Style(s.FontSize(fontSmall), s.TextColor(p.danger))
	} else if st.libNotice != "" {
		ui.Text(st.libNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
	}

	a.settingsGroup(L.StatLibraries(), func() {
		if len(a.libraries) == 0 {
			a.settingsRow(icFolder, "", L.HomeEmptyTitle(), L.HomeEmptyBody(), nil)
			return
		}
		for i, lib := range a.libraries {
			if i > 0 {
				a.settingsDivider()
			}
			l := lib
			lid := string(l.LibraryID)
			isEditing := st.editLibID == l.LibraryID
			isConfirmDel := st.confirmDelID == l.LibraryID
			isConfirmPrune := st.confirmPruneID == l.LibraryID
			missCount := a.offlineSummary.MissingByLibrary[l.LibraryID]
			offRootCount := a.offlineSummary.OfflineRootByLibrary[l.LibraryID]
			rootsSummary := strings.Join(l.Roots, " · ")

			ui.Column().Key("st-lib-item-" + lid).Style(s.Width(s.Fill)).Children(func() {
				a.settingsRow(icFolder, "accent", l.Name, rootsSummary, func() {
					if offRootCount > 0 {
						statusPill(p, "warn", L.BadgeLibraryOffline())
					}
					if missCount > 0 {
						statusPill(p, "danger", L.LibFilterMissing(missCount))
						btn(p, btnOpts{
							key:      "st-lib-prune-" + lid,
							icon:     icTrash,
							label:    L.LibPruneMissingBtn(),
							variant:  btnDefault,
							small:    true,
							disabled: a.scanning || a.libraryPruneBusy,
							onClick: a.act(func() {
								if st.confirmPruneID == l.LibraryID {
									st.confirmPruneID = ""
								} else {
									st.confirmPruneID = l.LibraryID
									st.confirmDelID = ""
									st.editLibID = ""
								}
							}),
						})
					}
					isOrg := l.Mode == storage.ModeOrganize
					segControl(p, "st-lib-mode-"+lid, []segOpt{
						{key: "st-lib-idx-" + lid, label: L.SetupModeIndex(), active: !isOrg, onClick: func() {
							a.updateLibrarySettings(l.LibraryID, storage.ModeIndexOnly, l.PathTemplate, l.AutoFetch)
						}},
						{key: "st-lib-org-" + lid, label: L.NavOrganize(), active: isOrg, onClick: func() {
							a.updateLibrarySettings(l.LibraryID, storage.ModeOrganize, l.PathTemplate, l.AutoFetch)
						}},
					})
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(L.SettingsLibsAutoFetch()).Style(s.FontSize(fontSmall), s.TextColor(p.muted), s.NoWrap(true))
						toggleSwitch("st-lib-af-"+lid, l.AutoFetch, false, func(next bool) {
							a.updateLibrarySettings(l.LibraryID, l.Mode, l.PathTemplate, next)
						}).Label(L.SettingsLibsAutoFetch())
					})
					btn(p, btnOpts{
						key:     "st-lib-edit-" + lid,
						icon:    icPencil,
						label:   L.ActionEdit(),
						variant: btnDefault,
						small:   true,
						onClick: a.act(func() {
							if st.editLibID == l.LibraryID {
								st.editLibID = ""
							} else {
								st.editLibID = l.LibraryID
								st.confirmDelID = ""
								st.confirmPruneID = ""
								st.editLibName.Set(l.Name)
							}
						}),
					})
					btn(p, btnOpts{
						key:     "st-lib-del-" + lid,
						icon:    icTrash,
						label:   L.BackupDeleteRule(),
						variant: btnDanger,
						small:   true,
						onClick: a.act(func() {
							if st.confirmDelID == l.LibraryID {
								st.confirmDelID = ""
							} else {
								st.confirmDelID = l.LibraryID
								st.confirmPruneID = ""
								st.editLibID = ""
							}
						}),
					})
				})

				// Inline rename and folder-root editor (#21).
				if isEditing {
					ui.Column().Key("st-lib-editor-"+lid).Style(
						s.Width(s.Fill), s.Padding(10, 14, 14, 58), s.Gap(10),
					).Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
							ui.TextInput(st.editLibName).Placeholder(L.SetupLibNameLabel()).Key("st-lib-rename-in-"+lid).Style(s.Grow(1), s.MinWidth(180))
							btn(p, btnOpts{
								key:     "st-lib-rename-save-" + lid,
								label:   L.ActionSave(),
								variant: btnPrimary,
								small:   true,
								onClick: func() { a.renameLibrary(l.LibraryID, st.editLibName.Peek()) },
							})
							btn(p, btnOpts{
								key:     "st-lib-rename-cancel-" + lid,
								label:   L.ActionCancel(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { st.editLibID = "" }),
							})
						})
						if len(l.Roots) > 0 {
							ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
								for ri, root := range l.Roots {
									rp := root
									ui.Row().Key("st-lib-root-"+lid+"-"+strconv.Itoa(ri)).Style(
										s.Width(s.Fill), s.Padding(6, 10), s.Radius(radiusCtl),
										s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
										s.Align(s.Center), s.Gap(8),
									).Children(func() {
										ui.Icon(icFolderOpen).Style(s.Width(14), s.Height(14), s.TextColor(p.muted), s.NoShrink(true))
										ui.Text(rp).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1), s.SingleLine(true), s.Ellipsis("…"))
										btn(p, btnOpts{
											key:      "st-lib-rm-root-" + lid + "-" + strconv.Itoa(ri),
											icon:     icTrash,
											label:    L.ActionRemove(),
											variant:  btnGhost,
											small:    true,
											disabled: len(l.Roots) <= 1,
											onClick:  func() { a.removeLibraryRoot(l.LibraryID, rp) },
										})
									})
								}
							})
						}
						ui.Row().Style(s.Gap(8)).Children(func() {
							btn(p, btnOpts{
								key:     "st-lib-add-root-" + lid,
								icon:    icPlus,
								label:   L.ActionChooseFolder(),
								variant: btnDefault,
								small:   true,
								onClick: func() { a.pickAndAddLibraryRoot(l.LibraryID) },
							})
						})
					})
				}

				// Inline missing-file cleanup confirmation.
				if isConfirmPrune && missCount > 0 {
					ui.Row().Key("st-lib-prune-box-"+lid).Style(
						s.Width(s.Fill), s.Padding(10, 14, 14, 58), s.Gap(10), s.Align(s.Center), s.Wrap(true),
					).Children(func() {
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
							s.Background(p.dangerBg), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
							s.Align(s.Center), s.Gap(10), s.Wrap(true),
						).Children(func() {
							ui.Icon(icAlertTriangle).Style(s.Width(16), s.Height(16), s.TextColor(p.danger), s.NoShrink(true))
							ui.Text(L.LibPruneMissingConfirmDesc()).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1), s.MinWidth(200))
							btn(p, btnOpts{
								key:     "st-lib-prune-cancel-" + lid,
								label:   L.ActionCancel(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { st.confirmPruneID = "" }),
							})
							btn(p, btnOpts{
								key:      "st-lib-prune-confirm-" + lid,
								icon:     icTrash,
								label:    L.LibPruneMissingConfirmBtn(missCount),
								variant:  btnDanger,
								small:    true,
								disabled: a.libraryPruneBusy,
								onClick:  func() { a.runPruneMissingFiles(l.LibraryID, nil, true) },
							})
						})
					})
				}

				// Inline delete confirmation warning (#21).
				if isConfirmDel {
					ui.Row().Key("st-lib-del-box-"+lid).Style(
						s.Width(s.Fill), s.Padding(10, 14, 14, 58), s.Gap(10), s.Align(s.Center), s.Wrap(true),
					).Children(func() {
						ui.Row().Style(
							s.Width(s.Fill), s.Padding(10, 12), s.Radius(radiusCtl),
							s.Background(p.dangerBg), s.BorderWidth(1), s.BorderColor(p.dangerBorder),
							s.Align(s.Center), s.Gap(10), s.Wrap(true),
						).Children(func() {
							ui.Icon(icAlertTriangle).Style(s.Width(16), s.Height(16), s.TextColor(p.danger), s.NoShrink(true))
							ui.Text(L.SyncReasonLibraryRemoved()+" "+L.SyncPauseWarnBody()).Style(s.FontSize(fontSmall), s.TextColor(p.text), s.Grow(1), s.MinWidth(200))
							btn(p, btnOpts{
								key:     "st-lib-del-cancel-" + lid,
								label:   L.ActionCancel(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { st.confirmDelID = "" }),
							})
							btn(p, btnOpts{
								key:     "st-lib-del-confirm-" + lid,
								icon:    icTrash,
								label:   L.BackupDeleteRule(),
								variant: btnDanger,
								small:   true,
								onClick: func() { a.deleteLibrary(l.LibraryID) },
							})
						})
					})
				}
			})
		}
	})
}

func (a *App) settingsPlaybackBody() {
	p := a.pal()
	ui.Text(L.PlayerSubtitle()).Style(s.FontSize(13), s.TextColor(p.muted))
	a.settingsPlaybackGroup()
}

func (a *App) settingsNotificationsBody() {
	p := a.pal()
	ui.Text(L.SettingsNotifLead()).Style(s.FontSize(13), s.TextColor(p.muted))
	a.settingsGroup(L.SettingsNavNotifications(), func() {
		a.settingsRow(icBell, "", L.SettingsNotifDesktop(), L.SettingsNotifDesktopDesc(), func() {
			toggleSwitch("st-notif-on", !a.prefs.NotificationsDisabled, false, func(next bool) {
				pr := a.prefs
				pr.NotificationsDisabled = !next
				a.savePrefs(pr)
			}).Label(L.SettingsNotifDesktop())
		})
		a.settingsDivider()
		a.settingsRow(icShieldCheck, "ok", L.SettingsNotifRedacted(), L.SettingsNotifRedactedDesc(), func() {
			toggleSwitch("st-notif-redact", a.prefs.notificationsRedacted(), false, func(next bool) {
				pr := a.prefs
				val := next
				pr.RedactedNotifications = &val
				a.savePrefs(pr)
			}).Label(L.SettingsNotifRedacted())
		})
	})
}

// settingsPrivacyBody links to the sole notification and diagnostics controls.
func (a *App) settingsPrivacyBody() {
	a.settingsPrivacyCoreGroups()
	a.settingsLink(settingsTabNotifications, L.SettingsNotifRedacted())
	a.settingsLink(settingsTabDiagnostics, L.SettingsDiagnostics())
}

// settingsPrivacyCoreGroups renders lock, blur and credential status.

func (a *App) settingsPrivacyCoreGroups() {
	p := a.pal()

	a.settingsGroup(L.SettingsSecScreenLock(), func() {
		a.settingsRow(icLock, "accent", L.SettingsAppLock(), L.SettingsAppLockDesc(), func() {
			if a.prefs.Lock.Enabled {
				btn(p, btnOpts{
					key:     "st-lock-now",
					icon:    icLock,
					label:   L.SettingsLockNow(),
					variant: btnPrimary,
					small:   true,
					onClick: a.act(func() {
						a.settingsOpen = false
						a.enterLock()
					}),
				})
			} else {
				btn(p, btnOpts{
					key:     "st-set-pin",
					label:   L.SettingsSetPIN(),
					variant: btnDefault,
					small:   true,
					onClick: a.act(func() {
						a.lockSetupFirst.Set("")
						a.lockSetupConfirm.Set("")
						a.lockSetupErr = ""
						a.lockSetupMode = "enable"
					}),
				})
			}
			toggleSwitch("st-lock-toggle", a.prefs.Lock.Enabled, false, func(bool) {
				a.lockSetupFirst.Set("")
				a.lockSetupConfirm.Set("")
				a.lockSetupErr = ""
				if a.prefs.Lock.Enabled {
					a.lockSetupMode = "disable"
				} else {
					a.lockSetupMode = "enable"
				}
				a.changed()
			}).Label(L.SettingsAppLock())
		})
		if a.lockSetupMode != "" {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 14)).Children(func() {
				a.lockSetupForm("st")
			})
		}
		a.settingsDivider()
		a.settingsField(icClock, L.LockIdleMinutes(), "", func() {
			idleOpts := []struct {
				mins  int
				label string
			}{
				{1, L.IdleLock1Min()},
				{5, L.IdleLock5Min()},
				{15, L.IdleLock15Min()},
				{0, L.IdleLockNever()},
			}
			opts := make([]segOpt, 0, len(idleOpts))
			for _, io := range idleOpts {
				m := io.mins
				active := a.prefs.Lock.IdleMinutes == m
				if m == 0 {
					active = a.prefs.Lock.IdleMinutes <= 0
				}
				opts = append(opts, segOpt{
					key:    "idle-" + strconv.Itoa(m),
					label:  io.label,
					active: active,
					onClick: func() {
						pr := a.prefs
						pr.Lock.IdleMinutes = m
						a.savePrefs(pr)
					},
				})
			}
			preferenceChoices("st-idle-seg", L.LockIdleMinutes(), opts)
		})
		a.settingsDivider()
		blurHint := L.SettingsBlurShortcutPC()
		if runtime.GOOS == "darwin" {
			blurHint = L.SettingsBlurShortcutMac()
		}
		a.settingsRow(icEyeOff, "", L.SettingsPrivacyBlur(), blurHint, func() {
			toggleSwitch("st-blur-btn", a.prefs.PrivacyBlur, false, func(bool) { a.togglePrivacy() }).Label(L.SettingsPrivacyBlur())
		})
		a.settingsDivider()
		a.settingsRow(icEyeOff, "", L.LockBlurOnStart(), "", func() {
			toggleSwitch("st-blur-start", a.prefs.Lock.BlurOnStart, false, func(next bool) {
				pr := a.prefs
				pr.Lock.BlurOnStart = next
				a.savePrefs(pr)
			}).Label(L.LockBlurOnStart())
		})
		a.settingsDivider()
		a.settingsRow(icHistory, "", L.SettingsHideHistory(), L.SettingsHideHistDesc(), func() {
			toggleSwitch("st-hide-hist", a.prefs.Lock.HideHistoryHome, false, func(next bool) {
				pr := a.prefs
				pr.Lock.HideHistoryHome = next
				a.savePrefs(pr)
			}).Label(L.SettingsHideHistory())
		})
	})

	a.settingsGroup(L.SettingsSecDataProtect(), func() {
		a.settingsRow(icShieldCheck, "ok", L.SettingsTelemetryTitle(), L.SettingsZeroTelemetry(), func() {
			statusPill(p, "ok", L.SettingsTelemetryOff())
		})
		a.settingsDivider()
		credDesc := L.SettingsCredDescLinux()
		if runtime.GOOS == "darwin" {
			credDesc = L.SettingsCredDescMac()
		} else if runtime.GOOS == "windows" {
			credDesc = L.SettingsCredDescWin()
		}
		a.settingsRow(icKey, "", L.SettingsCredTitle(), credDesc, func() {
			if a.node != nil && a.node.SecretsBackedByOS() {
				statusPill(p, "ok", L.SettingsCredEncrypted())
			} else {
				statusPill(p, "warn", L.SettingsCredMemoryOnly())
			}
		})
	})
}

// settingsUpdatesBody keeps update progress with the installed version.
func (a *App) settingsUpdatesBody() {
	p := a.pal()
	a.settingsGroup(L.SettingsNavUpdatesDiag(), func() {
		a.settingsRow(icDownload, "", L.AppTitle()+" v"+version.Version, L.SettingsUpdateDesc(), func() {
			if a.appUpdate != nil && !a.updateInstalling {
				btn(p, btnOpts{
					key:     "st-install-upd",
					label:   L.SettingsUpdateInstall(),
					variant: btnPrimary,
					small:   true,
					onClick: func() { a.installAppUpdate() },
				})
			}
			btn(p, btnOpts{
				key:      "st-check-upd",
				icon:     icRefresh,
				label:    L.SettingsCheckUpdates(),
				variant:  btnDefault,
				small:    true,
				disabled: a.updateBusy || a.updateInstalling,
				onClick:  func() { a.checkForUpdates(true) },
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(0, 14, 10, 58), s.Gap(8), s.Align(s.Center), s.Wrap(true)).Children(func() {
			statusPill(p, "ok", L.SettingsSafeUpgrade())
			if a.updateNotice != "" {
				ui.Text(a.updateNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			}
		})
	})
}

// settingsDiagnosticsBody separates local data recovery from software updates.
func (a *App) settingsDiagnosticsBody() {
	p := a.pal()
	st := a.getSettingsState()
	a.settingsGroup(L.ScopeThisDevice(), func() {
		a.settingsRow(icHardDrive, "", L.SettingsSnapListTitle(), "", func() {
			btn(p, btnOpts{
				key:     "st-snap-db",
				label:   L.SettingsCreateSnapshot(),
				variant: btnDefault,
				small:   true,
				onClick: func() { a.createPreUpgradeSnapshot() },
			})

			btn(p, btnOpts{
				key:     "st-snap-export",
				label:   L.SettingsSnapExport(),
				variant: btnDefault,
				small:   true,
				onClick: func() { a.exportLocalDBSnapshot() },
			})
			btn(p, btnOpts{
				key:     "st-snap-import",
				label:   L.SettingsSnapImport(),
				variant: btnDefault,
				small:   true,
				onClick: func() { a.importLocalDBSnapshot() },
			})
			if len(a.localSnapshots) > 1 {
				if st.confirmPruneSnap {
					btn(p, btnOpts{
						key:     "st-snap-prune-confirm",
						icon:    icTrash,
						label:   L.SettingsSnapPruneConfirm(),
						variant: btnDanger,
						small:   true,
						onClick: func() { a.pruneLocalDBSnapshots(1) },
					})
					btn(p, btnOpts{
						key:     "st-snap-prune-cancel",
						label:   L.ActionCancel(),
						variant: btnDefault,
						small:   true,
						onClick: a.act(func() { st.confirmPruneSnap = false }),
					})
				} else {
					btn(p, btnOpts{
						key:     "st-snap-prune",
						icon:    icTrash,
						label:   L.SettingsSnapPrune(),
						variant: btnGhost,
						small:   true,
						onClick: a.act(func() {
							st.confirmPruneSnap = true
							st.confirmDelSnap = ""
						}),
					})
				}
			}
		})
		ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(8)).Children(func() {
			if a.updateNotice != "" {
				ui.Text(a.updateNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			}
			ui.Text(L.SettingsSnapAutoKeepHint(updater.DefaultMaxBackups)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			if len(a.localSnapshots) == 0 {
				ui.Text(L.SettingsSnapEmpty()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
			} else {
				for i, sn := range a.localSnapshots {
					snap := sn
					ui.Row().Key("st-snap-row-"+snap.Name+"-"+strconv.Itoa(i)).Style(
						s.Width(s.Fill), s.Padding(8, 10), s.Radius(radiusCtl),
						s.Background(p.surface), s.BorderWidth(1), s.BorderColor(p.border),
						s.Align(s.Center), s.Gap(10),
					).Children(func() {
						ui.Text(snap.Name).Style(s.FontSize(12), s.FontWeight(600), s.TextColor(p.text), s.Grow(1))
						ui.Text(fmtBytes(snap.TotalBytes)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						if !snap.CreatedAt.IsZero() {
							ui.Text(snap.CreatedAt.Format("2006-01-02 15:04")).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
						}
						btn(p, btnOpts{
							key:     "st-snap-rst-" + snap.Name + "-" + strconv.Itoa(i),
							label:   L.SettingsSnapRestore(),
							variant: btnDefault,
							small:   true,
							onClick: func() { a.restoreLocalDBSnapshotDir(snap.Dir) },
						})
						if st.confirmDelSnap == snap.Name {
							btn(p, btnOpts{
								key:     "st-snap-del-confirm-" + snap.Name + "-" + strconv.Itoa(i),
								icon:    icTrash,
								label:   L.SettingsSnapDeleteConfirm(),
								variant: btnDanger,
								small:   true,
								onClick: func() { a.deleteLocalDBSnapshot(snap.Name) },
							})
							btn(p, btnOpts{
								key:     "st-snap-del-cancel-" + snap.Name + "-" + strconv.Itoa(i),
								label:   L.ActionCancel(),
								variant: btnDefault,
								small:   true,
								onClick: a.act(func() { st.confirmDelSnap = "" }),
							})
						} else {
							btn(p, btnOpts{
								key:     "st-snap-del-" + snap.Name + "-" + strconv.Itoa(i),
								icon:    icTrash,
								label:   L.SettingsSnapDelete(),
								variant: btnGhost,
								small:   true,
								onClick: a.act(func() {
									st.confirmDelSnap = snap.Name
									st.confirmPruneSnap = false
								}),
							})
						}
					})
				}
			}
		})
		a.settingsDivider()

		// Collapsible technical Diagnostics disclosure (only place internal DB
		// filenames, protocol versions, and database paths are shown).
		toggleLbl := L.ActionShowDetails()
		if st.diagOpen {
			toggleLbl = L.ActionHideDetails()
		}
		a.settingsRow(icLog, "", L.SettingsDiagnostics(), L.SettingsDiagDesc(), func() {
			btn(p, btnOpts{
				key:     "st-diag-toggle",
				label:   toggleLbl,
				variant: btnDefault,
				small:   true,
				onClick: func() {
					st.diagOpen = !st.diagOpen
					if st.diagOpen && a.diagBundle == nil && a.node != nil {
						a.loadDiagnostics()
					}
					a.changed()
				},
			})
			btn(p, btnOpts{
				key:     "st-export-diag",
				label:   L.SettingsExportDiag(),
				variant: btnDefault,
				small:   true,
				onClick: func() { a.exportDiagnostics() },
			})
		})
		if st.diagOpen {
			ui.Column().Key("st-diag-details").Style(
				s.Width(s.Fill), s.Padding(0, 14, 14, 58), s.Gap(4),
			).Children(func() {
				ui.Text(L.SettingsDiagVersion(version.Version, core.ProtocolVersion)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				addr := a.apiAddr
				if addr == "" {
					addr = "127.0.0.1"
				}
				ui.Text(L.SettingsDiagAPI(addr)).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				ui.Text(a.dbSizesLine()).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				if ffLine := a.diagFFmpegLine(); ffLine != "" {
					ui.Text(ffLine).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				}
				if a.dir != "" {
					ui.Text(L.SettingsDBPath(filepath.Join(a.dir, "db"))).Style(s.FontSize(fontSmall), s.TextColor(p.muted))
				}
			})
		}
		if a.diagNotice != "" {
			ui.Row().Style(s.Width(s.Fill), s.Padding(0, 14, 12, 58)).Children(func() {
				ui.Text(a.diagNotice).Style(s.FontSize(fontSmall), s.TextColor(p.accentText))
			})
		}
	})
}

func (a *App) saveDeviceName(name string) {
	if a.node == nil {
		return
	}
	st := a.getSettingsState()
	if st.deviceNameBusy {
		return
	}
	st.deviceNameBusy = true
	st.deviceNameErr = ""
	a.changed()
	a.async(func() {
		err := a.node.SetDisplayName(a.ctx, name)
		a.later(func() {
			st.deviceNameBusy = false
			if err != nil {
				if errors.Is(err, core.ErrInvalidDisplayName) {
					st.deviceNameErr = L.SettingsDeviceNameInvalid()
				} else {
					st.deviceNameErr = uiErr(err)
				}
				return
			}
			st.editingDeviceName = false
			st.deviceNameErr = ""
			st.deviceNameNotice = L.SettingsDeviceNameSaved()
			if a.page == pageNodes {
				a.setSyncNotice("ok", L.SettingsDeviceNameSaved())
			}
			a.Refresh()
		})
	})
}

func (a *App) deleteLocalDBSnapshot(name string) {
	if a.node == nil || strings.TrimSpace(name) == "" {
		return
	}
	st := a.getSettingsState()
	a.async(func() {
		err := a.node.DeleteLocalDBSnapshot(name)
		a.later(func() {
			st.confirmDelSnap = ""
			if err != nil {
				a.updateNotice = uiErr(err)
				return
			}
			a.updateNotice = L.SettingsSnapDeleted()
			a.Refresh()
		})
	})
}

func (a *App) pruneLocalDBSnapshots(keep int) {
	if a.node == nil {
		return
	}
	st := a.getSettingsState()
	a.async(func() {
		deleted, freed, err := a.node.PruneLocalDBSnapshots(keep)
		a.later(func() {
			st.confirmPruneSnap = false
			if err != nil {
				a.updateNotice = uiErr(err)
				return
			}
			if deleted == 0 {
				a.updateNotice = L.SettingsSnapPruneNone()
			} else {
				a.updateNotice = L.SettingsSnapPruned(strconv.Itoa(deleted), fmtBytes(freed))
			}
			a.Refresh()
		})
	})
}

func (a *App) renameLibrary(libID identity.LibraryID, name string) {
	if a.node == nil || libID == "" {
		return
	}
	st := a.getSettingsState()
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return
	}
	a.async(func() {
		_, err := a.node.RenameLibrary(a.ctx, libID, trimmed)
		a.later(func() {
			if err != nil {
				st.libErr = uiErr(err)
				st.libNotice = ""
				return
			}
			st.libErr = ""
			st.libNotice = trimmed
			st.editLibID = ""
			a.Refresh()
		})
	})
}

func (a *App) pickAndAddLibraryRoot(libID identity.LibraryID) {
	if a.node == nil || libID == "" || a.window == nil {
		return
	}
	win := a.window
	st := a.getSettingsState()
	a.async(func() {
		roots, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     L.ActionChooseFolder(),
			Directory: true,
		})
		if err != nil || len(roots) == 0 || strings.TrimSpace(roots[0]) == "" {
			return
		}
		_, err = a.node.AddLibraryRoot(a.ctx, libID, roots[0])
		a.later(func() {
			if err != nil {
				st.libErr = uiErr(err)
				return
			}
			st.libErr = ""
			a.Refresh()
		})
	})
}

func (a *App) removeLibraryRoot(libID identity.LibraryID, rootPath string) {
	if a.node == nil || libID == "" || strings.TrimSpace(rootPath) == "" {
		return
	}
	st := a.getSettingsState()
	a.async(func() {
		err := a.node.RemoveLibraryRoot(a.ctx, libID, rootPath)
		a.later(func() {
			if err != nil {
				st.libErr = uiErr(err)
				return
			}
			st.libErr = ""
			a.Refresh()
		})
	})
}

func (a *App) deleteLibrary(libID identity.LibraryID) {
	if a.node == nil || libID == "" {
		return
	}
	st := a.getSettingsState()
	a.async(func() {
		_, err := a.node.DeleteLibrary(a.ctx, libID, "")
		a.later(func() {
			if err != nil {
				st.libErr = uiErr(err)
				return
			}
			st.libErr = ""
			st.libNotice = L.SyncReasonLibraryRemoved()
			st.confirmDelID = ""
			if st.editLibID == libID {
				st.editLibID = ""
			}
			a.Refresh()
		})
	})
}

func (a *App) dbSizesLine() string {
	if a.diagBundle == nil || len(a.diagBundle.DatabaseBytes) == 0 {
		return L.SettingsDiagDB()
	}
	return fmt.Sprintf("catalog.db (%s) · media.db (%s) · userdata.db (%s)",
		fmtBytes(a.diagBundle.DatabaseBytes["catalog.db"]),
		fmtBytes(a.diagBundle.DatabaseBytes["media.db"]),
		fmtBytes(a.diagBundle.DatabaseBytes["userdata.db"]),
	)
}

func (a *App) diagFFmpegLine() string {
	if a.diagBundle == nil {
		return ""
	}
	if !a.diagBundle.FFmpeg.Found {
		return L.SettingsDiagFFmpegMissing()
	}
	enc := mediagui.EncoderName(a.diagBundle.FFmpeg.PreferredEncoder, a.diagBundle.FFmpeg.Encoders)
	if enc == "" {
		enc = L.OptEncoderUnavailable()
	}
	return L.SettingsDiagFFmpegReady(ffmpegSourceLabel(a.diagBundle.FFmpeg.Source), enc)
}

func (a *App) loadDiagnostics() {
	if a.node == nil {
		return
	}
	a.async(func() {
		b, err := a.node.ExportDiagnosticsBundle(a.ctx)
		if err != nil {
			return
		}
		a.later(func() {
			cp := b
			a.diagBundle = &cp
		})
	})
}

func (a *App) exportDiagnostics() {
	if a.node == nil {
		return
	}
	win := a.window
	defaultDest := filepath.Join(a.dir, "momo-diagnostics.json")
	a.async(func() {
		dest := defaultDest
		if win != nil {
			chosen, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
				Parent:      win,
				Title:       L.SettingsExportDiag(),
				DefaultPath: "momo-diagnostics.json",
				Filters:     []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
			})
			if err != nil || strings.TrimSpace(chosen) == "" {
				return
			}
			dest = chosen
		}
		b, err := a.node.WriteDiagnosticsJSON(a.ctx, dest)
		a.later(func() {
			if err != nil {
				a.diagNotice = uiErr(err)
				return
			}
			cp := b
			a.diagBundle = &cp
			a.diagNotice = L.SettingsDiagSaved(filepath.Base(dest))
		})
	})
}

func (a *App) createPreUpgradeSnapshot() {
	if a.node == nil {
		return
	}
	a.async(func() {
		dir, err := updater.PrepareSafeUpgrade(a.ctx, a.node.Store(), a.dir, version.Version)
		a.later(func() {
			if err != nil {
				a.updateNotice = uiErr(err)
				return
			}
			a.updateNotice = L.SettingsSnapSaved(filepath.Base(dir))
			a.Refresh()
		})
	})
}

func (a *App) exportLocalDBSnapshot() {
	if a.node == nil || a.window == nil {
		return
	}
	win := a.window
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            win,
			Title:             L.SettingsSnapExport(),
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		err = a.node.ExportLocalDBSnapshot(a.ctx, paths[0])
		a.later(func() {
			if err != nil {
				a.updateNotice = uiErr(err)
			} else {
				a.updateNotice = L.SettingsSnapExported()
			}
		})
	})
}

func (a *App) importLocalDBSnapshot() {
	if a.node == nil || a.window == nil {
		return
	}
	win := a.window
	a.async(func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:    win,
			Title:     L.SettingsSnapImport(),
			Directory: true,
		})
		if err != nil || len(paths) == 0 || strings.TrimSpace(paths[0]) == "" {
			return
		}
		a.later(func() { a.restoreLocalDBSnapshotDir(paths[0]) })
	})
}

func (a *App) restoreLocalDBSnapshotDir(snapDir string) {
	if a.node == nil || strings.TrimSpace(snapDir) == "" {
		return
	}
	a.async(func() {
		if err := a.node.StageLocalDBRestore(a.ctx, snapDir); err != nil {
			a.later(func() { a.updateNotice = uiErr(err) })
			return
		}
		a.later(func() { a.updateNotice = L.SettingsSnapRestoring() })
		a.relaunch()
	})
}

func (a *App) toggleAutostart() {
	next := !a.prefs.Autostart
	a.async(func() {
		err := platform.ApplyAutostart(next)
		a.later(func() {
			if err != nil {
				a.diagNotice = uiErr(err)
				return
			}
			pr := a.prefs
			pr.Autostart = next
			a.diagNotice = ""
			a.savePrefs(pr)
		})
	})
}

func (a *App) updateLibrarySettings(libID identity.LibraryID, mode, tpl string, autoFetch bool) {
	if a.node == nil {
		return
	}
	a.async(func() {
		_, _ = a.node.UpdateLibraryPolicy(a.ctx, libID, mode, tpl, autoFetch)
		a.later(func() { a.Refresh() })
	})
}

// privacyToggleBtn renders a legacy Enabled/Disabled pill toggle button kept
// for sibling desktop pages (automation.go, optimizer.go).
func (a *App) privacyToggleBtn(key string, enabled bool, onClick func()) {
	p := a.pal()
	lbl := L.SourcesDisabled()
	bg, fg, border := p.subtle, p.text, p.border
	if enabled {
		lbl = L.SourcesEnabled()
		bg, fg, border = p.tint, p.accentText, p.tintBorder
	}
	ui.Button(lbl).Key(key).Style(
		s.Background(bg), s.TextColor(fg), s.Radius(radiusCtl), s.Padding(6, 12),
		s.BorderWidth(1), s.BorderColor(border),
	).OnClick(onClick)
}

type choiceOpt struct {
	key     string
	label   string
	active  bool
	onClick func()
}

func (a *App) choiceRow(title string, opts []choiceOpt) {
	p := a.pal()
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(13), s.FontWeight(600), s.TextColor(p.text))
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Wrap(true)).Children(func() {
			for _, o := range opts {
				bg, fg, border := p.subtle, p.text, p.border
				if o.active {
					bg, fg, border = p.tint, p.accentText, p.tintBorder
				}
				ui.ButtonBase().Key(o.key).Label(o.label).Style(
					s.Padding(6, 12), s.Radius(radiusCtl),
					s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
				).Children(func() {
					ui.Text(o.label).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(fg))
				}).OnClick(o.onClick)
			}
		})
	})
}

func (a *App) setLanguage(lang string) {
	a.chooseLanguage(lang)
}

func (a *App) setTheme(theme string) {
	pr := a.prefs
	pr.Theme = theme
	ApplyTheme(theme)
	a.savePrefs(pr)
}

func (a *App) setAccent(accent string) {
	pr := a.prefs
	pr.Accent = accent
	a.savePrefs(pr)
}

func (a *App) setNav(layout string, rail bool) {
	pr := a.prefs
	pr.NavLayout = layout
	pr.SidebarRail = rail
	a.savePrefs(pr)
}
