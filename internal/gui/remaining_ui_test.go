package gui

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"github.com/YuanZhe-99/Momo-MyGo/internal/platform"
	L "github.com/YuanZhe-99/Momo-MyGo/locales"
)

func TestRemainingViewsAndHonestCredentialStatus(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)

	a, _ := newTestApp(t, true)
	tt := ui.NewTester(a.view, 1240, 800)
	tt.SetLocale("en")

	// Attaching a SecretStore transitions Privacy badge to Encrypted without touching OS keychain.
	ss := platform.NewSecretStore("com.yuanzhe.momomygo.test")
	a.node.SetSecretStore(&ss)
	a.settingsOpen = true
	a.settingsTab = settingsTabPrivacy
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsCredEncrypted()) {
		t.Fatal("expected Encrypted badge when OS SecretStore is attached")
	}

	// Updates tab renders 3-DB snapshot export/import & list header.
	a.settingsTab = settingsTabUpdates
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").SettingsSnapListTitle()) || !tt.HasText(L.In("en").SettingsSnapExport()) {
		t.Fatal("Settings Updates tab missing local snapshot export/list controls")
	}

	// Backup page renders local library archive card.
	a.settingsOpen = false
	a.page = pageBackup
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").BackupLocalArchiveTitle()) || !tt.HasText(L.In("en").BackupExportDB()) {
		t.Fatal("Backup page missing local library archive export/import card")
	}

	// Optimizer page renders resource guards and purge expired button.
	a.page = pageOptimizer
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").OptOnlyOnAC()) || !tt.HasText(L.In("en").OptPurgeExpired()) {
		t.Fatal("Optimizer page missing resource guards or purge expired button")
	}

	// Sources page renders custom JSON catalog API form & field priority card.
	a.page = pageSources
	a.changed()
	tt.Frame()
	if !tt.HasText(L.In("en").FetchCustomAddTitle()) || !tt.HasText(L.In("en").FetchFieldPriority()) {
		t.Fatal("Sources page missing custom API or field priority card")
	}
}
