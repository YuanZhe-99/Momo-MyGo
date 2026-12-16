package resolver

import (
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

func TestResolveCandidatesRankingAndPolicies(t *testing.T) {
	mid, _ := identity.MediaIDForCode("standard", "MOMO-104")
	ed := identity.NewEditionID()
	nLocal, nFast, nHighQ, nOffline, nDenied := identity.NewNodeID(), identity.NewNodeID(), identity.NewNodeID(), identity.NewNodeID(), identity.NewNodeID()

	raw := []Candidate{
		{MediaID: mid, EditionID: ed, FileID: identity.NewFileID(), NodeID: nOffline, NodeName: "Offline-NAS", Online: false, AuthorizedPlay: true, Height: 2160, VideoCodec: "av1", Container: "mp4"},
		{MediaID: mid, EditionID: ed, FileID: identity.NewFileID(), NodeID: nDenied, NodeName: "Denied-PC", Online: true, AuthorizedPlay: false, Height: 2160, VideoCodec: "av1", Container: "mp4"},
		{MediaID: mid, EditionID: ed, FileID: identity.NewFileID(), NodeID: nFast, NodeName: "Fast-LAN", Online: true, AuthorizedPlay: true, Height: 1080, VideoCodec: "h264", Container: "mp4", RTTMs: 2},
		{MediaID: mid, EditionID: ed, FileID: identity.NewFileID(), NodeID: nHighQ, NodeName: "Studio-4K", Online: true, AuthorizedPlay: true, Height: 2160, VideoCodec: "av1", Container: "mp4", RTTMs: 25},
		{MediaID: mid, EditionID: ed, FileID: identity.NewFileID(), NodeID: nLocal, NodeName: "This PC", IsLocal: true, Online: true, AuthorizedPlay: true, Height: 1080, VideoCodec: "hevc", Container: "mp4"},
	}

	best := ResolveCandidates(raw, PolicyBestOverall, true)
	if len(best) != 3 {
		t.Fatalf("expected 3 eligible candidates (offline & denied excluded), got %d", len(best))
	}
	if !best[0].IsLocal {
		t.Fatalf("PolicyBestOverall should prefer local Direct Play first, got %s", best[0].NodeName)
	}

	// HighestQuality between remote-only candidates should pick Studio-4K over Fast-LAN.
	remoteOnly := raw[:4]
	hq := ResolveCandidates(remoteOnly, PolicyHighestQuality, true)
	if len(hq) != 2 || hq[0].NodeID != nHighQ {
		t.Fatalf("PolicyHighestQuality remote = %+v, want Studio-4K first", hq)
	}
}

func TestResolveFailoverTimelineSafety(t *testing.T) {
	mid, _ := identity.MediaIDForCode("standard", "SORA-042")
	edOrig := identity.Edition{MediaID: mid, EditionID: identity.NewEditionID(), CutKind: identity.CutStandard, DurationMs: 7200_000}
	edDC := identity.Edition{MediaID: mid, EditionID: identity.NewEditionID(), CutKind: identity.CutDirectorsCut, DurationMs: 8040_000}
	nFailed, nPeerSame, nPeerDC := identity.NewNodeID(), identity.NewNodeID(), identity.NewNodeID()

	// Case 1: Matching timeline peer available -> ResumeAllowed = true.
	dec1 := ResolveFailover([]Candidate{
		{MediaID: mid, EditionID: edOrig.EditionID, CutKind: edOrig.CutKind, DurationMs: 7200_000, NodeID: nFailed, Online: true, AuthorizedPlay: true},
		{MediaID: mid, EditionID: identity.NewEditionID(), CutKind: edOrig.CutKind, DurationMs: 7202_000, NodeID: nPeerSame, Online: true, AuthorizedPlay: true, Container: "mp4", VideoCodec: "h264"},
	}, nFailed, edOrig, PolicyBestOverall, false)
	if dec1.Candidate == nil || !dec1.ResumeAllowed {
		t.Fatalf("expected timeline-compatible failover with ResumeAllowed=true, got %+v", dec1)
	}

	// Case 2: Only Director's Cut (134m vs 120m) remains -> ResumeAllowed MUST be false!
	dec2 := ResolveFailover([]Candidate{
		{MediaID: mid, EditionID: edOrig.EditionID, CutKind: edOrig.CutKind, DurationMs: 7200_000, NodeID: nFailed, Online: true, AuthorizedPlay: true},
		{MediaID: mid, EditionID: edDC.EditionID, CutKind: edDC.CutKind, DurationMs: edDC.DurationMs, NodeID: nPeerDC, Online: true, AuthorizedPlay: true, Container: "mp4", VideoCodec: "h264"},
	}, nFailed, edOrig, PolicyBestOverall, false)
	if dec2.Candidate == nil || dec2.ResumeAllowed {
		t.Fatalf("mismatched cut failover MUST set ResumeAllowed=false, got %+v", dec2)
	}
}
