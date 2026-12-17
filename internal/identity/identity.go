// Package identity defines Momo MyGo's stable identifiers, catalog code
// normalization, and the separation between work, edition, media file, and
// external source identity.
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// MediaID is the stable 32-character lowercase hex identifier of a work.
// Notes: works with a recognized (namespace, normalized code) derive a
// deterministic MediaID so independent nodes merge the same work without a
// central coordinator; unmatched local works use a random local MediaID.
type MediaID string

// EditionID is the stable 32-character lowercase hex identifier of a specific
// cut or timeline of a work.
// Notes: two editions of the same MediaID never share playback progress blindly.
type EditionID string

// FileID is the stable 32-character lowercase hex identifier of a single media
// file on a node.
// Notes: remote nodes request files only by FileID, never by filesystem path.
type FileID string

// NodeID is the stable 32-character lowercase hex identifier of a Momo node.
type NodeID string

// LibraryID is the stable 32-character lowercase hex identifier of a library on
// a node.
type LibraryID string

// Canonical catalog namespaces.
const (
	NamespaceStandard   = "std"
	NamespaceFC2        = "fc2"
	NamespaceUncensored = "uncensored"
	NamespaceWestern    = "western"
	NamespaceLocal      = "local"
)

// CutKind values describe the timeline category of an Edition.
const (
	CutStandard     = "standard"
	CutDirectorsCut = "directors_cut"
	CutUncut        = "uncut"
	CutSegmented    = "segmented"
	CutOther        = "other"
)

// ParsedCode holds the normalized catalog code extracted from a filename, NFO,
// or user input.
type ParsedCode struct {
	Namespace string
	Code      string
	Raw       string
	Part      int
	Matched   bool
}

// Work represents the abstract media work shared across editions and nodes.
type Work struct {
	MediaID          MediaID
	Namespace        string
	Code             string
	RawCodes         []string
	Title            string
	TranslatedTitle  string
	StudioID         string
	PublisherID      string
	SeriesID         string
	ReleaseDate      string
	Synopsis         string
	CoverAsset       string
	ReviewState      string
	MetadataRevision int64
	UpdatedAt        time.Time
}

// Edition represents a distinct cut, duration, or segmented release of a Work.
type Edition struct {
	EditionID  EditionID
	MediaID    MediaID
	Label      string
	CutKind    string
	DurationMs int64
	PartCount  int
	CreatedAt  time.Time
}

// FileRole classifies how a MediaFile relates to its original source.
const (
	FileRoleOriginal      = "original"
	FileRoleAV1Derivative = "av1_derivative"
	FileRoleBackupCopy    = "backup_copy"
	FileRoleOfflineCache  = "offline_cache"
)

// MediaFile represents one concrete media file belonging to an Edition on a
// specific Node and Library.
// Notes: AV1 derivatives set DerivedFromFileID (and OriginFileID for legacy
// compatibility) while sharing MediaID and EditionID. Backup copies set
// OriginFileID and OriginNodeID to prevent ping-pong backup loops.
type MediaFile struct {
	FileID            FileID
	MediaID           MediaID
	EditionID         EditionID
	NodeID            NodeID
	LibraryID         LibraryID
	RootPath          string
	RelPath           string
	ContentHash       string
	SizeBytes         int64
	MtimeNs           int64
	DurationMs        int64
	VideoCodec        string
	AudioCodec        string
	Container         string
	Width             int
	Height            int
	OriginFileID      FileID
	OriginNodeID      NodeID
	DerivedFromFileID FileID
	FileRole          string
	PartNumber        int
	Available         bool
	UpdatedAt         time.Time
}

// ExternalIdentity records a verified mapping between an external system
// (Peach, Jellyfin, NFO, or metadata provider) and a Momo Work/Edition.
type ExternalIdentity struct {
	SourceType     string
	SourceInstance string
	ExternalID     string
	MediaID        MediaID
	EditionID      EditionID
	Confidence     float64
	EvidenceJSON   string
	ImportRevision int64
	UpdatedAt      time.Time
}

