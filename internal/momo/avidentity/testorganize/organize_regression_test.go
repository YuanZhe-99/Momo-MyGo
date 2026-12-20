package testorganize

import (
	"bytes"
	"context"
	"encoding/binary"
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

func testMP4(fourcc string, width, height, durSec uint32, salt byte) []byte {
	box := func(typ string, payload []byte) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.BigEndian, uint32(8+len(payload)))
		b.WriteString(typ)
		b.Write(payload)
		return b.Bytes()
	}
	ftyp := box("ftyp", []byte{'i', 's', 'o', 'm', 0, 0, 2, salt})
	mvhd := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhd[12:16], 1000)
	binary.BigEndian.PutUint32(mvhd[16:20], durSec*1000)
	tkhd := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhd[76:80], width<<16)
	binary.BigEndian.PutUint32(tkhd[80:84], height<<16)
	entry := box(fourcc, make([]byte, 8))
	var stsd bytes.Buffer
	stsd.Write([]byte{0, 0, 0, 0})
	_ = binary.Write(&stsd, binary.BigEndian, uint32(1))
	stsd.Write(entry)
	trak := box("trak", append(box("tkhd", tkhd), box("mdia", box("minf", box("stbl", box("stsd", stsd.Bytes()))))...))
	moov := box("moov", append(box("mvhd", mvhd), trak...))
	return append(ftyp, moov...)
}

func TestMultiPartVariantsAndPerPartSidecars(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time {
		return time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	in := filepath.Join(root, "incoming")
	_ = os.MkdirAll(in, 0o755)

	files := map[string]string{
		"XX-1234565-1_C.mp4":     "XX-1234565/XX-1234565-C-cd1.mp4",
		"XX-1234565_2.mp4":       "XX-1234565/XX-1234565-cd2.mp4",
		"XX-1234565__3.mp4":      "XX-1234565/XX-1234565-cd3.mp4",
		"XX-1234565-_4.mp4":      "XX-1234565/XX-1234565-cd4.mp4",
		"XX-1234565-05.mp4":      "XX-1234565/XX-1234565-cd5.mp4",
		"XX-1234565-cd6.mp4":     "XX-1234565/XX-1234565-cd6.mp4",
		"XX-1234565-part7.mp4":   "XX-1234565/XX-1234565-cd7.mp4",
		"FC2-PPV-1234565__2.mp4": "FC2-PPV-1234565/FC2-PPV-1234565-cd2.mp4",
	}
	var salt byte = 1
	for name := range files {
		_ = os.WriteFile(filepath.Join(in, name), testMP4("avc1", 1920, 1080, 1800, salt), 0o600)
		salt++
	}
	// Per-part sidecars (including language-tagged subtitle) must stay strictly bound to their own part.
	_ = os.WriteFile(filepath.Join(in, "XX-1234565-1_C.srt"), []byte("sub-1"), 0o600)
	_ = os.WriteFile(filepath.Join(in, "XX-1234565-1_C.zh.srt"), []byte("sub-1-zh"), 0o600)
	_ = os.WriteFile(filepath.Join(in, "XX-1234565_2.srt"), []byte("sub-2"), 0o600)
	_ = os.WriteFile(filepath.Join(in, "XX-1234565_2.nfo"), []byte("<movie><num>XX-1234565</num></movie>"), 0o600)

	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name: "Parts", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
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
	if plan.ConflictCount != 0 || plan.ReadyCount != len(files) {
		t.Fatalf("plan ready=%d conflict=%d want %d/0 (%+v)", plan.ReadyCount, plan.ConflictCount, len(files), plan.Items)
	}
	gotDst := map[string]PlanItem{}
	for _, it := range plan.Items {
		gotDst[filepath.Base(it.SrcRel)] = it
	}
	for srcName, wantRel := range files {
		it, ok := gotDst[srcName]
		if !ok || it.DstRel != wantRel || it.Status != "ready" {
			t.Fatalf("%s -> %+v, want ready %q", srcName, it, wantRel)
		}
	}

	batch, err := ApplyPlan(ctx, st, plan, false)
	if err != nil || batch.MovedCount != len(files) {
		t.Fatalf("ApplyPlan = %+v err=%v", batch, err)
	}
	assertFileContent := func(rel, want string) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || string(b) != want {
			t.Fatalf("%s = %q err=%v, want %q", rel, string(b), err, want)
		}
	}
	assertFileContent("XX-1234565/XX-1234565-C-cd1.srt", "sub-1")
	assertFileContent("XX-1234565/XX-1234565-C-cd1.zh.srt", "sub-1-zh")
	assertFileContent("XX-1234565/XX-1234565-cd2.srt", "sub-2")
	assertFileContent("XX-1234565/XX-1234565-cd2.nfo", "<movie><num>XX-1234565</num></movie>")
}

