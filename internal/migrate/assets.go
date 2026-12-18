package migrate

import (
	"bytes"
	"context"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"

	_ "golang.org/x/image/webp"

	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
)

const (
	maxPeachCoverBytes    = 32 << 20
	maxPeachAvatarBytes   = 10 << 20
	maxJellyfinCoverBytes = 10 << 20
	maxSidecarMetaBytes   = 64 << 10
	maxContentTypeBytes   = 128
)

var peachCustomCodeWidths = map[string]int{
	"HEYZO":    4,
	"S2MCR":    2,
	"CW3D2DBD": 2,
	"CDRP":     2,
}

var peachShortSerialPrefixes = map[string]bool{
	"MCDV": true,
	"MCB":  true,
}

type peachThumbEntry struct {
	path    string
	edge    int
	quality int
	name    string
}

type peachLogoEntry struct {
	path        string
	variantRank int // 0=.logo, 1=bare, 2=.icon
}

type peachAssetIndex struct {
	rootPath          string
	generatedDir      string
	snapshotsDir      string
	covers            map[string][]string
	frontCovers       map[string][]string
	coverScraping     map[string]string
	frontScraping     map[string]string
	coverThumbs       map[string][]peachThumbEntry
	posters           map[string]string
	avatars           map[string]string
	studioAvatars     map[string]string
	avatarThumbs      map[string][]peachThumbEntry
	logos             map[string][]peachLogoEntry
	watermarkDecision map[string]bool
	coverCount        int
	frontCoverCount   int
	posterCount       int
	avatarCount       int
	logoCount         int
}

