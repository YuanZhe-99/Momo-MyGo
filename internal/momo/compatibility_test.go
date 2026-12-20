package momo

import (
	"encoding/json"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
	"github.com/YuanZhe-99/MyGo-MediaCore/core"
	"github.com/YuanZhe-99/MyGo-MediaCore/domain"
	"github.com/YuanZhe-99/MyGo-MediaCore/identity"
	"github.com/YuanZhe-99/MyGo-MediaCore/peer"
	"github.com/YuanZhe-99/MyGo-MediaCore/peersync"
	"github.com/YuanZhe-99/MyGo-MediaCore/platform"
	"github.com/YuanZhe-99/MyGo-MediaCore/safefs"
)

// TestLegacyIdentityVectors checks independently calculated v0.1.13 identifiers and host names.
func TestLegacyIdentityVectors(t *testing.T) {
	for _, tc := range []struct {
		ns, code string
		want     identity.MediaID
	}{
		{" std ", "demo-001", "33ba297ef0c30382f91054a6ae1dc273"},
		{"FC2", "FC2-PPV-123456", "69c78fa5a93791fe971c56fc41cd73fd"},
		{"western", "DEMO-001", "3fbdb03ac77dd1fa658fefadffae9ac0"},
	} {
		if got, err := identity.MediaIDForCode(tc.ns, tc.code); err != nil || got != tc.want {
			t.Fatalf("legacy %s/%s = %s, %v", tc.ns, tc.code, got, err)
		}
	}
	if safefs.HashRootPath("legacy/root") != "66abece838e88dd2bee93fb7c62bff4ea104226ae6a09070cd0d1b347f3fe37a" || safefs.RootMarkerFilename() != ".momo-root-id" {
		t.Fatal("root identity changed")
	}
	d := domain.Current()
	if peer.HeaderDisplayName() != "X-Momo-Display-Name" || d.PairPrefix != "momo-pair-v1:" || d.BundleMagic != "MOMOENC1" || d.Version != version.Version || d.DataName != "Momo-MyGo" || platform.NewSecretStore("").Service() != "com.yuanzhe.momomygo" {
		t.Fatal("host protocol or installation identity changed")
	}
}

// TestHostTierThreeMarkers exercises the application's filename policy through the public matcher.
func TestHostTierThreeMarkers(t *testing.T) {
	first := peersync.ManifestItem{MediaID: "33ba297ef0c30382f91054a6ae1dc273", EditionID: "first", SyncFileID: "a", Namespace: "std", Code: "DEMO-001", SizeBytes: 1000, FastHash: "a", RelPath: "DEMO-001.mkv", DurationMs: 7200000, VideoCodec: "h264"}
	for _, tc := range []struct {
		path    string
		matches int
	}{{"DEMO-001-UC.mkv", 0}, {"DEMO-001-C.mp4", 1}} {
		other := first
		other.RelPath = tc.path
		other.SyncFileID = "b"
		other.EditionID = "second"
		other.FastHash = "b"
		other.VideoCodec = "av1"
		other.DurationMs += 8000
		result, err := peersync.MatchManifests(t.Context(), []peersync.ManifestItem{first}, []peersync.ManifestItem{other}, nil, nil)
		if err != nil || len(result.Tier3) != tc.matches {
			t.Fatalf("%s: matched %d: %v", tc.path, len(result.Tier3), err)
		}
	}
}

// TestLegacyDuplicateJSON preserves edition classification on the v1 duplicate review API.
func TestLegacyDuplicateJSON(t *testing.T) {
	var item core.DuplicateFile
	if err := json.Unmarshal([]byte(`{"fileName":"sample.mp4","cutProfile":{"Censor":"legacy","Cut":"uncut","Projection":"flat"}}`), &item); err != nil {
		t.Fatal(err)
	}
	if item.TimelineProfile.Variant != "legacy" || item.FileName != "sample.mp4" {
		t.Error("lost profile when reading duplicate")
	}
	data, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		Profile  struct{ Censor, Cut, Projection string } `json:"cutProfile"`
		FileName string                                   `json:"fileName"`
	}
	if err = json.Unmarshal(data, &wire); err != nil || wire.Profile.Censor != "legacy" || wire.Profile.Cut != "uncut" || wire.Profile.Projection != "flat" || wire.FileName != "sample.mp4" {
		t.Fatalf("incompatible duplicate response %s: %v", data, err)
	}
}
