package testscanner

import (
	"bytes"
	"context"
	"encoding/binary"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/scanner"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/storage"
)

func syntheticMP4(fourcc string, width, height, durSec uint32, salt byte) []byte {
	box := func(typ string, payload []byte) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.BigEndian, uint32(8+len(payload)))
		b.WriteString(typ)
		b.Write(payload)
		return b.Bytes()
	}
	ftyp := box("ftyp", []byte{'i', 's', 'o', 'm', 0, 0, 2, salt})
	mvhdPayload := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhdPayload[12:16], 1000)
	binary.BigEndian.PutUint32(mvhdPayload[16:20], durSec*1000)
	tkhdPayload := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhdPayload[76:80], width<<16)
	binary.BigEndian.PutUint32(tkhdPayload[80:84], height<<16)
	entry := box(fourcc, make([]byte, 8))
	var stsdPayload bytes.Buffer
	stsdPayload.Write([]byte{0, 0, 0, 0})
	_ = binary.Write(&stsdPayload, binary.BigEndian, uint32(1))
	stsdPayload.Write(entry)
	trak := box("trak", append(box("tkhd", tkhdPayload), box("mdia", box("minf", box("stbl", box("stsd", stsdPayload.Bytes()))))...))
	moov := box("moov", append(box("mvhd", mvhdPayload), trak...))
	return append(ftyp, moov...)
}

func syntheticPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			img.Set(x, y, color.RGBA{R: 226, G: 70, B: 109, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestScanNFOCoverMultiEditionRelinkAndOfflineRoot(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 14, 0, 0, 0, time.UTC)
	st, err := storage.Open(ctx, t.TempDir(), identity.NewNodeID(), func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	root := filepath.Join(t.TempDir(), "drive-a")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "Drive A", Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}

	// Work 1: MOMO-104 with NFO + companion PNG cover.
	momoPath := filepath.Join(root, "MOMO-104.mp4")
	if err := os.WriteFile(momoPath, syntheticMP4("av01", 3840, 2160, 7080, 1), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "MOMO-104.nfo"), []byte(`<movie>
  <title>Summer Harbor Walk</title>
  <uniqueid type="code">MOMO-104</uniqueid>
  <studio>KAZE Studio</studio>
  <set><name>Seasonal</name></set>
  <actor><name>Aoi Sato</name></actor>
  <tag>Harbor</tag>
</movie>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "MOMO-104-poster.png"), syntheticPNG(t), 0o600); err != nil {
		t.Fatal(err)
	}

	// Work 2: SORA-042 with TWO distinct durations (7200s vs 8040s) -> 2 Editions.
	if err := os.WriteFile(filepath.Join(root, "SORA-042-std.mp4"), syntheticMP4("avc1", 1920, 1080, 7200, 2), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "SORA-042-dc.mp4"), syntheticMP4("hvc1", 3840, 2160, 8040, 3), 0o600); err != nil {
		t.Fatal(err)
	}

	rep, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatalf("ScanLibrary: %v", err)
	}
	if rep.ScannedFiles != 3 || rep.AddedWorks != 2 {
		t.Fatalf("ScanReport = %+v, want scanned=3 added=2", rep)
	}

	// Verify MOMO-104 metadata, cover asset, and entities.
	midMomo, _ := identity.MediaIDForCode(identity.NamespaceStandard, "MOMO-104")
	wMomo, err := st.GetWork(ctx, midMomo)
	if err != nil || wMomo.Title != "Summer Harbor Walk" || wMomo.CoverAsset == "" {
		t.Fatalf("wMomo = %+v err=%v", wMomo, err)
	}
	relMomo, err := st.GetWorkRelations(ctx, midMomo)
	if err != nil || relMomo.StudioName != "KAZE Studio" || len(relMomo.Performers) != 1 || len(relMomo.Tags) != 1 {
		t.Fatalf("relMomo = %+v err=%v", relMomo, err)
	}

	// Verify SORA-042 has 2 distinct editions.
	midSora, _ := identity.MediaIDForCode(identity.NamespaceStandard, "SORA-042")
	eds, err := st.ListEditions(ctx, midSora)
	if err != nil || len(eds) != 2 {
		t.Fatalf("SORA-042 editions = %d (err=%v), want 2", len(eds), err)
	}

	// Record progress on MOMO-104's edition, then move the file and rescan -> must relink!
	momoFiles, _ := st.ListMediaFiles(ctx, midMomo)
	origFileID := momoFiles[0].FileID
	origEdID := momoFiles[0].EditionID
	if _, err := st.RecordEditionProgress(ctx, midMomo, origEdID, 1500_000, 7080_000, false); err != nil {
		t.Fatal(err)
	}
	subDir := filepath.Join(root, "Moved")
	_ = os.MkdirAll(subDir, 0o755)
	if err := os.Rename(momoPath, filepath.Join(subDir, "MOMO-104.mp4")); err != nil {
		t.Fatal(err)
	}
	rep2, err := ScanLibrary(ctx, st, lib)
	if err != nil {
		t.Fatal(err)
	}
	if rep2.RelinkedFiles != 1 {
		t.Fatalf("expected 1 relinked file after move, got %+v", rep2)
	}
	afterFiles, _ := st.ListMediaFiles(ctx, midMomo)
	if len(afterFiles) != 1 || afterFiles[0].FileID != origFileID || afterFiles[0].RelPath != "Moved/MOMO-104.mp4" {
		t.Fatalf("relinked file mismatch: %+v", afterFiles)
	}
	prog, _ := st.GetEditionProgress(ctx, origEdID)
	if prog.PositionMs != 1500_000 {
		t.Fatalf("progress lost after relink: %+v", prog)
	}

	// Simulate disconnected external drive: rename root away -> works retained as offline.
	offlineBackup := root + "-unplugged"
	if err := os.Rename(root, offlineBackup); err != nil {
		t.Fatal(err)
	}
	repOff, err := ScanLibrary(ctx, st, lib)
	if err != nil || repOff.OfflineRoots != 1 {
		t.Fatalf("offline scan = %+v err=%v", repOff, err)
	}
	catPage, _ := st.QueryGlobalCatalog(ctx, storage.CatalogQuery{Scope: "all"})
	if catPage.Total != 2 || catPage.Items[0].LocalAvailable {
		t.Fatalf("offline drive should retain 2 works with LocalAvailable=false, got %+v", catPage)
	}

	// Reconnect drive and rescan -> works become available again.
	if err := os.Rename(offlineBackup, root); err != nil {
		t.Fatal(err)
	}
	if _, err := ScanLibrary(ctx, st, lib); err != nil {
		t.Fatal(err)
	}
	catPage, _ = st.QueryGlobalCatalog(ctx, storage.CatalogQuery{Scope: "local"})
	if catPage.Total != 2 {
		t.Fatalf("reconnected drive should restore 2 local available works, got %+v", catPage)
	}
}