// buildPeachAssetIndex scans Peach's generated/ artwork directories once using
// shallow ReadDir calls (skipping dotfiles, .user-cover-originals/, ignored
// cache subdirs, and non-image sidecars) to index covers, thumbs, posters, and
// performer/creator avatars.
func buildPeachAssetIndex(ctx context.Context, rootPath, generatedDir string) (*peachAssetIndex, error) {
	idx := &peachAssetIndex{
		rootPath:          rootPath,
		generatedDir:      generatedDir,
		covers:            map[string][]string{},
		frontCovers:       map[string][]string{},
		coverScraping:     map[string]string{},
		frontScraping:     map[string]string{},
		coverThumbs:       map[string][]peachThumbEntry{},
		posters:           map[string]string{},
		avatars:           map[string]string{},
		studioAvatars:     map[string]string{},
		avatarThumbs:      map[string][]peachThumbEntry{},
		logos:             map[string][]peachLogoEntry{},
		watermarkDecision: map[string]bool{},
	}
	if generatedDir == "" {
		return idx, nil
	}

	safeSub := func(rel string) string {
		if ignoredPeachGeneratedDirs[strings.ToLower(rel)] {
			return ""
		}
		cand := filepath.Join(generatedDir, filepath.FromSlash(rel))
		if !dirExists(cand) {
			return ""
		}
		if rootPath != "" {
			safe, err := safefs.PathWithinRoot(rootPath, cand)
			if err != nil {
				return ""
			}
			return safe
		}
		return cand
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dir := safeSub("covers"); dir != "" {
		idx.coverCount = indexCoverDir(dir, idx.covers, idx.coverScraping)
	}
	if dir := safeSub("covers/front"); dir != "" {
		idx.frontCoverCount = indexCoverDir(dir, idx.frontCovers, idx.frontScraping)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dir := safeSub("cover-thumbs"); dir != "" {
		indexThumbDir(dir, idx.coverThumbs, false)
	}
	if dir := safeSub("posters"); dir != "" {
		idx.posterCount = indexPosterDir(dir, idx.posters)
	}
	if dir := safeSub("snapshots"); dir != "" {
		idx.snapshotsDir = dir
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dir := safeSub("avatars"); dir != "" {
		indexAvatarDir(dir, idx.avatars, idx.studioAvatars)
	}
	if dir := safeSub("avatar-thumbs"); dir != "" {
		indexThumbDir(dir, idx.avatarThumbs, true)
	}
	if dir := safeSub("logos"); dir != "" {
		idx.logoCount = indexLogoDir(dir, idx.logos)
	}

	// Count unique performer/creator avatar keys across avatars/ and avatar-thumbs/.
	seenAvatarKeys := map[string]bool{}
	for k := range idx.avatars {
		seenAvatarKeys[k] = true
	}
	for k := range idx.avatarThumbs {
		seenAvatarKeys[k] = true
	}
	idx.avatarCount = len(seenAvatarKeys)
	return idx, nil
}

func indexCoverDir(dir string, dst map[string][]string, scraping map[string]string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") {
			continue
		}
		low := strings.ToLower(name)
		if strings.HasSuffix(low, ".scraping.json") {
			stem := strings.TrimSuffix(low, ".scraping.json")
			if stem != "" {
				scraping[stem] = filepath.Join(dir, name)
			}
			continue
		}
		if isIgnoredPeachFilename(name) {
			continue
		}
		ext := filepath.Ext(name)
		if imageExtRank(ext) == 0 {
			continue
		}
		stem := strings.ToLower(strings.TrimSuffix(name, ext))
		if stem == "" {
			continue
		}
		dst[stem] = append(dst[stem], filepath.Join(dir, name))
		count++
	}
	for k := range dst {
		sort.Slice(dst[k], func(i, j int) bool {
			ri := imageExtRank(filepath.Ext(dst[k][i]))
			rj := imageExtRank(filepath.Ext(dst[k][j]))
			if ri != rj {
				return ri < rj
			}
			return dst[k][i] < dst[k][j]
		})
	}
	return count
}

func indexThumbDir(dir string, dst map[string][]peachThumbEntry, avatarsOnly bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || isIgnoredPeachFilename(name) {
			continue
		}
		ext := filepath.Ext(name)
		if imageExtRank(ext) == 0 {
			continue
		}
		stem := strings.TrimSuffix(name, ext)
		key, edge, quality, ok := parsePeachThumbName(stem)
		if !ok {
			continue
		}
		lowKey := strings.ToLower(key)
		if avatarsOnly && !strings.HasPrefix(lowKey, "performer-") && !strings.HasPrefix(lowKey, "creator-") {
			continue
		}
		dst[lowKey] = append(dst[lowKey], peachThumbEntry{
			path:    filepath.Join(dir, name),
			edge:    edge,
			quality: quality,
			name:    name,
		})
	}
	for k := range dst {
		sort.Slice(dst[k], func(i, j int) bool {
			if dst[k][i].edge != dst[k][j].edge {
				return dst[k][i].edge > dst[k][j].edge
			}
			if dst[k][i].quality != dst[k][j].quality {
				return dst[k][i].quality > dst[k][j].quality
			}
			return dst[k][i].name < dst[k][j].name
		})
	}
}

// parsePeachThumbName extracts (key, edge, quality) from Peach's derived thumb
// naming scheme "<key>.<edge>.<quality>.<rule>" (or "<key>.<edge>.<quality>").
func parsePeachThumbName(stem string) (string, int, int, bool) {
	parts := strings.Split(stem, ".")
	if len(parts) >= 4 {
		i := len(parts) - 3
		edge, errE := strconv.Atoi(parts[i])
		qual, errQ := strconv.Atoi(parts[i+1])
		if errE == nil && errQ == nil && edge > 0 && qual > 0 && qual <= 100 && parts[i+2] != "" {
			if key := strings.Join(parts[:i], "."); key != "" {
				return key, edge, qual, true
			}
		}
	}
	if len(parts) >= 3 {
		i := len(parts) - 2
		edge, errE := strconv.Atoi(parts[i])
		qual, errQ := strconv.Atoi(parts[i+1])
		if errE == nil && errQ == nil && edge > 0 && qual > 0 && qual <= 100 {
			if key := strings.Join(parts[:i], "."); key != "" {
				return key, edge, qual, true
			}
		}
	}
	return "", 0, 0, false
}

