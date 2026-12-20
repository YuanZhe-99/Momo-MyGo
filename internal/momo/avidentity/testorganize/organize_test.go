package testorganize

import (
	"context"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/organize"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func TestRenderTemplateSanitizationAndFallbacks(t *testing.T) {
	cases := []struct {
		name string
		tpl  string
		in   TemplateFields
		want string
	}{
		{
			name: "standard template",
			tpl:  DefaultTemplate,
			in: TemplateFields{
				Year: "2026-08-12", Studio: "Kaze Pictures", Code: "MOMO-104",
				Title: "Summer: Harbor/Walk?", Ext: "mkv",
			},
			want: "2026/Kaze Pictures/MOMO-104 - Summer Harbor Walk/MOMO-104.mkv",
		},
		{
			name: "windows reserved device name and trailing dots",
			tpl:  "{Studio}/{Code}.{Ext}",
			in:   TemplateFields{Studio: "CON", Code: "NUL...", Ext: "mp4"},
			want: "_CON/_NUL.mp4",
		},
		{
			name: "multi-part preserved automatically",
			tpl:  "{Code}/{Code}.{Ext}",
			in:   TemplateFields{Code: "YUKI-117", Part: "cd2", Ext: "mp4"},
			want: "YUKI-117/YUKI-117-cd2.mp4",
		},
		{
			name: "missing fields use safe fallbacks",
			tpl:  DefaultTemplate,
			in:   TemplateFields{Code: "SORA-042", Ext: "mp4"},
			want: "Unknown Year/Unknown Studio/SORA-042 - SORA-042/SORA-042.mp4",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RenderTemplate(tc.tpl, tc.in)
			if err != nil {
				t.Fatalf("RenderTemplate: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
			if strings.Contains(got, "..") {
				t.Fatalf("path traversal segment in %q", got)
			}
		})
	}
}

func TestDryRunApplyCrossVolumeConflictAndUndo(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root := t.TempDir()
	incoming := filepath.Join(root, "incoming")
	if err := os.MkdirAll(incoming, 0o755); err != nil {
		t.Fatal(err)
	}

	// File 1: MOMO-104 with companion NFO and poster.
	srcVideo := filepath.Join(incoming, "momo104_raw.mp4")
	srcNFO := filepath.Join(incoming, "momo104_raw.nfo")
	srcCover := filepath.Join(incoming, "poster.png")
	if err := os.WriteFile(srcVideo, []byte("synthetic-video-payload-104"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcNFO, []byte(`<movie><num>MOMO-104</num><title>Harbor Walk</title><studio>Kaze</studio><premiered>2026-05-01</premiered></movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcCover, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, 0o600); err != nil {
		t.Fatal(err)
	}

	// File 2: SORA-042 whose destination already exists on disk (must be skipped, never overwritten!).
	srcConflict := filepath.Join(incoming, "SORA-042.mp4")
	if err := os.WriteFile(srcConflict, []byte("new-sora-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	existingDst := filepath.Join(root, "Unknown Year", "Unknown Studio", "SORA-042 - SORA-042", "SORA-042.mp4")
	if err := os.MkdirAll(filepath.Dir(existingDst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(existingDst, []byte("EXISTING-PROTECTED-FILE"), 0o600); err != nil {
		t.Fatal(err)
	}

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name:         "Organize Test",
		Roots:        []string{root},
		Mode:         storage.ModeOrganize,
		PathTemplate: DefaultTemplate,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanLibrary(ctx, st, lib, DefaultTemplate)
	if err != nil {
		t.Fatalf("PlanLibrary: %v", err)
	}
	if plan.ReadyCount != 1 || plan.ConflictCount != 1 {
		t.Fatalf("plan counts = ready:%d conflict:%d, want ready:1 conflict:1 (%+v)", plan.ReadyCount, plan.ConflictCount, plan.Items)
	}

	// Apply with forceCrossVolume=true to verify copy -> SHA-256 verify -> commit -> cleanup.
	batch, err := ApplyPlan(ctx, st, plan, true)
	if err != nil {
		t.Fatalf("ApplyPlan: %v", err)
	}
	if batch.MovedCount != 1 || batch.ConflictCount != 1 {
		t.Fatalf("batch = %+v, want moved=1 conflict=1", batch)
	}

	// Verify MOMO-104 + companions moved to organized destination.
	dstVideo := filepath.Join(root, "2026", "Kaze", "MOMO-104 - Harbor Walk", "MOMO-104.mp4")
	dstNFO := filepath.Join(root, "2026", "Kaze", "MOMO-104 - Harbor Walk", "MOMO-104.nfo")
	if _, err := os.Stat(dstVideo); err != nil {
		t.Fatalf("expected organized video at %s: %v", dstVideo, err)
	}
	if _, err := os.Stat(dstNFO); err != nil {
		t.Fatalf("expected companion NFO at %s: %v", dstNFO, err)
	}
	if _, err := os.Stat(srcVideo); !os.IsNotExist(err) {
		t.Fatalf("source video should have been removed after hash-verified commit")
	}

	// Verify conflicting destination was NEVER overwritten.
	gotExisting, err := os.ReadFile(existingDst)
	if err != nil || string(gotExisting) != "EXISTING-PROTECTED-FILE" {
		t.Fatalf("conflicting destination was modified: %q err=%v", string(gotExisting), err)
	}

	// One-click UndoBatch must restore video + companion NFO and media.db paths.
	if err := UndoBatch(ctx, st, batch.BatchID); err != nil {
		t.Fatalf("UndoBatch: %v", err)
	}
	if _, err := os.Stat(srcVideo); err != nil {
		t.Fatalf("expected UndoBatch to restore %s: %v", srcVideo, err)
	}
	if _, err := os.Stat(srcNFO); err != nil {
		t.Fatalf("expected UndoBatch to restore %s: %v", srcNFO, err)
	}
}

func TestRenderTemplateOptionalTokensSeparatorsAndFormatting(t *testing.T) {
	cases := []struct {
		name string
		tpl  string
		in   TemplateFields
		want string
	}{
		{
			name: "custom unknown year label",
			tpl:  "{Year}/{Code}/{Code}.{Ext}",
			in:   TemplateFields{UnknownYearLabel: "Unknown", Code: "MOMO-104", Ext: "mkv"},
			want: "Unknown/MOMO-104/MOMO-104.mkv",
		},
		{
			name: "unsafe unknown year label sanitized or falls back",
			tpl:  "{Year}/{Code}.{Ext}",
			in:   TemplateFields{UnknownYearLabel: "../..", Code: "MOMO-104", Ext: "mp4"},
			want: "Unknown Year/MOMO-104.mp4",
		},
		{
			name: "single-part strips trailing hyphen before empty Part",
			tpl:  "{Year}/{Code}/{Code}-{Part}.{Ext}",
			in:   TemplateFields{Year: "2026", Code: "MOMO-104", Ext: "mkv"},
			want: "2026/MOMO-104/MOMO-104.mkv",
		},
		{
			name: "single-part strips underscore and double separator",
			tpl:  "{Code}__{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Ext: "mkv"},
			want: "MOMO-104.mkv",
		},
		{
			name: "standard and original editions omitted with separators and brackets",
			tpl:  "{Code} - [{Edition}]_({Subtitle})_{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Edition: "Standard", Ext: "mkv"},
			want: "MOMO-104.mkv",
		},
		{
			name: "original edition omitted while uncensored preserved",
			tpl:  "{Code}-{Edition}-{Subtitle}-{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Edition: "Original", Subtitle: "C", Ext: "mp4"},
			want: "MOMO-104-C.mp4",
		},
		{
			name: "non-generic edition and numeric part preserved",
			tpl:  "{Code}-{Edition}-{Subtitle}-{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Edition: "Uncensored", Subtitle: "C", Part: FormatPart(2, PartFormatNum), Ext: "mp4"},
			want: "MOMO-104-Uncensored-C-2.mp4",
		},
		{
			name: "zero-padded part format",
			tpl:  "{Code}_{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Part: FormatPart(3, PartFormatNum2), Ext: "mkv"},
			want: "MOMO-104_03.mkv",
		},
		{
			name: "part keyword format",
			tpl:  "{Code}-{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Part: FormatPart(1, PartFormatPart), Ext: "mkv"},
			want: "MOMO-104-part1.mkv",
		},
		{
			name: "implicit subtitle preserved before explicit Part token",
			tpl:  "{Year}/{Code}/{Code}-{Part}.{Ext}",
			in:   TemplateFields{Year: "2026", Code: "MOMO-104", Subtitle: "C", Part: FormatPart(1, PartFormatNum), Ext: "mkv"},
			want: "2026/MOMO-104/MOMO-104-C-1.mkv",
		},
		{
			name: "explicit subtitle after part respected without duplication",
			tpl:  "{Code}-{Part}-{Subtitle}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Subtitle: "C", Part: "1", Ext: "mkv"},
			want: "MOMO-104-1-C.mkv",
		},
		{
			name: "implicit subtitle preserved for single-part",
			tpl:  "{Year}/{Code}/{Code}-{Part}.{Ext}",
			in:   TemplateFields{Year: "2026", Code: "MOMO-104", Subtitle: "C", Ext: "mkv"},
			want: "2026/MOMO-104/MOMO-104-C.mkv",
		},
		{
			name: "leading empty optional token trims trailing separator",
			tpl:  "{Edition}-{Subtitle}_{Code}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Ext: "mp4"},
			want: "MOMO-104.mp4",
		},
		{
			name: "empty optional directory segment dropped",
			tpl:  "{Year}/{Edition}/{Code}.{Ext}",
			in:   TemplateFields{Year: "2026", Edition: "Original", Code: "MOMO-104", Ext: "mp4"},
			want: "2026/MOMO-104.mp4",
		},
		{
			name: "nested group keeps remaining token without stray separator",
			tpl:  "{Code} ({Edition}-{Part}).{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Part: "1", Ext: "mkv"},
			want: "MOMO-104 (1).mkv",
		},
		{
			name: "nested group removed entirely when both empty",
			tpl:  "{Code} ({Edition}-{Part}).{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Ext: "mkv"},
			want: "MOMO-104.mkv",
		},
		{
			name: "dot-separated optional token keeps extension dot",
			tpl:  "{Code}.{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Ext: "mkv"},
			want: "MOMO-104.mkv",
		},
		{
			name: "middle optional token leaves single separator",
			tpl:  "{Code} - {Edition} - {Title}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Title: "Harbor", Ext: "mkv"},
			want: "MOMO-104 - Harbor.mkv",
		},
		{
			name: "literal word before Part avoids splitting word with -C",
			tpl:  "{Code}-part{Part}.{Ext}",
			in:   TemplateFields{Code: "MOMO-104", Subtitle: "C", Part: "2", Ext: "mkv"},
			want: "MOMO-104-part2-C.mkv",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RenderTemplate(tc.tpl, tc.in)
			if err != nil {
				t.Fatalf("RenderTemplate: %v", err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPlanLibraryCustomUnknownYearNumericPartsAndSubtitle(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root := t.TempDir()
	in := filepath.Join(root, "in")
	_ = os.MkdirAll(in, 0o755)
	_ = os.WriteFile(filepath.Join(in, "MOMO-301-C.mp4"), testMP4("av01", 1920, 1080, 3600, 1), 0o600)
	_ = os.WriteFile(filepath.Join(in, "MOMO-301-C.sup"), []byte("pgs-sub"), 0o600)
	_ = os.WriteFile(filepath.Join(in, "MOMO-301.mp4"), testMP4("av01", 1920, 1080, 3600, 2), 0o600)
	_ = os.WriteFile(filepath.Join(in, "MOMO-302-cd1.mp4"), testMP4("av01", 1920, 1080, 1800, 3), 0o600)
	_ = os.WriteFile(filepath.Join(in, "MOMO-302-cd2.mp4"), testMP4("av01", 1920, 1080, 1800, 4), 0o600)

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name:             "CustomOrg",
		Roots:            []string{root},
		Mode:             storage.ModeOrganize,
		PathTemplate:     "{Year}/{Code}/{Code}-{Edition}-{Part}.{Ext}",
		UnknownYearLabel: "Unknown",
		PartFormat:       PartFormatNum,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ConflictCount != 0 || plan.ReadyCount != 4 {
		t.Fatalf("ready=%d conflict=%d want 4/0 (%+v)", plan.ReadyCount, plan.ConflictCount, plan.Items)
	}
	bySrc := map[string]PlanItem{}
	for _, it := range plan.Items {
		bySrc[it.SrcRel] = it
	}
	want := map[string]string{
		"in/MOMO-301-C.mp4":   "Unknown/MOMO-301/MOMO-301-C.mp4",
		"in/MOMO-301.mp4":     "Unknown/MOMO-301/MOMO-301.mp4",
		"in/MOMO-302-cd1.mp4": "Unknown/MOMO-302/MOMO-302-1.mp4",
		"in/MOMO-302-cd2.mp4": "Unknown/MOMO-302/MOMO-302-2.mp4",
	}
	for src, dst := range want {
		if got := bySrc[src].DstRel; got != dst {
			t.Fatalf("%s -> %q, want %q", src, got, dst)
		}
	}
	if len(bySrc["in/MOMO-301-C.mp4"].Companions) != 1 || bySrc["in/MOMO-301-C.mp4"].Companions[0].DstRel != "Unknown/MOMO-301/MOMO-301-C.sup" {
		t.Fatalf("expected .sup companion moved with -C file, got %+v", bySrc["in/MOMO-301-C.mp4"].Companions)
	}
}