func TestSameCodeDisambiguationAndDeterministicCrossNodeOrdering(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	root := t.TempDir()
	in := filepath.Join(root, "in")
	_ = os.MkdirAll(filepath.Join(in, "d1"), 0o755)
	_ = os.MkdirAll(filepath.Join(in, "d2"), 0o755)

	// (a) Sibling -A / -B letter suffixes.
	_ = os.WriteFile(filepath.Join(in, "SIB-001-A.mp4"), testMP4("avc1", 1920, 1080, 1800, 1), 0o600)
	_ = os.WriteFile(filepath.Join(in, "SIB-001-B.mp4"), testMP4("avc1", 1920, 1080, 1800, 2), 0o600)
	// (b) Distinct video codec tags.
	_ = os.WriteFile(filepath.Join(in, "COD-001-h264.mp4"), testMP4("avc1", 1920, 1080, 3600, 3), 0o600)
	_ = os.WriteFile(filepath.Join(in, "COD-001-av1.mp4"), testMP4("av01", 1920, 1080, 3600, 4), 0o600)
	// (b2) Distinct -C (Chinese sub, untagged edition) vs -U (Uncensored edition) — NOT contiguous sibling letters.
	_ = os.WriteFile(filepath.Join(in, "KAZE-001-C.mp4"), testMP4("avc1", 1920, 1080, 3600, 5), 0o600)
	_ = os.WriteFile(filepath.Join(in, "KAZE-001-U.mp4"), testMP4("avc1", 1920, 1080, 3600, 6), 0o600)
	// (c) Identical tags -> deterministic -cd1 / -cd2.
	_ = os.WriteFile(filepath.Join(in, "d1", "DET-001.mp4"), testMP4("avc1", 1920, 1080, 1200, 7), 0o600)
	_ = os.WriteFile(filepath.Join(in, "d2", "DET-001.mp4"), testMP4("avc1", 1920, 1080, 1200, 8), 0o600)
	// Unrelated existing untracked file on disk -> MUST stay skipped_conflict.
	_ = os.WriteFile(filepath.Join(in, "UNK-001.mp4"), testMP4("avc1", 1920, 1080, 1200, 9), 0o600)

	lib, _ := st.CreateLibrary(ctx, storage.Library{
		Name: "Disambig", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	// Place untracked file at UNK-001 destination after scanning.
	untracked := filepath.Join(root, "UNK-001", "UNK-001.mp4")
	_ = os.MkdirAll(filepath.Dir(untracked), 0o755)
	_ = os.WriteFile(untracked, []byte("DO-NOT-TOUCH"), 0o600)

	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ReadyCount != 8 || plan.ConflictCount != 1 {
		t.Fatalf("plan ready=%d conflict=%d want 8/1 (%+v)", plan.ReadyCount, plan.ConflictCount, plan.Items)
	}
	bySrc := map[string]PlanItem{}
	for _, it := range plan.Items {
		bySrc[it.SrcRel] = it
	}
	if bySrc["in/SIB-001-A.mp4"].DstRel != "SIB-001/SIB-001-A.mp4" || bySrc["in/SIB-001-B.mp4"].DstRel != "SIB-001/SIB-001-B.mp4" {
		t.Fatalf("sibling letter disambiguation failed: A=%+v B=%+v", bySrc["in/SIB-001-A.mp4"], bySrc["in/SIB-001-B.mp4"])
	}
	if bySrc["in/COD-001-h264.mp4"].DstRel != "COD-001/COD-001-h264.mp4" || bySrc["in/COD-001-av1.mp4"].DstRel != "COD-001/COD-001-av1.mp4" {
		t.Fatalf("codec disambiguation failed: h264=%+v av1=%+v", bySrc["in/COD-001-h264.mp4"], bySrc["in/COD-001-av1.mp4"])
	}
	if bySrc["in/KAZE-001-C.mp4"].DstRel == bySrc["in/KAZE-001-U.mp4"].DstRel || strings.HasSuffix(bySrc["in/KAZE-001-U.mp4"].DstRel, "-U.mp4") {
		t.Fatalf("KAZE-001-C/U should disambiguate via edition, got C=%q U=%q", bySrc["in/KAZE-001-C.mp4"].DstRel, bySrc["in/KAZE-001-U.mp4"].DstRel)
	}
	if bySrc["in/UNK-001.mp4"].Status != "skipped_conflict" {
		t.Fatalf("untracked existing file must cause skipped_conflict, got %+v", bySrc["in/UNK-001.mp4"])
	}

	// Cross-node determinism: Node A and Node B share SyncFileIDs with reversed FileIDs/paths.
	makeNodePlan := func(fileID1, fileID2 identity.FileID, sync1, sync2 string, reverse bool) map[string]string {
		nst, _ := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
		defer nst.Close()
		nroot := t.TempDir()
		_ = os.MkdirAll(filepath.Join(nroot, "x"), 0o755)
		_ = os.MkdirAll(filepath.Join(nroot, "y"), 0o755)
		_ = os.WriteFile(filepath.Join(nroot, "x", "DET-009.mp4"), []byte("one"), 0o600)
		_ = os.WriteFile(filepath.Join(nroot, "y", "DET-009.mp4"), []byte("two"), 0o600)
		nlib, _ := nst.CreateLibrary(ctx, storage.Library{Name: "N", Roots: []string{nroot}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}"})
		mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "DET-009")
		_, _ = nst.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Namespace: identity.NamespaceStandard, Code: "DET-009", Title: "Det", Source: storage.SourceImport})
		ed, _ := nst.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
		add := func(fid identity.FileID, rel, sid string) {
			_, _ = nst.AddMediaFile(ctx, identity.MediaFile{FileID: fid, MediaID: mid, EditionID: ed.EditionID, LibraryID: nlib.LibraryID, RootPath: nroot, RelPath: rel, Available: true})
			_, _ = nst.UpdateMediaFileSyncMeta(ctx, fid, sid, "", 0, "", 1, nst.LocalNode(), true)
		}
		if reverse {
			add(fileID2, "y/DET-009.mp4", sync2)
			add(fileID1, "x/DET-009.mp4", sync1)
		} else {
			add(fileID1, "x/DET-009.mp4", sync1)
			add(fileID2, "y/DET-009.mp4", sync2)
		}
		p, err := PlanLibrary(ctx, nst, nlib, "")
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, it := range p.Items {
			sf, _ := nst.GetSyncMediaFile(ctx, it.FileID)
			out[sf.SyncFileID] = it.DstRel
		}
		return out
	}
	syncA := "0000000000000000000000000000000a"
	syncB := "0000000000000000000000000000000b"
	mapA := makeNodePlan("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", syncA, syncB, false)
	mapB := makeNodePlan("ffffffffffffffffffffffffffffffff", "11111111111111111111111111111111", syncA, syncB, true)
	if mapA[syncA] != "DET-009/DET-009-cd1.mp4" || mapA[syncB] != "DET-009/DET-009-cd2.mp4" || mapA[syncA] != mapB[syncA] || mapA[syncB] != mapB[syncB] {
		t.Fatalf("cross-node mismatch: A=%+v B=%+v", mapA, mapB)
	}
}