// ValidID reports whether s is a canonical 32-character lowercase hex ID.
// Inputs: s, an untrusted ID string from disk, API, or peer input.
// Returns: true only when s has length 32 and contains only '0'-'9' or 'a'-'f'.
func ValidID(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// newRandomID generates a random 128-bit lowercase hex identifier.
func newRandomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("identity: crypto/rand failed: %v", err))
	}
	return hex.EncodeToString(b[:])
}

// NewLocalMediaID returns a fresh random MediaID for a work without a catalog code.
func NewLocalMediaID() MediaID { return MediaID(newRandomID()) }

// NewEditionID returns a fresh random EditionID.
func NewEditionID() EditionID { return EditionID(newRandomID()) }

// NewFileID returns a fresh random FileID.
func NewFileID() FileID { return FileID(newRandomID()) }

// NewNodeID returns a fresh random NodeID.
func NewNodeID() NodeID { return NodeID(newRandomID()) }

// NewLibraryID returns a fresh random LibraryID.
func NewLibraryID() LibraryID { return LibraryID(newRandomID()) }

// MediaIDForCode derives the deterministic MediaID for a canonical namespace
// and normalized catalog code.
// Inputs: namespace (non-empty, not "local") and normalizedCode (non-empty).
// Returns: a 32-character lowercase hex MediaID or an error if inputs are invalid.
// Notes: independent nodes compute identical MediaIDs for the same work without
// a central server.
func MediaIDForCode(namespace, normalizedCode string) (MediaID, error) {
	ns := strings.TrimSpace(strings.ToLower(namespace))
	code := strings.TrimSpace(strings.ToUpper(normalizedCode))
	if ns == "" || ns == NamespaceLocal || code == "" {
		return "", errors.New("identity: deterministic MediaID requires a non-local namespace and non-empty code")
	}
	sum := sha256.Sum256([]byte("momo:work:v1:" + ns + ":" + code))
	return MediaID(hex.EncodeToString(sum[:16])), nil
}

// SameTimeline reports whether two editions are compatible for playback resume.
// Inputs: a and b, two Edition records.
// Returns: true if they share EditionID, or share MediaID with matching CutKind,
// PartCount, and known durations within 3 seconds.
// Notes: identical MediaID or catalog code alone never implies the same timeline.
func SameTimeline(a, b Edition) bool {
	if a.EditionID != "" && a.EditionID == b.EditionID {
		if a.MediaID != "" && b.MediaID != "" && a.MediaID != b.MediaID {
			return false
		}
		return true
	}
	if a.MediaID == "" || a.MediaID != b.MediaID {
		return false
	}
	if a.CutKind == "" || a.CutKind != b.CutKind {
		return false
	}
	pa, pb := a.PartCount, b.PartCount
	if pa <= 0 {
		pa = 1
	}
	if pb <= 0 {
		pb = 1
	}
	if pa != pb {
		return false
	}
	if a.DurationMs <= 0 || b.DurationMs <= 0 {
		return false
	}
	diff := a.DurationMs - b.DurationMs
	if diff < 0 {
		diff = -diff
	}
	return diff <= 3000
}

var (
	reBracketed = regexp.MustCompile(`[\[\(【（][^\]\)】）]*[\]\)】）]`)
	rePart      = regexp.MustCompile(`(?i)(?:[-_\s\.]|^)(?:cd|disc|part|pt)\s*0*([1-9]\d?)\b`)
	reFC2       = regexp.MustCompile(`(?i)\bFC2(?:[-_\s]*PPV)?[-_\s]+0*(\d{5,8})\b`)
	reHeyzo     = regexp.MustCompile(`(?i)\bHEYZO[-_\s]+(\d{3,5})\b`)
	reTokyoHot  = regexp.MustCompile(`(?i)\bTOKYO[-_\s]*HOT[-_\s]+([NK]\d{3,5})\b`)
	reDateCode  = regexp.MustCompile(`\b(\d{6})[-_](\d{2,4})\b`)
	reStdCode   = regexp.MustCompile(`(?i)\b([0-9]{0,3}[A-Z]{2,8})[-_\s]+0*(\d{2,5})\b`)
)