func indexPosterDir(dir string, dst map[string]string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	count := 0
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || isIgnoredPeachFilename(name) {
			continue
		}
		ext := filepath.Ext(name)
		rank := imageExtRank(ext)
		if rank == 0 {
			continue
		}
		stem := strings.ToLower(strings.TrimSuffix(name, ext))
		if stem == "" {
			continue
		}
		if prev, exists := dst[stem]; !exists || rank < imageExtRank(filepath.Ext(prev)) {
			dst[stem] = filepath.Join(dir, name)
		}
		count++
	}
	return count
}

func indexAvatarDir(dir string, dst, studioDst map[string]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || isIgnoredPeachFilename(name) {
			continue
		}
		low := strings.ToLower(name)
		// Strictly read performer-<id>.img, creator-<id>.img, and studio-<id>.img;
		// ignore <asset_id>.jpg 160x160 video-frame crops.
		if !strings.HasSuffix(low, ".img") {
			continue
		}
		if strings.HasPrefix(low, "studio-") {
			if studioDst != nil {
				key := strings.TrimSuffix(low, ".img")
				if key != "" {
					studioDst[key] = filepath.Join(dir, name)
				}
			}
			continue
		}
		if !strings.HasPrefix(low, "performer-") && !strings.HasPrefix(low, "creator-") {
			continue
		}
		key := strings.TrimSuffix(low, ".img")
		if key != "" {
			dst[key] = filepath.Join(dir, name)
		}
	}
}

// peachLogoKey matches Peach's previews.logo_key rule: keep Unicode letters,
// numbers, underscores, and hyphens; replace other runes with '_'; cap at 60 runes.
func peachLogoKey(studio string) string {
	var b strings.Builder
	count := 0
	for _, r := range studio {
		if count >= 60 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
		count++
	}
	return b.String()
}

func indexLogoDir(dir string, dst map[string][]peachLogoEntry) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || isIgnoredPeachFilename(name) {
			continue
		}
		low := strings.ToLower(name)
		var stem string
		if strings.HasSuffix(low, ".img") {
			stem = name[:len(name)-len(".img")]
		} else if ext := filepath.Ext(name); imageExtRank(ext) > 0 {
			stem = strings.TrimSuffix(name, ext)
		} else {
			continue
		}
		variantRank := 1
		lowStem := strings.ToLower(stem)
		if strings.HasSuffix(lowStem, ".logo") {
			stem = stem[:len(stem)-len(".logo")]
			variantRank = 0
		} else if strings.HasSuffix(lowStem, ".icon") {
			stem = stem[:len(stem)-len(".icon")]
			variantRank = 2
		}
		key := strings.ToLower(strings.TrimSpace(stem))
		if key == "" {
			continue
		}
		dst[key] = append(dst[key], peachLogoEntry{
			path:        filepath.Join(dir, name),
			variantRank: variantRank,
		})
	}
	for k := range dst {
		sort.Slice(dst[k], func(i, j int) bool {
			if dst[k][i].variantRank != dst[k][j].variantRank {
				return dst[k][i].variantRank < dst[k][j].variantRank
			}
			return dst[k][i].path < dst[k][j].path
		})
	}
	return len(dst)
}

func imageExtRank(ext string) int {
	switch strings.ToLower(ext) {
	case ".jpg":
		return 1
	case ".jpeg":
		return 2
	case ".png":
		return 3
	case ".webp":
		return 4
	case ".gif":
		return 5
	default:
		return 0
	}
}

// isKeyWatermarked checks <key>.scraping.json (if present) and reports whether
// the cover must be skipped because it is watermarked (explicit watermarked:true
// or a JavDB source without explicit watermarked:false).
func (idx *peachAssetIndex) isKeyWatermarked(key string) bool {
	if cached, ok := idx.watermarkDecision[key]; ok {
		return cached
	}
	for _, p := range []string{idx.coverScraping[key], idx.frontScraping[key]} {
		if p == "" {
			continue
		}
		if idx.rootPath != "" {
			if _, err := safefs.PathWithinRoot(idx.rootPath, p); err != nil {
				continue
			}
		}
		data, err := readFileCapped(context.Background(), p, maxSidecarMetaBytes)
		if err != nil || len(data) == 0 {
			continue
		}
		var meta struct {
			Source      string `json:"source"`
			SourceURL   string `json:"source_url"`
			Watermarked *bool  `json:"watermarked"`
		}
		if json.Unmarshal(data, &meta) != nil {
			continue
		}
		if meta.Watermarked != nil && *meta.Watermarked {
			idx.watermarkDecision[key] = true
			return true
		}
		if meta.Watermarked == nil && isJavDBCoverSource(meta.Source, meta.SourceURL) {
			idx.watermarkDecision[key] = true
			return true
		}
	}
	idx.watermarkDecision[key] = false
	return false
}