func TestCaseOnlyRenameSyncRevsNoLocalFallbackAndScopeFlags(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	// No "LOCAL" fallback in RenderTemplate.
	gotTitle, err := RenderTemplate("{Code}/{Code}.{Ext}", TemplateFields{Title: "My Holiday", Ext: "mp4"})
	if err != nil || gotTitle != "My Holiday/My Holiday.mp4" {
		t.Fatalf("empty code fallback with title = %q err=%v", gotTitle, err)
	}
	gotEmpty, err := RenderTemplate("{Code}/{Code}.{Ext}", TemplateFields{Ext: "mp4"})
	if err != nil || strings.Contains(gotEmpty, "LOCAL") {
		t.Fatalf("empty code fallback leaked LOCAL: %q err=%v", gotEmpty, err)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "MOMO-104")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, "momo-104.mkv"), testMP4("avc1", 1920, 1080, 300, 1), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "momo-104.srt"), []byte("sub"), 0o600)

	lib, _ := st.CreateLibrary(ctx, storage.Library{
		Name: "Case", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if _, err := scanner.ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanLibrary(ctx, st, lib, "")
	if err != nil {
		t.Fatal(err)
	}
	if plan.ReadyCount != 1 || plan.NoopCount != 0 || plan.Items[0].DstRel != "MOMO-104/MOMO-104.mkv" {
		t.Fatalf("case-only rename must be ready (not noop): %+v", plan)
	}
	sfBefore, _ := st.GetSyncMediaFile(ctx, plan.Items[0].FileID)

	batch, err := ApplyPlan(ctx, st, plan, true)
	if err != nil || batch.MovedCount != 1 {
		t.Fatalf("ApplyPlan case-only = %+v err=%v", batch, err)
	}
	readExactNames := func() map[string]bool {
		entries, _ := os.ReadDir(dir)
		m := map[string]bool{}
		for _, e := range entries {
			m[e.Name()] = true
		}
		return m
	}
	names := readExactNames()
	if !names["MOMO-104.mkv"] || !names["MOMO-104.srt"] {
		t.Fatalf("expected exact uppercase filenames on disk, got %+v", names)
	}
	sfAfter, _ := st.GetSyncMediaFile(ctx, plan.Items[0].FileID)
	if sfAfter.PathRev <= sfBefore.PathRev || sfAfter.SyncSeq <= sfBefore.SyncSeq {
		t.Fatalf("ApplyPlan did not bump path_rev/sync_seq: before=(%d,%d) after=(%d,%d)", sfBefore.PathRev, sfBefore.SyncSeq, sfAfter.PathRev, sfAfter.SyncSeq)
	}

	// Undo must reverse case-only rename and bump path_rev/sync_seq again.
	if err := UndoBatch(ctx, st, batch.BatchID); err != nil {
		t.Fatalf("UndoBatch case-only: %v", err)
	}
	namesUndo := readExactNames()
	if !namesUndo["momo-104.mkv"] || !namesUndo["momo-104.srt"] {
		t.Fatalf("expected exact lowercase filenames restored on disk, got %+v", namesUndo)
	}
	sfUndo, _ := st.GetSyncMediaFile(ctx, plan.Items[0].FileID)
	if sfUndo.PathRev <= sfAfter.PathRev || sfUndo.SyncSeq <= sfAfter.SyncSeq {
		t.Fatalf("UndoBatch did not bump path_rev/sync_seq: after=(%d,%d) undo=(%d,%d)", sfAfter.PathRev, sfAfter.SyncSeq, sfUndo.PathRev, sfUndo.SyncSeq)
	}

	// SaveTemplate bumps organize_template_rev and records local node.
	prevTplRev := lib.OrganizeTemplateRev
	updatedLib, err := SaveTemplate(ctx, st, lib.LibraryID, "{Code}/{Title}.{Ext}")
	if err != nil {
		t.Fatalf("SaveTemplate: %v", err)
	}
	if updatedLib.OrganizeTemplateRev <= prevTplRev || updatedLib.OrganizeTemplateNode != st.LocalNode() {
		t.Fatalf("SaveTemplate did not bump rev/node: %+v (prev=%d)", updatedLib, prevTplRev)
	}

	// Honor MoveSidecars=false and SanitizeFilenames=false.
	mid, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-104")
	_, _ = st.UpsertWork(ctx, storage.WorkMetadataUpdate{MediaID: mid, Title: "Summer: Walk?", Source: storage.SourceUser})
	updatedLib.MoveSidecars = false
	updatedLib.SanitizeFilenames = false
	updatedLib, err = st.UpdateLibrarySettings(ctx, updatedLib)
	if err != nil {
		t.Fatal(err)
	}
	planFlags, err := PlanLibrary(ctx, st, updatedLib, "{Code}/{Title}.{Ext}")
	if err != nil || len(planFlags.Items) != 1 {
		t.Fatalf("PlanLibrary with flags: %+v err=%v", planFlags, err)
	}
	if len(planFlags.Items[0].Companions) != 0 {
		t.Fatalf("expected 0 companions when MoveSidecars=false, got %+v", planFlags.Items[0].Companions)
	}
	if planFlags.Items[0].DstRel != "MOMO-104/Summer: Walk?.mkv" {
		t.Fatalf("expected unsanitized punctuation when SanitizeFilenames=false, got %q", planFlags.Items[0].DstRel)
	}
}

func TestPlanLibrarySkipsMissingCodeWhenTemplateUsesCode(t *testing.T) {
	ctx := context.Background()
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	root := t.TempDir()
	srcRel := "incoming/raw-clip-with-rare-code.mp4"
	srcAbs := filepath.Join(root, filepath.FromSlash(srcRel))
	if err := os.MkdirAll(filepath.Dir(srcAbs), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(srcAbs, []byte("synthetic"), 0o600); err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, storage.Library{
		Name: "Guard", Roots: []string{root}, Mode: storage.ModeOrganize, PathTemplate: "{Code}/{Code}.{Ext}",
	})
	if err != nil {
		t.Fatal(err)
	}
	mid := identity.NewLocalMediaID()
	if _, err := st.UpsertWork(ctx, storage.WorkMetadataUpdate{
		MediaID: mid, Namespace: identity.NamespaceLocal, Code: "", Title: "Friendly Title", Source: storage.SourceUser,
	}); err != nil {
		t.Fatal(err)
	}
	ed, err := st.AddEdition(ctx, identity.Edition{MediaID: mid, Label: "Original", CutKind: identity.CutStandard})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.AddMediaFile(ctx, identity.MediaFile{
		MediaID: mid, EditionID: ed.EditionID, LibraryID: lib.LibraryID,
		RootPath: root, RelPath: srcRel, SizeBytes: 9, Available: true,
	}); err != nil {
		t.Fatal(err)
	}

	plan, err := PlanLibrary(ctx, st, lib, "{Code}/{Code}.{Ext}")
	if err != nil || len(plan.Items) != 1 {
		t.Fatalf("PlanLibrary = %+v err=%v", plan, err)
	}
	it := plan.Items[0]
	if it.Status != "skipped_conflict" || it.Reason != ReasonMissingCode || it.DstRel != srcRel || plan.ConflictCount != 1 || plan.ReadyCount != 0 {
		t.Fatalf("expected skipped_conflict with ReasonMissingCode preserving path, got item=%+v plan=%+v", it, plan)
	}
	// ApplyPlan must never move or rename the skipped file.
	batch, err := ApplyPlan(ctx, st, plan, false)
	if err != nil || batch.MovedCount != 0 {
		t.Fatalf("ApplyPlan moved uncoded file: batch=%+v err=%v", batch, err)
	}
	if _, err := os.Stat(srcAbs); err != nil {
		t.Fatalf("original uncoded file disappeared: %v", err)
	}
}
