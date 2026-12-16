package probe

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

// buildSyntheticMP4 creates a valid minimal ISO BMFF container with ftyp, moov,
// mvhd (duration), tkhd (width/height), and stsd (video fourcc).
func buildSyntheticMP4(fourcc string, width, height uint32, durationSec uint32) []byte {
	box := func(typ string, payload []byte) []byte {
		var b bytes.Buffer
		_ = binary.Write(&b, binary.BigEndian, uint32(8+len(payload)))
		b.WriteString(typ)
		b.Write(payload)
		return b.Bytes()
	}

	ftyp := box("ftyp", []byte("isom\x00\x00\x02\x00isom"))

	mvhdPayload := make([]byte, 100)
	binary.BigEndian.PutUint32(mvhdPayload[12:16], 1000)
	binary.BigEndian.PutUint32(mvhdPayload[16:20], durationSec*1000)
	mvhd := box("mvhd", mvhdPayload)

	tkhdPayload := make([]byte, 84)
	binary.BigEndian.PutUint32(tkhdPayload[76:80], width<<16)
	binary.BigEndian.PutUint32(tkhdPayload[80:84], height<<16)
	tkhd := box("tkhd", tkhdPayload)

	entry := box(fourcc, make([]byte, 8))
	var stsdPayload bytes.Buffer
	stsdPayload.Write([]byte{0, 0, 0, 0})
	_ = binary.Write(&stsdPayload, binary.BigEndian, uint32(1))
	stsdPayload.Write(entry)
	stsd := box("stsd", stsdPayload.Bytes())
	stbl := box("stbl", stsd)
	minf := box("minf", stbl)
	mdia := box("mdia", minf)
	trak := box("trak", append(tkhd, mdia...))
	moov := box("moov", append(mvhd, trak...))

	return append(ftyp, moov...)
}

func TestAnalyzeSyntheticMP4AndCorruptSafety(t *testing.T) {
	dir := t.TempDir()
	mp4Path := filepath.Join(dir, "MOMO-104.mp4")
	if err := os.WriteFile(mp4Path, buildSyntheticMP4("av01", 3840, 2160, 7200), 0o600); err != nil {
		t.Fatal(err)
	}

	info, err := Analyze(context.Background(), mp4Path, true)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if info.Container != "mp4" || info.VideoCodec != "av1" || info.Width != 3840 || info.Height != 2160 || info.DurationMs != 7200_000 {
		t.Fatalf("unexpected MP4 info: %+v", info)
	}
	if len(info.ContentHash) != 64 {
		t.Fatalf("expected 64-hex SHA-256 content hash, got %q", info.ContentHash)
	}

	// Corrupt box length must never panic or OOM.
	corruptPath := filepath.Join(dir, "corrupt.mp4")
	if err := os.WriteFile(corruptPath, []byte{0, 0, 0, 12, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0xFF, 0xFF, 0xFF, 0xFF, 'm', 'o', 'o', 'v'}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Analyze(context.Background(), corruptPath, true); err != nil {
		t.Fatalf("corrupt MP4 should not error fatally: %v", err)
	}
}