func isJavDBCoverSource(source, sourceURL string) bool {
	if strings.Contains(strings.ToLower(source), "javdb") {
		return true
	}
	if strings.Contains(strings.ToLower(sourceURL), "javdb") {
		return true
	}
	return false
}

// peachArtworkProbeKeys builds Peach's ordered, case-folded artwork key probes:
// normalisePeachCodeKey(rawCode) -> rawCode -> parsedCode -> _/- swaps -> ASSET-ID-<id>.
func peachArtworkProbeKeys(assetID, rawCode, parsedCode string) []string {
	var keys []string
	seen := map[string]bool{}
	add := func(k string) {
		k = strings.ToLower(strings.TrimSpace(k))
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		keys = append(keys, k)
	}
	base := []string{normalisePeachCodeKey(rawCode), rawCode, parsedCode}
	for _, b := range base {
		add(b)
	}
	for _, b := range base {
		if strings.Contains(b, "_") {
			add(strings.ReplaceAll(b, "_", "-"))
		}
		if strings.Contains(b, "-") {
			add(strings.ReplaceAll(b, "-", "_"))
		}
	}
	if strings.TrimSpace(assetID) != "" {
		add("asset-id-" + strings.TrimSpace(assetID))
	}
	return keys
}

// normalisePeachCodeKey mirrors Peach's catalog_rules normalise_code_key:
// preserves '_' vs '-' on date codes, keeps Tokyo-Hot n/k codes lowercase,
// keeps SHORT_SERIAL_PREFIXES unpadded, and applies Peach's custom widths.
func normalisePeachCodeKey(code string) string {
	s := strings.TrimSpace(code)
	if s == "" {
		return ""
	}
	s = strings.Join(strings.Fields(s), "")
	// Date codes like 092415_001 or 092415-001 preserve separator as-is.
	if len(s) >= 8 && isAllDigits(s[:6]) && (s[6] == '_' || s[6] == '-') && isAllDigits(s[7:]) {
		return s
	}
	// Tokyo-Hot n1234 / k1234 stay lowercase.
	low := strings.ToLower(s)
	if len(low) >= 4 && (low[0] == 'n' || low[0] == 'k') && isAllDigits(low[1:]) {
		return low
	}
	up := strings.ToUpper(s)
	sepIdx := strings.IndexAny(up, "-_")
	if sepIdx <= 0 || sepIdx+1 >= len(up) {
		return up
	}
	sep := up[sepIdx]
	prefix := up[:sepIdx]
	num := up[sepIdx+1:]
	if !isAllDigits(num) {
		return up
	}
	trimmed := strings.TrimLeft(num, "0")
	if trimmed == "" {
		trimmed = "0"
	}
	if width, ok := peachCustomCodeWidths[prefix]; ok {
		for len(trimmed) < width {
			trimmed = "0" + trimmed
		}
		return prefix + string(sep) + trimmed
	}
	if peachShortSerialPrefixes[prefix] {
		return prefix + string(sep) + num
	}
	for len(trimmed) < 3 {
		trimmed = "0" + trimmed
	}
	return prefix + string(sep) + trimmed
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsDigit(r) || r > '9' {
			return false
		}
	}
	return true
}

// hasCoverFor reports quickly whether the index contains any usable cover,
// poster, or snapshot candidate for pr (used during Preview without copying).
func (idx *peachAssetIndex) hasCoverFor(pr *PeachRecord) bool {
	if idx == nil || pr == nil {
		return false
	}
	p, _, ok := idx.resolveCoverCandidate(pr)
	return ok && p != ""
}

