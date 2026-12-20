package testnfo

import (
	"errors"
	_ "github.com/YuanZhe-99/Momo-MyGo/internal/momo/avidentity"
	. "github.com/YuanZhe-99/MyGo-MediaCore/nfo"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
)

func TestParseKodiAndPeachNFO(t *testing.T) {
	t.Run("kodi nested set with bom and merged tags", func(t *testing.T) {
		xmlDoc := "\xEF\xBB\xBF" + `<?xml version="1.0" encoding="utf-8"?>
<movie>
  <title>Summer Harbor Walk</title>
  <originaltitle>夏の港散歩</originaltitle>
  <uniqueid type="code" default="true">MOMO-104</uniqueid>
  <studio>KAZE Studio</studio>
  <publisher>Harbor Label</publisher>
  <set><name>Seasonal Walks</name></set>
  <premiered>2026-07-15</premiered>
  <runtime>118 min</runtime>
  <plot>Quiet walk by the harbor.</plot>
  <genre>4K</genre>
  <genre>Outdoor</genre>
  <tag>outdoor</tag>
  <tag>Harbor</tag>
  <actor><name>Aoi Sato</name><role>Lead</role></actor>
  <actor><name>aoi sato</name></actor>
</movie>`
		m, err := Parse(strings.NewReader(xmlDoc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if m.Namespace != identity.NamespaceStandard || m.Code != "MOMO-104" {
			t.Fatalf("code = (%q, %q), want (std, MOMO-104)", m.Namespace, m.Code)
		}
		if m.Series != "Seasonal Walks" || m.Studio != "KAZE Studio" || m.Publisher != "Harbor Label" {
			t.Fatalf("unexpected entities: %+v", m)
		}
		if m.RuntimeMinutes != 118 {
			t.Fatalf("runtime = %d, want 118", m.RuntimeMinutes)
		}
		if len(m.Tags) != 3 || len(m.Performers) != 1 {
			t.Fatalf("dedup failed: tags=%v performers=%v", m.Tags, m.Performers)
		}
		if len(m.ConflictingCodes) != 0 {
			t.Fatalf("unexpected conflicts: %v", m.ConflictingCodes)
		}
	})

	t.Run("peach flat set and conflicting codes prefer num", func(t *testing.T) {
		xmlDoc := `<movie>
  <title>Conflict Sample</title>
  <uniqueid type="code">SORA-042</uniqueid>
  <num>KAZE-218</num>
  <set>Flat Series</set>
</movie>`
		m, err := Parse(strings.NewReader(xmlDoc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if m.Series != "Flat Series" {
			t.Fatalf("series = %q, want Flat Series", m.Series)
		}
		if m.Namespace != identity.NamespaceStandard || m.Code != "KAZE-218" || len(m.ConflictingCodes) != 2 {
			t.Fatalf("expected KAZE-218 with 2 conflicts, got ns=%q code=%q conflicts=%v", m.Namespace, m.Code, m.ConflictingCodes)
		}
	})

	t.Run("conflicting codes prefer default uniqueid when num absent", func(t *testing.T) {
		xmlDoc := `<movie>
  <uniqueid type="other">SORA-042</uniqueid>
  <uniqueid type="code" default="true">MOMO-104</uniqueid>
  <id>KAZE-218</id>
</movie>`
		m, err := Parse(strings.NewReader(xmlDoc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if m.Code != "MOMO-104" || len(m.ConflictingCodes) != 3 {
			t.Fatalf("expected MOMO-104 with 3 conflicts, got code=%q conflicts=%v", m.Code, m.ConflictingCodes)
		}
	})

	t.Run("conflicting codes without num or default stay empty", func(t *testing.T) {
		xmlDoc := `<movie>
  <uniqueid type="a">SORA-042</uniqueid>
  <id>KAZE-218</id>
</movie>`
		m, err := Parse(strings.NewReader(xmlDoc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if m.Code != "" || len(m.ConflictingCodes) != 2 {
			t.Fatalf("expected empty code with 2 conflicts, got code=%q conflicts=%v", m.Code, m.ConflictingCodes)
		}
	})

	t.Run("multiple conflicting default uniqueids stay empty", func(t *testing.T) {
		xmlDoc := `<movie>
  <uniqueid type="a" default="true">SORA-042</uniqueid>
  <uniqueid type="b" default="true">KAZE-218</uniqueid>
</movie>`
		m, err := Parse(strings.NewReader(xmlDoc))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if m.Code != "" || len(m.ConflictingCodes) != 2 {
			t.Fatalf("expected empty code with 2 conflicts, got code=%q conflicts=%v", m.Code, m.ConflictingCodes)
		}
	})
}

func TestWriteFileAtomicNoOverwriteAndCompanionDiscovery(t *testing.T) {
	root := t.TempDir()
	vid := filepath.Join(root, "MOMO-104.mp4")
	if err := os.WriteFile(vid, []byte("mp4"), 0o600); err != nil {
		t.Fatal(err)
	}
	nfoPath := filepath.Join(root, "MOMO-104.nfo")
	meta := Metadata{
		Code:       "MOMO-104",
		Title:      "Summer Harbor Walk",
		Studio:     "KAZE",
		Series:     "Walks",
		Performers: []Performer{{Name: "Aoi Sato"}},
		Tags:       []string{"4K", "Harbor"},
	}
	if err := WriteFileAtomic(nfoPath, meta, false); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	if err := WriteFileAtomic(nfoPath, meta, false); !errors.Is(err, os.ErrExist) {
		t.Fatalf("expected os.ErrExist when overwrite=false, got %v", err)
	}
	got, err := ReadFile(nfoPath)
	if err != nil || got.Code != "MOMO-104" || got.Title != "Summer Harbor Walk" || got.Series != "Walks" {
		t.Fatalf("roundtrip mismatch: %+v err=%v", got, err)
	}

	poster := filepath.Join(root, "MOMO-104-poster.png")
	if err := os.WriteFile(poster, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	if found := FindCompanionCover(vid, root); found != poster {
		t.Fatalf("FindCompanionCover = %q, want %q", found, poster)
	}
	if found := FindCompanionNFO(vid, root); found != nfoPath {
		t.Fatalf("FindCompanionNFO = %q, want %q", found, nfoPath)
	}

	// .webp companion cover is discovered when jpg/png are absent.
	vidWebp := filepath.Join(root, "SORA-042.mp4")
	if err := os.WriteFile(vidWebp, []byte("mp4"), 0o600); err != nil {
		t.Fatal(err)
	}
	posterWebp := filepath.Join(root, "SORA-042-poster.webp")
	if err := os.WriteFile(posterWebp, []byte("webp"), 0o600); err != nil {
		t.Fatal(err)
	}
	if found := FindCompanionCover(vidWebp, root); found != posterWebp {
		t.Fatalf("FindCompanionCover webp = %q, want %q", found, posterWebp)
	}
}
