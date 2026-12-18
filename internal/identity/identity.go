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
	"unicode"
	"unicode/utf8"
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
	FileID                FileID
	MediaID               MediaID
	EditionID             EditionID
	NodeID                NodeID
	LibraryID             LibraryID
	RootPath              string
	RelPath               string
	ContentHash           string
	SizeBytes             int64
	MtimeNs               int64
	DurationMs            int64
	VideoCodec            string
	AudioCodec            string
	Container             string
	Width                 int
	Height                int
	OriginFileID          FileID
	OriginNodeID          NodeID
	DerivedFromFileID     FileID
	DerivedFromSHA256     string
	DerivedFromSyncFileID FileID
	FileRole              string
	PartNumber            int
	Available             bool
	UpdatedAt             time.Time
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

// TimelineToleranceMs returns the allowed duration difference in milliseconds
// when comparing two encodes of the same timeline: clamp(min(aMs, bMs)/200,
// 5000, 30000) (0.5% of the shorter duration, clamped to [5s, 30s]).
func TimelineToleranceMs(aMs, bMs int64) int64 {
	shorter := aMs
	if bMs < shorter {
		shorter = bMs
	}
	tol := shorter / 200
	if tol < 5000 {
		return 5000
	}
	if tol > 30000 {
		return 30000
	}
	return tol
}

// CutProfile captures normalized cut, censorship, and projection markers
// parsed from a filename or edition label so distinct cuts are never merged
// as mere re-encodes of the same timeline.
type CutProfile struct {
	Censor     string
	Cut        string
	Projection string
}

// ReleaseTraits captures supplementary non-timeline release markers parsed from
// a filename, folder name, or edition label (such as an uncensored leak release
// or embedded Chinese subtitles) for edition labeling and UI badges without
// altering CutProfile timeline equality.
type ReleaseTraits struct {
	UncensoredLeak bool
	ChineseSub     bool
}

// FileIdentity carries the normalized identity fields used by SameReencode to
// decide whether two media files represent different encodes of the same cut.
type FileIdentity struct {
	MediaID    MediaID
	Namespace  string
	Code       string
	FileName   string
	CutKind    string
	PartNumber int
	PartCount  int
	DurationMs int64
}

// FormatPartTag formats a positive multi-part index as a canonical lowercase
// part suffix tag (e.g. 1 -> "cd1", 2 -> "cd2"), or "" when part <= 0.
func FormatPartTag(part int) string {
	if part <= 0 {
		return ""
	}
	return fmt.Sprintf("cd%d", part)
}

// SameTimeline reports whether two editions are compatible for playback resume.
// Inputs: a and b, two Edition records.
// Returns: true if they share EditionID, or share MediaID with matching CutKind,
// PartCount, compatible ExtractCutProfile on Label (when both labels are
// non-empty), and known durations within TimelineToleranceMs.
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
	if a.Label != "" && b.Label != "" && ExtractCutProfile(a.Label) != ExtractCutProfile(b.Label) {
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
	return diff <= TimelineToleranceMs(a.DurationMs, b.DurationMs)
}