// resolveCoverCandidate picks the highest-priority artwork file for pr:
// 1) generated/covers/front/<key>.* (non-watermarked)
// 2) generated/covers/<key>.* (non-watermarked)
// 3) generated/cover-thumbs/<key>.*.webp (non-watermarked, largest edge first)
// 4) generated/posters/<asset_id>_4.* (fallback _0.._8)
// 5) generated/snapshots/... (3x3 contact sheet; needsCrop = true)
func (idx *peachAssetIndex) resolveCoverCandidate(pr *PeachRecord) (path string, needsCrop bool, ok bool) {
	if idx == nil || pr == nil {
		return "", false, false
	}
	keys := peachArtworkProbeKeys(pr.ExternalID, pr.RawCode, pr.Code)
	for _, k := range keys {
		if idx.isKeyWatermarked(k) {
			continue
		}
		if paths := idx.frontCovers[k]; len(paths) > 0 {
			return paths[0], false, true
		}
	}
	for _, k := range keys {
		if idx.isKeyWatermarked(k) {
			continue
		}
		if paths := idx.covers[k]; len(paths) > 0 {
			return paths[0], false, true
		}
	}
	for _, k := range keys {
		if idx.isKeyWatermarked(k) {
			continue
		}
		if thumbs := idx.coverThumbs[k]; len(thumbs) > 0 {
			return thumbs[0].path, false, true
		}
	}
	if aid := strings.ToLower(strings.TrimSpace(pr.ExternalID)); aid != "" {
		order := []int{4, 0, 1, 2, 3, 5, 6, 7, 8}
		for _, n := range order {
			if p, exists := idx.posters[fmt.Sprintf("%s_%d", aid, n)]; exists {
				return p, false, true
			}
		}
	}
	if snap := idx.resolveSnapshotPath(pr); snap != "" {
		return snap, true, true
	}
	return "", false, false
}

