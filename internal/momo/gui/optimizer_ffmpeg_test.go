package gui

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	L "github.com/YuanZhe-99/Momo-MyGo/locales"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/ffmpegbin"
	"github.com/YuanZhe-99/MyGo-MediaCore/optimizer"
)

func TestOptimizerMissingFFmpegGuidanceAndActions(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	a, _ := newTestApp(t, true)
	st := a.getManageState()
	var openedURL string
	st.openExternalFn = func(u string) error {
		openedURL = u
		return nil
	}

	a.optProbe = &optimizer.ProbeReport{
		FFmpegFound: false,
		Encoders: []optimizer.EncoderCapability{
			{Name: "av1_nvenc", DisplayName: "NVENC AV1", Hardware: true, Available: false, Reason: "ffmpeg not found"},
			{Name: "libsvtav1", DisplayName: "SVT-AV1 (CPU)", Hardware: false, Available: false, Reason: "ffmpeg not found"},
		},
	}
	a.page = pageOptimizer
	a.changed()

	tt := ui.NewTester(a.view, 1280, 1000)
	tt.SetLocale("en")
	tt.Frame()

	for _, want := range []string{
		en.OptFFmpegMissing(),
		en.OptFFmpegMissingDesc(),
		en.OptFFmpegChooseBtn(),
		en.OptFFmpegCopyCmd(),
		en.OptFFmpegOpenDownloads(),
		ffmpegInstallCommand(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Missing FFmpeg state omitted %q", want)
		}
	}
	if ffmpegbin.SupportedPlatform() && !tt.HasText(en.OptFFmpegInstallBtn()) {
		t.Fatalf("Missing FFmpeg state omitted %q on supported desktop platform", en.OptFFmpegInstallBtn())
	}
	// Do not mislead the user with individual unavailable encoder rows when FFmpeg itself is absent.
	for _, hidden := range []string{"NVENC AV1", "SVT-AV1 (CPU)"} {
		if tt.HasText(hidden) {
			t.Fatalf("Missing FFmpeg state should not list encoder row %q", hidden)
		}
	}

	// Clicking Download page opens official FFmpeg downloads URL.
	if err := tt.Click(en.OptFFmpegOpenDownloads()); err != nil {
		t.Fatalf("could not click %q: %v", en.OptFFmpegOpenDownloads(), err)
	}
	tt.Frame()
	if openedURL != ffmpegOfficialDownloadsURL {
		t.Fatalf("expected external URL %q, got %q", ffmpegOfficialDownloadsURL, openedURL)
	}
}

func TestOptimizerManagedFFmpegProbeDetailsAndSettingsDiagnostics(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "en" })
	defer i18n.SetLocaleFunc(nil)
	en := L.In("en")

	a, _ := newTestApp(t, true)
	a.optProbe = &optimizer.ProbeReport{
		FFmpegFound:      true,
		FFprobeFound:     true,
		FFmpegSource:     ffmpegbin.SourceManaged,
		FFmpegVersion:    "ffmpeg version n9.1-test",
		ManagedInstalled: true,
		Preferred:        "libsvtav1",
		Encoders: []optimizer.EncoderCapability{
			{Name: "av1_nvenc", DisplayName: "NVENC AV1", Hardware: true, Available: false, Reason: "Cannot load nvcuda.dll"},
			{Name: "libsvtav1", DisplayName: "SVT-AV1 (CPU)", Hardware: false, BitDepth10: true, Available: true},
		},
	}
	a.page = pageOptimizer
	a.changed()

	tt := ui.NewTester(a.view, 1280, 1000)
	tt.SetLocale("en")
	tt.Frame()

	for _, want := range []string{
		en.OptFFmpegTitle(),
		en.OptFFmpegSourceManaged(),
		en.OptFFmpegRemoveBtn(),
		en.OptFFmpegChooseBtn(),
		en.OptProbeDetailsToggle(),
		"SVT-AV1 (CPU)",
	} {
		if !tt.HasText(want) {
			t.Fatalf("Ready FFmpeg state omitted %q", want)
		}
	}
	// Redacted failure details must stay collapsed until clicked.
	if tt.HasText("nvcuda.dll") {
		t.Fatal("Probe details leaked into main view before expanding disclosure")
	}

	if err := tt.Click(en.OptProbeDetailsToggle()); err != nil {
		t.Fatalf("could not click %q: %v", en.OptProbeDetailsToggle(), err)
	}
	tt.Frame()
	if !tt.HasText("nvcuda.dll") || !tt.HasText("ffmpeg version n9.1-test") {
		t.Fatal("Expanded probe details did not show FFmpeg version and redacted encoder failure reason")
	}

	// Installing progress bar renders live download status.
	st := a.getManageState()
	st.optFFmpegInstalling = true
	st.optFFmpegProgress = ffmpegbin.InstallProgress{
		Phase:           "downloading",
		DownloadedBytes: 50 << 20,
		TotalBytes:      100 << 20,
		Percent:         42,
	}
	a.changed()
	tt.Frame()
	if !tt.HasText(en.OptFFmpegInstalling()) || !tt.HasText("42%") {
		t.Fatal("FFmpeg installing progress bar missing label or percentage")
	}
	st.optFFmpegInstalling = false

	// Settings Diagnostics disclosure surfaces FFmpeg & encoder health summary.
	a.settingsOpen = true
	a.settingsTab = settingsTabDiagnostics
	a.getSettingsState().diagOpen = true
	a.diagBundle = &core.DiagnosticsBundle{
		FFmpeg: core.DiagnosticsFFmpeg{
			Found:            true,
			Source:           ffmpegbin.SourceManaged,
			PreferredEncoder: "libsvtav1",
		},
	}
	a.changed()
	tt.Frame()
	wantReady := en.SettingsDiagFFmpegReady(en.OptFFmpegSourceManaged(), "SVT-AV1 (CPU)")
	if !tt.HasText(wantReady) {
		t.Fatalf("Settings Diagnostics missing ready FFmpeg line %q", wantReady)
	}

	a.diagBundle.FFmpeg.Found = false
	a.changed()
	tt.Frame()
	if !tt.HasText(en.SettingsDiagFFmpegMissing()) {
		t.Fatalf("Settings Diagnostics missing absent FFmpeg line %q", en.SettingsDiagFFmpegMissing())
	}
}