// SameReencode reports whether a and b represent different encodings of the
// same cut and part slot (e.g. H.264 vs AV1, MP4 vs MKV, minor duration jitter).
// Returns: true only when both durations are positive and within
// TimelineToleranceMs, PartNumber and normalized PartCount match, CutKind does
// not conflict, ExtractCutProfile(FileName) matches strictly, and both sides
// share either the same non-local MediaID or the same non-empty normalized
// local stem.
func SameReencode(a, b FileIdentity) bool {
	if a.DurationMs <= 0 || b.DurationMs <= 0 {
		return false
	}
	if a.PartNumber != b.PartNumber {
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
	if a.CutKind != "" && b.CutKind != "" && a.CutKind != b.CutKind {
		return false
	}
	if ExtractCutProfile(a.FileName) != ExtractCutProfile(b.FileName) {
		return false
	}
	if a.Namespace == NamespaceLocal && b.Namespace == NamespaceLocal {
		stem := NormalizeLocalStem(a.FileName)
		if stem == "" || stem != NormalizeLocalStem(b.FileName) {
			return false
		}
	} else if a.Namespace != NamespaceLocal && b.Namespace != NamespaceLocal {
		if a.MediaID == "" || a.MediaID != b.MediaID {
			return false
		}
	} else {
		return false
	}
	diff := a.DurationMs - b.DurationMs
	if diff < 0 {
		diff = -diff
	}
	return diff <= TimelineToleranceMs(a.DurationMs, b.DurationMs)
}

// ExtractCutProfile extracts normalized Censor, Cut, and Projection markers
// from a filename or edition label, including tokens inside brackets.
// Notes: strips the video extension and any matched catalog code span first so
// codes such as VR-001, DC-001, SP-042, or ABC-360 never trigger false markers.
// Attached or standalone C/CH/CHS/CHT/SUB/中文字幕 denotes Chinese subtitles
// and intentionally leaves Censor empty.
func ExtractCutProfile(nameOrLabel string) CutProfile {
	s := strings.TrimSpace(nameOrLabel)
	if s == "" {
		return CutProfile{}
	}
	if isMediaExt(filepath.Ext(s)) {
		s = baseNameAnySlash(s)
		s = strings.TrimSuffix(s, filepath.Ext(s))
	} else if strings.ContainsAny(s, `/\`) && !strings.Contains(s, " / ") {
		s = baseNameAnySlash(s)
	}
	folded := foldFullWidthASCII(s)

	var attachedSuffix string
	if span, ok := findCatalogCodeInFolded(folded); ok {
		attachedSuffix = normalizeAttachedSuffix(span.suffix)
		folded = maskRange(folded, span.start, span.end)
	}
	lower := strings.ToLower(folded)

	var attachedCensor, attachedCut, attachedProj string
	switch attachedSuffix {
	case "U", "UC", "CU", "UNCENSORED", "UNCEN", "LEAK", "LEAKED", "UNCENSOREDLEAK", "UNCENSOREDLEAKED":
		attachedCensor = "uncensored"
	case "DECENSORED", "DECEN":
		attachedCensor = "decensored"
	case "RM":
		attachedCensor = "reduced_mosaic"
	case "UNCUT":
		attachedCut = "uncut"
	case "VR":
		attachedProj = "vr"
	}

	var p CutProfile
	switch {
	case attachedCensor == "uncensored" ||
		hasBoundedRegex(reCutUncensored, lower) ||
		strings.Contains(folded, "無修正") ||
		strings.Contains(folded, "无修正") ||
		strings.Contains(folded, "无码") ||
		strings.Contains(folded, "無碼") ||
		strings.Contains(folded, "流出") ||
		strings.Contains(folded, "無修") ||
		strings.Contains(folded, "无修") ||
		strings.Contains(folded, "破解") ||
		strings.Contains(folded, "破坏") ||
		strings.Contains(folded, "破壞") ||
		strings.Contains(folded, "破壊") ||
		strings.Contains(folded, "去码") ||
		strings.Contains(folded, "去碼") ||
		strings.Contains(folded, "歩兵") ||
		strings.Contains(folded, "步兵"):
		p.Censor = "uncensored"
	case attachedCensor == "decensored" || hasBoundedRegex(reCutDecensored, lower):
		p.Censor = "decensored"
	case attachedCensor == "reduced_mosaic" || hasBoundedRegex(reCutReducedMosaic, lower):
		p.Censor = "reduced_mosaic"
	case hasBoundedRegex(reCutCensored, lower) ||
		strings.Contains(folded, "有码") ||
		strings.Contains(folded, "有碼") ||
		strings.Contains(folded, "有修正") ||
		strings.Contains(folded, "骑兵") ||
		strings.Contains(folded, "騎兵"):
		p.Censor = "censored"
	}

	switch {
	case hasBoundedRegex(reCutDirectors, lower):
		p.Cut = "directors_cut"
	case hasBoundedRegex(reCutExtended, lower):
		p.Cut = "extended"
	case hasBoundedRegex(reCutTheatrical, lower):
		p.Cut = "theatrical"
	case attachedCut == "uncut" || hasBoundedRegex(reCutUncut, lower):
		p.Cut = "uncut"
	case hasBoundedRegex(reCutSpecial, lower):
		p.Cut = "special"
	case hasBoundedRegex(reCutSample, lower):
		p.Cut = "sample"
	}

	switch {
	case attachedProj == "vr" || hasBoundedRegex(reProjVR, lower):
		p.Projection = "vr"
	case hasBoundedRegex(reProj3D, lower):
		p.Projection = "3d"
	}
	return p
}

// ExtractReleaseTraits extracts supplementary release traits (uncensored leak
// and Chinese subtitles) from a filename, folder name, or edition label after
// masking any matched catalog code so prefixes such as C-1234 never false-trigger.
// Inputs: nameOrLabel, a raw path, filename, folder name, or edition label.
// Returns: ReleaseTraits with boolean flags set when matching tokens appear.
func ExtractReleaseTraits(nameOrLabel string) ReleaseTraits {
	s := strings.TrimSpace(nameOrLabel)
	if s == "" {
		return ReleaseTraits{}
	}
	if isMediaExt(filepath.Ext(s)) {
		s = baseNameAnySlash(s)
		s = strings.TrimSuffix(s, filepath.Ext(s))
	} else if strings.ContainsAny(s, `/\`) && !strings.Contains(s, " / ") {
		s = baseNameAnySlash(s)
	}
	folded := foldFullWidthASCII(s)
	var attachedSuffix string
	if span, ok := findCatalogCodeInFolded(folded); ok {
		attachedSuffix = normalizeAttachedSuffix(span.suffix)
		folded = maskRange(folded, span.start, span.end)
	}
	lower := strings.ToLower(folded)
	var tr ReleaseTraits
	switch attachedSuffix {
	case "LEAK", "LEAKED", "UNCENSOREDLEAK", "UNCENSOREDLEAKED":
		tr.UncensoredLeak = true
	case "C", "CH", "CHS", "CHT", "CN", "CS", "UC", "CU":
		tr.ChineseSub = true
	}
	if !tr.UncensoredLeak && (hasBoundedRegex(reTraitLeak, lower) ||
		strings.Contains(folded, "流出") ||
		strings.Contains(folded, "洩漏") ||
		strings.Contains(folded, "泄漏")) {
		tr.UncensoredLeak = true
	}
	if !tr.ChineseSub && (hasBoundedRegex(reTraitChineseSub, lower) ||
		strings.Contains(folded, "中文字幕") ||
		strings.Contains(folded, "中字") ||
		strings.Contains(folded, "中文") ||
		strings.Contains(folded, "繁中") ||
		strings.Contains(folded, "简中") ||
		strings.Contains(folded, "簡中") ||
		strings.Contains(folded, "中英") ||
		strings.Contains(folded, "国语") ||
		strings.Contains(folded, "國語")) {
		tr.ChineseSub = true
	}
	return tr
}

func normalizeAttachedSuffix(raw string) string {
	if raw == "" {
		return ""
	}
	var b strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			if c >= 'a' && c <= 'z' {
				c -= 'a' - 'A'
			}
			b.WriteByte(c)
		}
	}
	return b.String()
}

// CutKindForProfile maps a CutProfile to its canonical Edition CutKind constant.
func CutKindForProfile(p CutProfile) string {
	switch {
	case p.Cut == "directors_cut":
		return CutDirectorsCut
	case p.Cut == "uncut" || p.Censor == "uncensored" || p.Censor == "decensored" || p.Cut == "extended":
		return CutUncut
	case p.Projection == "vr" || p.Projection == "3d" || p.Cut == "sample":
		return CutOther
	default:
		return CutStandard
	}
}

// NormalizeLocalStem produces a conservative normalized stem for codeless
// NamespaceLocal filenames by stripping bracketed tags and delimited encoding,
// resolution, audio, source, subtitle, and container tokens while preserving
// Unicode/CJK words.
// Returns: the collapsed lowercase stem, or "" when fewer than 3 runes remain
// or the result is a generic filename (e.g. "video", "sample", "untitled").
func NormalizeLocalStem(fileName string) string {
	s := strings.TrimSpace(fileName)
	if s == "" {
		return ""
	}
	s = baseNameAnySlash(s)
	if ext := filepath.Ext(s); isMediaExt(ext) {
		s = strings.TrimSuffix(s, ext)
	}
	s = strings.ToLower(foldFullWidthASCII(s))
	s = reBracketed.ReplaceAllString(s, " ")
	s = replaceBoundedRegex(reCompoundTechToken, s, " ")

	var tokens []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := cur.String()
		cur.Reset()
		if localStemTechTokens[tok] || reLocalStemCRF.MatchString(tok) || reLocalStemRate.MatchString(tok) {
			return
		}
		tokens = append(tokens, tok)
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()

	out := strings.TrimSpace(strings.Join(tokens, " "))
	if utf8.RuneCountInString(out) < 3 || genericLocalStems[out] {
		return ""
	}
	return out
}

const (
	attachedSuffixPat = `UNCENSORED(?:[-_ ]?LEAK(?:ED)?)?|DECENSORED|DECEN|LEAKED|LEAK|UNCUT|UNCEN|FHD|UHD|HEVC|AVC|SUBS|SUB|ENG|JPN|RAW|UC|CU|CH|CHS|CHT|CN|CS|JP|RM|VR|HD|HQ|SD|CD0?[1-9]\d?|DISC0?[1-9]\d?|DISK0?[1-9]\d?|PART0?[1-9]\d?|PT0?[1-9]\d?|[A-Z]`
	compactSuffixPat  = `UNCENSORED(?:[-_ ]?LEAK(?:ED)?)?|DECENSORED|DECEN|LEAKED|LEAK|UNCUT|UNCEN|SUBS|SUB|ENG|JPN|UC|CU|CH|CHS|CHT|CN|CS|JP|RM|VR|CD0?[1-9]\d?|PART0?[1-9]\d?|PT0?[1-9]\d?|[CUZ]`
)

var (
	reBracketed         = regexp.MustCompile(`[\[\(【（][^\]\)】）]*[\]\)】）]`)
	rePart              = regexp.MustCompile(`(?i)(?:[-_\s\.]|^)(?:cd|disc|disk|part|pt)[-_\s]*0*([1-9]\d?)`)
	reAttachedPart      = regexp.MustCompile(`(?i)^(?:cd|disc|disk|part|pt)0*([1-9]\d?)$`)
	reBarePartStem      = regexp.MustCompile(`^0*([1-9]\d?)$`)
	reFC2               = regexp.MustCompile(`(?i)FC2(?:[-_\s\.]*PPV)?[-_\s\.]*0*(\d{4,8})(` + attachedSuffixPat + `)?`)
	reXXXAV             = regexp.MustCompile(`(?i)XXX[-_\s]*AV[-_\s]*(\d{3,6})(` + compactSuffixPat + `)?`)
	reUncenLetterNum    = regexp.MustCompile(`(?i)(MKBD|MKD|CWPBD|CWP|LAFBD|LAF|SMBD|MCBD|DRGBD|CW3D2BD|S2MBD|S2M)[-_]+([A-Z]\d{2,4})(` + compactSuffixPat + `)?`)
	reHCode             = regexp.MustCompile(`(?i)(H4610|H0930|C0930)[-_]+([A-Z]{2,10}\d{2,5})(` + compactSuffixPat + `)?`)
	reSkyHD             = regexp.MustCompile(`(?i)SKY[-_\s]*HD[-_\s]*(\d{2,5})(` + compactSuffixPat + `)?`)
	reSCute             = regexp.MustCompile(`(?i)S[-_]CUTE[-_]+(\d{2,5})(` + attachedSuffixPat + `)?`)
	reKin8              = regexp.MustCompile(`(?i)KIN8TENGOKU[-_\s]*(\d{3,5})(` + compactSuffixPat + `)?`)
	reHeyzo             = regexp.MustCompile(`(?i)HEYZO[-_\s\.]*(?:HD[-_\s\.]*)?(\d{3,5})(` + compactSuffixPat + `)?`)
	reTokyoHot          = regexp.MustCompile(`(?i)TOKYO[-_\s\.]*HOT[-_\s\.]*([NK]\d{3,5})(` + compactSuffixPat + `)?`)
	reTokyoHotShort     = regexp.MustCompile(`(?i)([NK]\d{4})(` + compactSuffixPat + `)?`)
	reDateCode          = regexp.MustCompile(`(?i)(\d{6})[-_](\d{2,4})(` + compactSuffixPat + `)?`)
	reDMM               = regexp.MustCompile(`(?i)h_\d{1,4}([A-Z]{2,8})(\d{2,6})(` + compactSuffixPat + `)?`)
	reStdDash           = regexp.MustCompile(`(?i)([0-9]{0,4}[A-Z]{2,8}|[A-Z]{1,4}[0-9][A-Z0-9]{0,8}|[A-Z])[-_]+(\d{2,8})(` + attachedSuffixPat + `)?`)
	reStdLoose          = regexp.MustCompile(`(?i)([0-9]{0,4}[A-Z]{2,8}|[A-Z]{1,4}[0-9][A-Z0-9]{0,8})[\s\.]+(\d{2,8})(` + attachedSuffixPat + `)?`)
	reStdCompact        = regexp.MustCompile(`(?i)([0-9]{0,4}[A-Z]{2,8})(\d{3,6})(` + compactSuffixPat + `)?`)
	reSeasonEp          = regexp.MustCompile(`^S[0-9]{1,2}E([0-9]{1,2})?$`)
	reTrailingPartWord  = regexp.MustCompile(`(?i)^(?:cd|disc|disk|part|pt|ep)[-_\s]*0*([1-9]\d?)`)
	reTrailingPartParen = regexp.MustCompile(`^\(\s*0*([1-9]\d?)\s*\)`)
	reTrailingPartNum   = regexp.MustCompile(`^0*([1-9]\d?)`)
	reTrailingTagToken  = regexp.MustCompile(`(?i)^(?:h\.264|h\.265|web-dl|[a-z0-9]+)`)
	reCutUncensored     = regexp.MustCompile(`uncensored[-_ ]?leak(?:ed)?|uncensoredleak(?:ed)?|uncensored|uncen|leaked|leak|no[-_ ]?mosaic|nomosaic|unmosaic|cracked|uc|cu|u`)
	reCutDecensored     = regexp.MustCompile(`decensored|decen`)
	reCutReducedMosaic  = regexp.MustCompile(`reducing[-_ ]?mosaic|reduced[-_ ]?mosaic|rm`)
	reCutCensored       = regexp.MustCompile(`censored|mosaic`)
	reCutDirectors      = regexp.MustCompile(`director(?:'?s)?[-_ .]?cut|dc`)
	reCutExtended       = regexp.MustCompile(`extended|ext`)
	reCutTheatrical     = regexp.MustCompile(`theatrical`)
	reCutUncut          = regexp.MustCompile(`uncut|unrated`)
	reCutSpecial        = regexp.MustCompile(`special|bonus|omake|making|sp`)
	reCutSample         = regexp.MustCompile(`trailer|preview|sample|pv`)
	reProjVR            = regexp.MustCompile(`vr180|vr360|180x180|fisheye|mkx200|vr`)
	reProj3D            = regexp.MustCompile(`hsbs|sbs|hou|ou|3d|tb`)
	reTraitLeak         = regexp.MustCompile(`uncensored[-_ ]?leak(?:ed)?|uncensoredleak(?:ed)?|leaked|leak`)
	reTraitChineseSub   = regexp.MustCompile(`uc|cu|chs|cht|ch|c|zh[-_ ]?cn|zh[-_ ]?tw|cn|cs`)
	reCompoundTechToken = regexp.MustCompile(`(?i)h\.264|h\.265|web-dl`)
	reLocalStemCRF      = regexp.MustCompile(`^crf\d+$`)
	reLocalStemRate     = regexp.MustCompile(`^\d+(?:fps|kbps|mbps)$`)
)

// deniedCodePrefixes rejects generic release, episode, codec, container, hash,
// and camera filename tags that otherwise resemble standard catalog prefixes.
var deniedCodePrefixes = map[string]bool{
	"EP": true, "EPS": true, "EPISODE": true, "VOL": true, "VOLUME": true,
	"NO": true, "NUM": true, "CH": true, "CHAPTER": true,
	"CD": true, "DISC": true, "DISK": true, "PART": true, "PT": true,
	"VER": true, "REV": true, "OP": true, "ED": true,
	"OVA": true, "OAD": true,
	"SD": true, "HD": true, "FHD": true, "QHD": true, "UHD": true,
	"HQ": true, "LQ": true, "BD": true, "DVD": true, "TV": true,
	"WEB": true, "HDR": true, "HDR10": true, "SDR": true,
	"2K": true, "4K": true, "8K": true, "FPS": true,
	"24FPS": true, "30FPS": true, "60FPS": true, "120FPS": true,
	"BIT": true, "8BIT": true, "10BIT": true, "12BIT": true,
	"RIP": true, "SUB": true, "DUB": true, "RAW": true, "SAMPLE": true,
	"MP": true, "MP3": true, "MP4": true, "MKV": true, "AVI": true,
	"MOV": true, "WMV": true, "WEBM": true, "FLV": true, "TS": true,
	"M2TS": true, "M4V": true, "ISO": true, "MPG": true, "MPEG": true,
	"AVC": true, "HEVC": true, "H264": true, "H265": true,
	"X264": true, "X265": true, "XVID": true, "DIVX": true,
	"AV": true, "AV1": true, "VP": true, "VP8": true, "VP9": true,
	"AAC": true, "AC": true, "AC3": true, "EAC": true, "EAC3": true,
	"DTS": true, "FLAC": true, "OPUS": true, "PCM": true, "LPCM": true,
	"SHA": true, "MD5": true, "CRC": true,
	"IMG": true, "DSC": true, "DCIM": true, "GOPR": true, "PXL": true,
	"DJI": true, "MVI": true,
	"WWW": true, "HTTP": true, "HTTPS": true,
}

// tldCodePrefixes skips domain TLD labels immediately preceded by '.' (such as
// "site.com-01" or "site.org-01") without rejecting standalone studio prefixes
// like ORG-101.
var tldCodePrefixes = map[string]bool{
	"COM": true, "NET": true, "ORG": true, "XYZ": true, "TOP": true,
	"VIP": true, "INFO": true, "CC": true, "CN": true, "JP": true,
	"ME": true, "IO": true, "GG": true, "LA": true, "CO": true,
}

var localStemTechTokens = map[string]bool{
	"h264": true, "x264": true, "avc": true, "h265": true, "x265": true,
	"hevc": true, "av1": true, "av01": true, "vp9": true, "xvid": true,
	"divx": true, "mpeg2": true, "mpeg4": true, "vc1": true,
	"aac": true, "ac3": true, "eac3": true, "ddp": true, "dts": true,
	"flac": true, "opus": true, "mp3": true,
	"8bit": true, "10bit": true, "hdr": true, "hdr10": true, "dv": true, "sdr": true,
	"480p": true, "576p": true, "720p": true, "1080p": true, "1080i": true,
	"1440p": true, "2160p": true, "4k": true, "8k": true, "uhd": true,
	"fhd": true, "hd": true, "sd": true,
	"remux": true, "reencode": true, "encoded": true, "web": true,
	"webdl": true, "webrip": true, "bluray": true, "bdrip": true,
	"brrip": true, "dvdrip": true, "hdtv": true, "nvenc": true,
	"qsv": true, "svtav1": true, "av1opt": true,
	"sub": true, "subs": true, "chs": true, "cht": true, "chi": true,
	"eng": true, "jpn": true, "ch": true, "c": true,
	"mp4": true, "mkv": true, "webm": true, "mov": true, "avi": true,
	"ts": true, "m2ts": true,
}

var genericLocalStems = map[string]bool{
	"video": true, "movie": true, "clip": true, "file": true, "test": true,
	"sample": true, "img": true, "dsc": true, "mov": true, "unknown": true,
	"untitled": true,
}

var trailingCodeMetaTags = map[string]bool{
	"h.264": true, "h.265": true, "web-dl": true,
	"u": true, "uc": true, "cu": true, "c": true, "ch": true, "chs": true, "cht": true, "cn": true, "cs": true,
	"z": true, "rm": true, "leak": true, "leaked": true,
	"uncensored": true, "uncen": true, "uncensoredleak": true, "uncensoredleaked": true,
	"decensored": true, "decen": true, "censored": true, "mosaic": true,
	"reducing": true, "reduced": true, "nomosaic": true, "unmosaic": true, "cracked": true,
	"dc": true, "ext": true, "extended": true,
	"uncut": true, "unrated": true, "vr": true, "vr180": true, "vr360": true,
	"mkx200": true, "3d": true, "sbs": true, "hsbs": true,
}

type codeSpan struct {
	namespace string
	code      string
	start     int
	end       int
	suffix    string
}

// ParseCodeFromRelPath parses a catalog code from a library-relative path by
// inspecting the filename first and then walking ancestor directory segments up
// to (and excluding) the library root (".").
// Inputs: relPath, a slash- or backslash-separated path relative to a library root.
// Returns: the first matched ParsedCode (preserving any part number from the
// filename when matched from a parent folder) and true, or zero value and false.
func ParseCodeFromRelPath(relPath string) (ParsedCode, bool) {
	norm := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, "/"), "/")
	if norm == "" || norm == "." {
		return ParsedCode{}, false
	}
	parts := strings.Split(norm, "/")
	base := parts[len(parts)-1]
	fileParsed := ParseCode(base)
	if fileParsed.Matched {
		return fileParsed, true
	}
	for i := len(parts) - 2; i >= 0; i-- {
		seg := strings.TrimSpace(parts[i])
		if seg == "" || seg == "." || seg == ".." {
			continue
		}
		if p := ParseCode(seg); p.Matched {
			if fileParsed.Part > 0 {
				p.Part = fileParsed.Part
			} else {
				stem := base
				if ext := filepath.Ext(stem); isMediaExt(ext) {
					stem = strings.TrimSuffix(stem, ext)
				}
				if m := reBarePartStem.FindStringSubmatch(strings.TrimSpace(foldFullWidthASCII(stem))); len(m) == 2 {
					if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 99 {
						p.Part = n
					}
				}
			}
			return p, true
		}
	}
	return ParsedCode{}, false
}