// ParseCode extracts and normalizes a catalog code from a raw string such as a
// filename, NFO tag, or search query.
// Inputs: raw, an unnormalized filename or code string.
// Returns: ParsedCode with canonical Namespace, uppercase Code, optional Part
// number, and Matched=true when a known catalog pattern was recognized.
// Notes: full-width ASCII characters are folded to half-width first. Unmatched
// inputs return NamespaceLocal with Matched=false.
func ParseCode(raw string) ParsedCode {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedCode{Namespace: NamespaceLocal, Raw: raw}
	}
	// Strip directory components and media file extension if present.
	base := filepath.Base(trimmed)
	if ext := filepath.Ext(base); isMediaExt(ext) {
		base = strings.TrimSuffix(base, ext)
	}
	folded := foldFullWidthASCII(base)

	part := 0
	if m := rePart.FindStringSubmatch(folded); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			part = n
		}
		folded = rePart.ReplaceAllString(folded, " ")
	}
	cleaned := strings.TrimSpace(reBracketed.ReplaceAllString(folded, " "))
	if cleaned == "" {
		cleaned = folded
	}

	if m := reFC2.FindStringSubmatch(cleaned); len(m) == 2 {
		return ParsedCode{
			Namespace: NamespaceFC2,
			Code:      "FC2-PPV-" + m[1],
			Raw:       raw,
			Part:      part,
			Matched:   true,
		}
	}
	if m := reHeyzo.FindStringSubmatch(cleaned); len(m) == 2 {
		return ParsedCode{
			Namespace: NamespaceUncensored,
			Code:      "HEYZO-" + m[1],
			Raw:       raw,
			Part:      part,
			Matched:   true,
		}
	}
	if m := reTokyoHot.FindStringSubmatch(cleaned); len(m) == 2 {
		return ParsedCode{
			Namespace: NamespaceUncensored,
			Code:      "TOKYOHOT-" + strings.ToUpper(m[1]),
			Raw:       raw,
			Part:      part,
			Matched:   true,
		}
	}
	if m := reDateCode.FindStringSubmatch(cleaned); len(m) == 3 {
		return ParsedCode{
			Namespace: NamespaceUncensored,
			Code:      m[1] + "-" + m[2],
			Raw:       raw,
			Part:      part,
			Matched:   true,
		}
	}
	if m := reStdCode.FindStringSubmatch(cleaned); len(m) == 3 {
		prefix := strings.ToUpper(m[1])
		num := padCodeDigits(m[2])
		return ParsedCode{
			Namespace: NamespaceStandard,
			Code:      prefix + "-" + num,
			Raw:       raw,
			Part:      part,
			Matched:   true,
		}
	}

	return ParsedCode{
		Namespace: NamespaceLocal,
		Raw:       raw,
		Part:      part,
		Matched:   false,
	}
}

// padCodeDigits preserves canonical 3-digit minimum padding for standard codes
// while keeping longer numeric IDs intact (e.g. "042" -> "042", "1000" -> "1000").
func padCodeDigits(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return "000"
	}
	for len(digits) < 3 {
		digits = "0" + digits
	}
	return digits
}

// foldFullWidthASCII converts full-width ASCII letters, digits, hyphen, and
// underscore to standard half-width ASCII.
func foldFullWidthASCII(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '！' && r <= '～':
			b.WriteRune(r - 0xFEE0)
		case r == '\u3000':
			b.WriteByte(' ')
		case r == '－' || r == '—' || r == '–':
			b.WriteByte('-')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// isMediaExt reports whether ext looks like a common video or sidecar extension.
func isMediaExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".mp4", ".mkv", ".avi", ".mov", ".wmv", ".webm", ".m4v", ".ts", ".m2ts", ".iso", ".nfo":
		return true
	default:
		return false
	}
}