func (idx *peachAssetIndex) resolveSnapshotPath(pr *PeachRecord) string {
	if idx.snapshotsDir == "" || pr == nil {
		return ""
	}
	// Candidate A: generated/snapshots/<location>/<sha1(asset.path)[:2]>/<sha1(asset.path)[:16]>.jpg
	loc := strings.TrimSpace(pr.Location)
	if loc != "" && pr.FilePath != "" && !strings.ContainsAny(loc, `/\`) && loc != "." && loc != ".." {
		sum := sha1.Sum([]byte(pr.FilePath))
		h := hex.EncodeToString(sum[:])
		cand := filepath.Join(idx.snapshotsDir, loc, h[:2], h[:16]+".jpg")
		if safe, ok := idx.validateSnapshotCandidate(cand); ok {
			return safe
		}
	}
	// Candidate B: rebase tail of asset.snapshot_path strictly inside generated/snapshots/.
	if raw := strings.TrimSpace(pr.SnapshotPath); raw != "" {
		slashed := strings.ReplaceAll(raw, `\`, "/")
		low := strings.ToLower(slashed)
		var tail string
		if pos := strings.LastIndex(low, "/snapshots/"); pos >= 0 {
			tail = slashed[pos+len("/snapshots/"):]
		} else if strings.HasPrefix(low, "snapshots/") {
			tail = slashed[len("snapshots/"):]
		} else if !hasWindowsDrivePrefix(raw) && !strings.HasPrefix(slashed, "/") {
			tail = slashed
		}
		if tail != "" {
			bad := false
			for _, seg := range strings.Split(tail, "/") {
				if seg == ".." || seg == "" {
					if seg == ".." {
						bad = true
						break
					}
				}
			}
			if !bad {
				cand := filepath.Join(idx.snapshotsDir, filepath.FromSlash(tail))
				if safe, ok := idx.validateSnapshotCandidate(cand); ok {
					return safe
				}
			}
		}
	}
	return ""
}

func (idx *peachAssetIndex) validateSnapshotCandidate(cand string) (string, bool) {
	if _, err := safefs.PathWithinRoot(idx.snapshotsDir, cand); err != nil {
		return "", false
	}
	if idx.rootPath != "" {
		if _, err := safefs.PathWithinRoot(idx.rootPath, cand); err != nil {
			return "", false
		}
	}
	if !fileExistsNonDir(cand) {
		return "", false
	}
	return cand, true
}

func (idx *peachAssetIndex) resolveAvatarCandidates(ref PeachEntityRef) []string {
	if idx == nil || strings.TrimSpace(ref.ID) == "" {
		return nil
	}
	prefix := "performer-"
	if strings.EqualFold(ref.Kind, "creator") {
		prefix = "creator-"
	}
	key := prefix + strings.ToLower(strings.TrimSpace(ref.ID))
	var out []string
	if p, ok := idx.avatars[key]; ok {
		out = append(out, p)
	}
	for _, th := range idx.avatarThumbs[key] {
		out = append(out, th.path)
	}
	return out
}

// importPeachCover copies the best Peach cover candidate for pr into assetsDir
// (cropping the center cell when falling back to a 3x3 snapshot sheet).
// Returns: (flat asset basename, newlyCreated, error).
func importPeachCover(ctx context.Context, idx *peachAssetIndex, pr *PeachRecord, assetsDir string) (string, bool, error) {
	if idx == nil || pr == nil || assetsDir == "" {
		return "", false, nil
	}
	src, needsCrop, ok := idx.resolveCoverCandidate(pr)
	if !ok {
		return "", false, nil
	}
	data, err := readPeachAssetBytes(ctx, idx.rootPath, src, maxPeachCoverBytes)
	if err != nil {
		return "", false, err
	}
	ct := http.DetectContentType(data)
	ext := allowedImageExt(ct)
	if ext == "" {
		return "", false, fmt.Errorf("migrate: unsupported cover content type %s", ct)
	}
	if needsCrop {
		cropped, cerr := cropSnapshotCenterCell(data)
		if cerr != nil {
			return "", false, cerr
		}
		data = cropped
		ext = ".jpg"
	}
	return writeAssetBytes(assetsDir, "cover", ext, data)
}

// importPeachAvatar copies a performer or creator avatar from Peach's
// generated/avatars/<kind>-<id>.img (or avatar-thumbs/*.webp fallback) into
// assetsDir, detecting MIME from magic bytes with .img.ct sidecar fallback.
func importPeachAvatar(ctx context.Context, idx *peachAssetIndex, ref PeachEntityRef, assetsDir string) (string, bool, error) {
	return importPeachEntityBitmap(ctx, idx, idx.resolveAvatarCandidates(ref), "avatar", assetsDir)
}

// importPeachStudioLogo copies a studio logo from Peach's generated/logos/
// (matching Peach's logo_key naming across studioName and aliases, picking the
// highest-pixel-area bitmap variant first) or generated/avatars/studio-<id>.img
// fallback into assetsDir. Never reads SVG/HTML sidecars or bundled app files.
func importPeachStudioLogo(ctx context.Context, idx *peachAssetIndex, names, studioIDs []string, assetsDir string) (string, bool, error) {
	if idx == nil || assetsDir == "" {
		return "", false, nil
	}
	seenPath := map[string]bool{}
	var entries []peachLogoEntry
	addName := func(raw string) {
		k := strings.ToLower(peachLogoKey(strings.TrimSpace(raw)))
		if k == "" {
			return
		}
		for _, ent := range idx.logos[k] {
			if !seenPath[ent.path] {
				seenPath[ent.path] = true
				entries = append(entries, ent)
			}
		}
	}
	for _, n := range names {
		addName(n)
	}
	// Rank candidates by pixel area descending (matching Peach's _largest_logo),
	// then variantRank (.logo < bare < .icon), then path.
	type scored struct {
		path        string
		area        int
		variantRank int
	}
	list := make([]scored, 0, len(entries))
	for _, ent := range entries {
		area := 0
		if f, err := os.Open(ent.path); err == nil {
			if cfg, _, cerr := image.DecodeConfig(f); cerr == nil && cfg.Width > 0 && cfg.Height > 0 {
				area = cfg.Width * cfg.Height
			}
			_ = f.Close()
		}
		list = append(list, scored{path: ent.path, area: area, variantRank: ent.variantRank})
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].area != list[j].area {
			return list[i].area > list[j].area
		}
		if list[i].variantRank != list[j].variantRank {
			return list[i].variantRank < list[j].variantRank
		}
		return list[i].path < list[j].path
	})
	candidates := make([]string, 0, len(list)+len(studioIDs))
	for _, sc := range list {
		candidates = append(candidates, sc.path)
	}
	for _, sid := range studioIDs {
		k := "studio-" + strings.ToLower(strings.TrimSpace(sid))
		if p, ok := idx.studioAvatars[k]; ok && !seenPath[p] {
			seenPath[p] = true
			candidates = append(candidates, p)
		}
	}
	return importPeachEntityBitmap(ctx, idx, candidates, "logo", assetsDir)
}

func importPeachEntityBitmap(ctx context.Context, idx *peachAssetIndex, candidates []string, prefix, assetsDir string) (string, bool, error) {
	if idx == nil || assetsDir == "" {
		return "", false, nil
	}
	for _, src := range candidates {
		if err := ctx.Err(); err != nil {
			return "", false, err
		}
		data, err := readPeachAssetBytes(ctx, idx.rootPath, src, maxPeachAvatarBytes)
		if err != nil || len(data) == 0 {
			continue
		}
		ct := http.DetectContentType(data)
		ext := allowedImageExt(ct)
		// Only consult the .img.ct sidecar when magic-byte sniffing returns generic
		// octet-stream (never let a sidecar disguise HTML/SVG/XML as an image).
		if ext == "" && ct == "application/octet-stream" && strings.HasSuffix(strings.ToLower(src), ".img") {
			ctPath := src + ".ct"
			if idx.rootPath == "" || func() bool { _, e := safefs.PathWithinRoot(idx.rootPath, ctPath); return e == nil }() {
				if rawCT, rerr := readFileCapped(ctx, ctPath, maxContentTypeBytes); rerr == nil {
					sidecar := strings.ToLower(strings.TrimSpace(string(rawCT)))
					if semi := strings.IndexByte(sidecar, ';'); semi >= 0 {
						sidecar = strings.TrimSpace(sidecar[:semi])
					}
					ext = allowedImageExt(sidecar)
				}
			}
		}
		if ext == "" {
			continue
		}
		name, created, werr := writeAssetBytes(assetsDir, prefix, ext, data)
		if werr == nil {
			return name, created, nil
		}
	}
	return "", false, nil
}

// importJellyfinCover downloads an item's Primary cover image from Jellyfin
// strictly read-only (capped at 10 MiB) and writes it into assetsDir.
func importJellyfinCover(ctx context.Context, cli *http.Client, baseURL, token string, jr *JellyfinRecord, assetsDir string) (string, bool, error) {
	if cli == nil || baseURL == "" || jr == nil || jr.ExternalID == "" || jr.PrimaryImageTag == "" || assetsDir == "" {
		return "", false, nil
	}
	u, err := url.Parse(baseURL + "/Items/" + url.PathEscape(jr.ExternalID) + "/Images/Primary")
	if err != nil {
		return "", false, err
	}
	q := u.Query()
	q.Set("maxWidth", "1200")
	q.Set("tag", jr.PrimaryImageTag)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", false, err
	}
	if token != "" {
		req.Header.Set("X-Emby-Token", token)
	}
	resp, err := cli.Do(req)
	if err != nil {
		return "", false, sanitizeNetError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false, fmt.Errorf("migrate: jellyfin cover HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJellyfinCoverBytes+1))
	if err != nil {
		return "", false, err
	}
	if len(data) == 0 || int64(len(data)) > maxJellyfinCoverBytes {
		return "", false, errors.New("migrate: jellyfin cover empty or exceeds 10 MiB")
	}
	ct := http.DetectContentType(data)
	ext := allowedImageExt(ct)
	if ext == "" {
		return "", false, fmt.Errorf("migrate: rejected jellyfin cover content type %s", ct)
	}
	return writeAssetBytes(assetsDir, "cover", ext, data)
}

func readPeachAssetBytes(ctx context.Context, rootPath, srcPath string, maxBytes int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if rootPath != "" {
		if _, err := safefs.PathWithinRoot(rootPath, srcPath); err != nil {
			return nil, err
		}
	}
	linfo, err := os.Lstat(srcPath)
	if err != nil {
		return nil, err
	}
	if linfo.IsDir() {
		return nil, errors.New("migrate: asset path is a directory")
	}
	info := linfo
	if linfo.Mode()&os.ModeSymlink != 0 {
		// Reject symlinks escaping rootPath (already verified above when rootPath != "");
		// also disallow symlinks outright when rootPath is empty.
		if rootPath == "" {
			return nil, safefs.ErrPathEscape
		}
		info, err = os.Stat(srcPath)
		if err != nil {
			return nil, err
		}
		if info.IsDir() {
			return nil, errors.New("migrate: asset symlink target is a directory")
		}
	}
	if info.Size() == 0 || info.Size() > maxBytes {
		return nil, errors.New("migrate: asset empty or exceeds size limit")
	}
	return readFileCapped(ctx, srcPath, maxBytes)
}

func readFileCapped(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var buf bytes.Buffer
	chunk := make([]byte, 64<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		n, rerr := f.Read(chunk)
		if n > 0 {
			total += int64(n)
			if total > maxBytes {
				return nil, errors.New("migrate: file exceeds size limit")
			}
			buf.Write(chunk[:n])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, rerr
		}
	}
	return buf.Bytes(), nil
}

func allowedImageExt(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	default:
		return ""
	}
}

// cropSnapshotCenterCell decodes a 3x3 tiled contact-sheet image and encodes
// its center cell (w/3, h/3, 2w/3, 2h/3) as a JPEG in pure Go.
func cropSnapshotCenterCell(data []byte) ([]byte, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("migrate: decode snapshot sheet: %w", err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 3 || h < 3 {
		return nil, errors.New("migrate: snapshot image too small to crop 3x3 center cell")
	}
	cropRect := image.Rect(b.Min.X+w/3, b.Min.Y+h/3, b.Min.X+(2*w)/3, b.Min.Y+(2*h)/3)
	var cropped image.Image
	if sub, ok := img.(interface {
		SubImage(image.Rectangle) image.Image
	}); ok {
		cropped = sub.SubImage(cropRect)
	} else {
		dst := image.NewRGBA(image.Rect(0, 0, cropRect.Dx(), cropRect.Dy()))
		draw.Draw(dst, dst.Bounds(), img, cropRect.Min, draw.Src)
		cropped = dst
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, cropped, &jpeg.Options{Quality: 90}); err != nil {
		return nil, fmt.Errorf("migrate: encode cropped snapshot: %w", err)
	}
	return out.Bytes(), nil
}

// writeAssetBytes writes data into assetsDir under a flat, content-addressed
// basename (<prefix>-<sha256[:12]><ext>) using an atomic temp-file publish.
// Returns: (basename, createdNew, error).
func writeAssetBytes(assetsDir, prefix, ext string, data []byte) (string, bool, error) {
	sum := sha256.Sum256(data)
	name := prefix + "-" + hex.EncodeToString(sum[:6]) + ext
	if err := os.MkdirAll(assetsDir, 0o700); err != nil {
		return "", false, err
	}
	dst := filepath.Join(assetsDir, name)
	if st, err := os.Stat(dst); err == nil && !st.IsDir() {
		return name, false, nil
	}
	tmp, err := os.CreateTemp(assetsDir, ".momo-imp-*.tmp")
	if err != nil {
		return "", false, err
	}
	tmpPath := tmp.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", false, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", false, err
	}
	if err := tmp.Close(); err != nil {
		return "", false, err
	}
	if err := safefs.LinkOrMoveNoOverwrite(tmpPath, dst); err != nil {
		if errors.Is(err, os.ErrExist) {
			return name, false, nil
		}
		return "", false, err
	}
	cleanupTmp = false
	return name, true, nil
}