// ParseCode extracts and normalizes a catalog code from a raw string such as a
// filename, NFO tag, or search query.
// Inputs: raw, an unnormalized filename or code string.
// Returns: ParsedCode with canonical Namespace, uppercase Code, optional Part
// number (1..99), and Matched=true when a known catalog pattern was recognized.
// Notes: full-width ASCII characters are folded to half-width first. Bracketed
// tags are masked on the first pass and retried if nothing outside them
// matched. Token boundaries are ASCII non-alphanumeric so '_' separates tags
// cleanly. When no explicit cd/disc/part/pt tag is present, trailing bare
// numeric suffixes (1..99) or parenthesized indices such as "(2)" immediately
// after the matched code (or separated only by known trailing tags) are read as
// Part. Unmatched inputs return NamespaceLocal with Matched=false.
func ParseCode(raw string) ParsedCode {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ParsedCode{Namespace: NamespaceLocal, Raw: raw}
	}
	// Strip directory components and media file extension if present.
	base := baseNameAnySlash(trimmed)
	if ext := filepath.Ext(base); isMediaExt(ext) {
		base = strings.TrimSuffix(base, ext)
	}
	folded := foldFullWidthASCII(base)
	folded, part := stripPartTag(folded)

	if span, ok := findCatalogCodeInFolded(folded); ok {
		if part == 0 && span.suffix != "" {
			if m := reAttachedPart.FindStringSubmatch(strings.TrimSpace(span.suffix)); len(m) == 2 {
				if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 99 {
					part = n
				}
			}
		}
		if part == 0 {
			part = parseTrailingPart(folded[span.end:])
		}
		return ParsedCode{
			Namespace: span.namespace,
			Code:      span.code,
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

func findCatalogCodeInFolded(folded string) (codeSpan, bool) {
	masked := maskBracketed(folded)
	if strings.TrimSpace(masked) != "" {
		if span, ok := matchCatalogCodeSpan(masked); ok {
			return span, true
		}
	}
	if masked != folded {
		if span, ok := matchCatalogCodeSpan(folded); ok {
			return span, true
		}
	}
	return codeSpan{}, false
}

func matchCatalogCodeSpan(s string) (codeSpan, bool) {
	for _, m := range findBoundedSpanMatches(reFC2, s) {
		if strings.TrimLeft(m.groups[1], "0") == "" || isResolutionSuffix(m.groups[1], m.groups[2]) {
			continue
		}
		return codeSpan{NamespaceFC2, "FC2-PPV-" + m.groups[1], m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reXXXAV, s) {
		if strings.TrimLeft(m.groups[1], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, "XXX-AV-" + m.groups[1], m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reUncenLetterNum, s) {
		if strings.TrimLeft(m.groups[2][1:], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, strings.ToUpper(m.groups[1]) + "-" + strings.ToUpper(m.groups[2]), m.start, m.end, m.groups[3]}, true
	}
	for _, m := range findBoundedSpanMatches(reHCode, s) {
		return codeSpan{NamespaceUncensored, strings.ToUpper(m.groups[1]) + "-" + strings.ToUpper(m.groups[2]), m.start, m.end, m.groups[3]}, true
	}
	for _, m := range findBoundedSpanMatches(reSkyHD, s) {
		if strings.TrimLeft(m.groups[1], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, "SKYHD-" + m.groups[1], m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reSCute, s) {
		if strings.TrimLeft(m.groups[1], "0") == "" {
			continue
		}
		return codeSpan{NamespaceStandard, "S-CUTE-" + padCodeDigits(m.groups[1]), m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reKin8, s) {
		if strings.TrimLeft(m.groups[1], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, "KIN8TENGOKU-" + m.groups[1], m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reHeyzo, s) {
		if strings.TrimLeft(m.groups[1], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, "HEYZO-" + m.groups[1], m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reTokyoHot, s) {
		if strings.TrimLeft(m.groups[1][1:], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, "TOKYOHOT-" + strings.ToUpper(m.groups[1]), m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reDateCode, s) {
		return codeSpan{NamespaceUncensored, m.groups[1] + "-" + m.groups[2], m.start, m.end, m.groups[3]}, true
	}
	for _, m := range findBoundedSpanMatches(reDMM, s) {
		if code, ok := normalizeStdCode(m.groups[1], m.groups[2], m.groups[3], false); ok {
			return codeSpan{NamespaceStandard, code, m.start, m.end, m.groups[3]}, true
		}
	}
	for _, m := range findBoundedSpanMatches(reStdDash, s) {
		if m.start > 0 && s[m.start-1] == '.' && tldCodePrefixes[strings.ToUpper(m.groups[1])] {
			continue
		}
		if code, ok := normalizeStdCode(m.groups[1], m.groups[2], m.groups[3], true); ok {
			return codeSpan{NamespaceStandard, code, m.start, m.end, m.groups[3]}, true
		}
	}
	for _, m := range findBoundedSpanMatches(reStdLoose, s) {
		if m.start > 0 && s[m.start-1] == '.' && tldCodePrefixes[strings.ToUpper(m.groups[1])] {
			continue
		}
		if code, ok := normalizeStdCode(m.groups[1], m.groups[2], m.groups[3], false); ok {
			return codeSpan{NamespaceStandard, code, m.start, m.end, m.groups[3]}, true
		}
	}
	for _, m := range findBoundedSpanMatches(reTokyoHotShort, s) {
		if strings.TrimLeft(m.groups[1][1:], "0") == "" {
			continue
		}
		return codeSpan{NamespaceUncensored, "TOKYOHOT-" + strings.ToUpper(m.groups[1]), m.start, m.end, m.groups[2]}, true
	}
	for _, m := range findBoundedSpanMatches(reStdCompact, s) {
		if m.start > 0 && s[m.start-1] == '.' && tldCodePrefixes[strings.ToUpper(m.groups[1])] {
			continue
		}
		switch strings.ToUpper(m.groups[0]) {
		case "VR180", "VR360", "MKX200":
			continue
		}
		if code, ok := normalizeStdCode(m.groups[1], m.groups[2], m.groups[3], false); ok {
			return codeSpan{NamespaceStandard, code, m.start, m.end, m.groups[3]}, true
		}
	}
	return codeSpan{}, false
}

func parseTrailingPart(tail string) int {
	rest := tail
	// Skip closing bracket(s) immediately following a code matched inside brackets.
	for len(rest) > 0 {
		r, sz := utf8.DecodeRuneInString(rest)
		if r == ']' || r == ')' || r == '】' || r == '）' {
			rest = rest[sz:]
			continue
		}
		break
	}
	for len(rest) > 0 {
		sepLen := 0
		for sepLen < len(rest) {
			c := rest[sepLen]
			if c == '-' || c == '_' || c == '.' || c == ' ' || c == '\t' {
				sepLen++
				continue
			}
			break
		}
		if sepLen == 0 {
			if rest[0] == '(' {
				if m := reTrailingPartParen.FindStringSubmatch(rest); len(m) == 2 {
					if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 99 {
						return n
					}
				}
			}
			return 0
		}
		rest = rest[sepLen:]
		if rest == "" {
			return 0
		}

		if m := reTrailingPartWord.FindStringSubmatchIndex(rest); m != nil {
			if m[1] == len(rest) || !isASCIIAlphaNum(rest[m[1]]) {
				if n, err := strconv.Atoi(rest[m[2]:m[3]]); err == nil && n > 0 && n <= 99 {
					return n
				}
			}
		}
		if m := reTrailingPartParen.FindStringSubmatch(rest); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && n <= 99 {
				return n
			}
		}
		if m := reTrailingPartNum.FindStringSubmatchIndex(rest); m != nil {
			if m[1] == len(rest) || !isASCIIAlphaNum(rest[m[1]]) {
				if n, err := strconv.Atoi(rest[m[2]:m[3]]); err == nil && n > 0 && n <= 99 {
					return n
				}
			}
		}
		if rest[0] == '[' || rest[0] == '(' {
			closeCh := byte(']')
			if rest[0] == '(' {
				closeCh = ')'
			}
			if end := strings.IndexByte(rest[1:], closeCh); end >= 0 {
				inner := strings.ToLower(strings.TrimSpace(rest[1 : 1+end]))
				if isKnownTrailingTag(inner) {
					rest = rest[2+end:]
					continue
				}
			}
			return 0
		}
		if tok := reTrailingTagToken.FindString(rest); tok != "" {
			if isKnownTrailingTag(strings.ToLower(tok)) {
				rest = rest[len(tok):]
				continue
			}
		}
		return 0
	}
	return 0
}

func isKnownTrailingTag(tok string) bool {
	return localStemTechTokens[tok] || trailingCodeMetaTags[tok] || reLocalStemCRF.MatchString(tok) || reLocalStemRate.MatchString(tok)
}

func maskBracketed(s string) string {
	locs := reBracketed.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	b := []byte(s)
	for _, loc := range locs {
		for i := loc[0]; i < loc[1]; i++ {
			b[i] = ' '
		}
	}
	return string(b)
}

func maskRange(s string, start, end int) string {
	if start < 0 || end > len(s) || start >= end {
		return s
	}
	b := []byte(s)
	for i := start; i < end; i++ {
		b[i] = ' '
	}
	return string(b)
}

func baseNameAnySlash(s string) string {
	if i := strings.LastIndexAny(s, `/\`); i >= 0 {
		return s[i+1:]
	}
	return s
}

func hasBoundedRegex(re *regexp.Regexp, s string) bool {
	for _, idx := range re.FindAllStringIndex(s, -1) {
		if idx[0] > 0 && isASCIIAlphaNum(s[idx[0]-1]) {
			continue
		}
		if idx[1] < len(s) && isASCIIAlphaNum(s[idx[1]]) {
			continue
		}
		return true
	}
	return false
}

func replaceBoundedRegex(re *regexp.Regexp, s, repl string) string {
	locs := re.FindAllStringIndex(s, -1)
	if len(locs) == 0 {
		return s
	}
	var b strings.Builder
	prev := 0
	for _, idx := range locs {
		if idx[0] > 0 && isASCIIAlphaNum(s[idx[0]-1]) {
			continue
		}
		if idx[1] < len(s) && isASCIIAlphaNum(s[idx[1]]) {
			continue
		}
		b.WriteString(s[prev:idx[0]])
		b.WriteString(repl)
		prev = idx[1]
	}
	b.WriteString(s[prev:])
	return b.String()
}

func normalizeStdCode(rawPrefix, rawDigits, suffix string, allowSingleLetter bool) (string, bool) {
	prefix := strings.ToUpper(rawPrefix)
	if deniedCodePrefixes[prefix] || reSeasonEp.MatchString(prefix) {
		return "", false
	}
	if len(prefix) == 1 && (!allowSingleLetter || len(rawDigits) < 3) {
		return "", false
	}
	if strings.TrimLeft(rawDigits, "0") == "" || isResolutionSuffix(rawDigits, suffix) {
		return "", false
	}
	num := padCodeDigits(rawDigits)
	if (prefix == "H" || prefix == "X") && (num == "264" || num == "265") {
		return "", false
	}
	return prefix + "-" + num, true
}

func isResolutionSuffix(digits, suffix string) bool {
	if suffix == "" {
		return false
	}
	switch strings.ToUpper(suffix) {
	case "P", "I":
		switch digits {
		case "360", "480", "540", "576", "720", "1080", "1440", "2160", "4320":
			return true
		}
	}
	return false
}

func stripPartTag(s string) (string, int) {
	for _, idx := range rePart.FindAllStringSubmatchIndex(s, -1) {
		end := idx[1]
		if end < len(s) && isASCIIAlphaNum(s[end]) {
			continue
		}
		n, err := strconv.Atoi(s[idx[2]:idx[3]])
		if err != nil || n <= 0 {
			continue
		}
		return s[:idx[0]] + " " + s[idx[1]:], n
	}
	return s, 0
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

type spanMatch struct {
	start  int
	end    int
	groups []string
}

func findBoundedSpanMatches(re *regexp.Regexp, s string) []spanMatch {
	var out []spanMatch
	for _, idx := range re.FindAllStringSubmatchIndex(s, -1) {
		start, end := idx[0], idx[1]
		if start > 0 && isASCIIAlphaNum(s[start-1]) {
			continue
		}
		if end < len(s) && isASCIIAlphaNum(s[end]) {
			continue
		}
		groups := make([]string, len(idx)/2)
		for i := 0; i < len(idx); i += 2 {
			if idx[i] >= 0 && idx[i+1] >= 0 {
				groups[i/2] = s[idx[i]:idx[i+1]]
			}
		}
		out = append(out, spanMatch{start: start, end: end, groups: groups})
	}
	return out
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
		case r == '－' || r == '—' || r == '–' || r == '\u2010' || r == '\u2011' || r == '\u2012' || r == '\u2015' || r == '\u2212':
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
	case ".mp4", ".mkv", ".avi", ".mov", ".wmv", ".webm", ".m4v", ".ts", ".m2ts", ".iso", ".flv", ".rmvb", ".vob", ".mpg", ".mpeg", ".3gp", ".nfo":
		return true
	default:
		return false
	}
}
