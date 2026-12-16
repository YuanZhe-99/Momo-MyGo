// Package resolver ranks local and authorized remote playback sources by
// availability, quality, network latency, and user policy, and performs
// timeline-safe failover when a remote node disconnects mid-playback.
package resolver

import (
	"sort"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// Routing policies matching PLAN.md §8.
const (
	PolicyBestOverall    = "best"
	PolicyFastestStart   = "fastest"
	PolicyHighestQuality = "quality"
)

// Playback delivery modes.
const (
	ModeDirectPlay    = "direct_play"
	ModeDirectStream  = "direct_stream"
	ModeLiveTranscode = "live_transcode"
)

// Candidate describes one playable local or remote media file option.
type Candidate struct {
	SourceID       string             `json:"sourceId"`
	MediaID        identity.MediaID   `json:"mediaId"`
	EditionID      identity.EditionID `json:"editionId"`
	EditionLabel   string             `json:"editionLabel"`
	CutKind        string             `json:"cutKind"`
	FileID         identity.FileID    `json:"fileId"`
	NodeID         identity.NodeID    `json:"nodeId"`
	NodeName       string             `json:"nodeName"`
	IsLocal        bool               `json:"isLocal"`
	Online         bool               `json:"online"`
	AuthorizedPlay bool               `json:"authorizedPlay"`
	Mode           string             `json:"mode"`
	VideoCodec     string             `json:"videoCodec"`
	AudioCodec     string             `json:"audioCodec"`
	Container      string             `json:"container"`
	Width          int                `json:"width"`
	Height         int                `json:"height"`
	DurationMs     int64              `json:"durationMs"`
	RTTMs          int                `json:"rttMs"`
	Score          int                `json:"score"`
}

// FailoverDecision reports the chosen fallback candidate after an active
// source disconnects, and whether playback may auto-resume at the current
// timestamp without crossing onto an incompatible edition timeline.
type FailoverDecision struct {
	Candidate     *Candidate `json:"candidate,omitempty"`
	ResumeAllowed bool       `json:"resumeAllowed"`
	Reason        string     `json:"reason"`
}

// ResolveCandidates filters out offline or unauthorized candidates, assigns
// delivery modes (Direct Play -> Direct Stream -> Live Transcode), and sorts
// candidates from highest to lowest score according to policy.
func ResolveCandidates(raw []Candidate, policy string, canTranscode bool) []Candidate {
	if policy == "" {
		policy = PolicyBestOverall
	}
	var out []Candidate
	for _, c := range raw {
		if !c.Online || (!c.IsLocal && !c.AuthorizedPlay) {
			continue
		}
		if c.Mode == "" {
			c.Mode = selectDeliveryMode(c.Container, c.VideoCodec, canTranscode)
		}
		if c.Mode == ModeLiveTranscode && !canTranscode {
			continue
		}
		c.Score = scoreCandidate(c, policy)
		if c.SourceID == "" {
			c.SourceID = string(c.NodeID) + ":" + string(c.FileID) + ":" + c.Mode
		}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].IsLocal != out[j].IsLocal {
			return out[i].IsLocal
		}
		if out[i].RTTMs != out[j].RTTMs {
			return out[i].RTTMs < out[j].RTTMs
		}
		return out[i].Height > out[j].Height
	})
	return out
}

// ResolveFailover picks the best surviving candidate after failedNodeID drops,
// permitting automatic timestamp resume ONLY if the fallback belongs to the
// same EditionID or passes identity.SameTimeline.
func ResolveFailover(candidates []Candidate, failedNodeID identity.NodeID, activeEdition identity.Edition, policy string, canTranscode bool) FailoverDecision {
	var remaining []Candidate
	for _, c := range candidates {
		if c.NodeID == failedNodeID {
			continue
		}
		remaining = append(remaining, c)
	}
	ranked := ResolveCandidates(remaining, policy, canTranscode)
	if len(ranked) == 0 {
		return FailoverDecision{Reason: "no online authorized fallback source available"}
	}

	// Prefer a timeline-compatible fallback first.
	for i := range ranked {
		c := ranked[i]
		if isTimelineCompatible(activeEdition, c) {
			cp := c
			return FailoverDecision{
				Candidate:     &cp,
				ResumeAllowed: true,
				Reason:        "switched to timeline-compatible source",
			}
		}
	}

	// Only a different cut exists: allow switching but NEVER auto-resume blindly!
	cp := ranked[0]
	return FailoverDecision{
		Candidate:     &cp,
		ResumeAllowed: false,
		Reason:        "fallback edition has a different timeline; starting from its own bookmark",
	}
}

func isTimelineCompatible(active identity.Edition, cand Candidate) bool {
	if active.EditionID != "" && cand.EditionID == active.EditionID {
		return true
	}
	candEd := identity.Edition{
		MediaID:    cand.MediaID,
		EditionID:  cand.EditionID,
		CutKind:    cand.CutKind,
		DurationMs: cand.DurationMs,
	}
	return identity.SameTimeline(active, candEd)
}

func selectDeliveryMode(container, codec string, canTranscode bool) string {
	c := strings.ToLower(strings.TrimSpace(container))
	v := strings.ToLower(strings.TrimSpace(codec))
	nativeContainer := c == "" || c == "mp4" || c == "m4v" || c == "mov" || c == "webm"
	nativeCodec := v == "" || v == "h264" || v == "avc1" || v == "hevc" || v == "h265" || v == "av1" || v == "av01" || v == "vp9"
	if nativeContainer && nativeCodec {
		return ModeDirectPlay
	}
	if !nativeContainer && nativeCodec && canTranscode {
		return ModeDirectStream
	}
	if canTranscode {
		return ModeLiveTranscode
	}
	return ModeDirectPlay
}

func scoreCandidate(c Candidate, policy string) int {
	score := 0
	if c.IsLocal {
		score += 400
	} else {
		// Remote penalty scaled by RTT (capped at 200).
		pen := c.RTTMs / 2
		if pen > 200 {
			pen = 200
		}
		score += 250 - pen
	}

	switch c.Mode {
	case ModeDirectPlay:
		score += 150
	case ModeDirectStream:
		score += 90
	case ModeLiveTranscode:
		score += 30
	}

	qualityPts := resolutionPoints(c.Height) + codecPoints(c.VideoCodec)
	switch policy {
	case PolicyHighestQuality:
		score += qualityPts * 3
	case PolicyFastestStart:
		if c.IsLocal {
			score += 200
		}
		if c.Mode == ModeDirectPlay {
			score += 150
		}
		score += qualityPts / 2
	default:
		score += qualityPts
	}
	return score
}

func resolutionPoints(height int) int {
	switch {
	case height >= 2160:
		return 120
	case height >= 1440:
		return 95
	case height >= 1080:
		return 80
	case height >= 720:
		return 50
	default:
		return 20
	}
}

func codecPoints(codec string) int {
	switch strings.ToLower(strings.TrimSpace(codec)) {
	case "av1", "av01":
		return 30
	case "hevc", "h265", "hvc1":
		return 24
	case "h264", "avc1":
		return 18
	default:
		return 10
	}
}
