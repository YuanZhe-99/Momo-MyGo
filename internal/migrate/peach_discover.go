package migrate

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
)

const maxPeachConfigBytes = 4 << 20

// PeachProfile describes one user profile present in Peach's ledger.db.
type PeachProfile struct {
	ID        string `json:"id"`
	Kind      string `json:"kind,omitempty"`
	Name      string `json:"name"`
	IsDefault bool   `json:"isDefault"`
}

// PeachLibrary describes one library declared in Peach's config.toml.
type PeachLibrary struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Icon       string   `json:"icon,omitempty"`
	Color      string   `json:"color,omitempty"`
	Policy     string   `json:"policy,omitempty"`
	Stages     []string `json:"stages,omitempty"`
	Roots      []string `json:"roots,omitempty"`
	AssetCount int      `json:"assetCount"`
}

// PeachDiscovery summarizes the contents of a Peach Data folder discovered
// strictly read-only before running a migration preview or apply.
// Notes: CategoryCount reports the sum of PlaylistCount and FolderCategoryCount;
// WatchLaterCount reports items in watch_queue (which forms one list when > 0).
type PeachDiscovery struct {
	RootPath            string            `json:"rootPath"`
	DBPath              string            `json:"dbPath"`
	HasConfig           bool              `json:"hasConfig"`
	HasCovers           bool              `json:"hasCovers"`
	CoverCount          int               `json:"coverCount"`
	FrontCoverCount     int               `json:"frontCoverCount"`
	PosterCount         int               `json:"posterCount"`
	SnapshotCount       int               `json:"snapshotCount"`
	AvatarCount         int               `json:"avatarCount"`
	LogoCount           int               `json:"logoCount,omitempty"`
	AssetCount          int               `json:"assetCount"`
	ExcludedCount       int               `json:"excludedCount"`
	PlaylistCount       int               `json:"playlistCount"`
	WatchLaterCount     int               `json:"watchLaterCount"`
	FolderCategoryCount int               `json:"folderCategoryCount,omitempty"`
	CategoryCount       int               `json:"categoryCount"`
	FavoritesCount      int               `json:"favoritesCount"`
	SavedFilterCount    int               `json:"savedFilterCount,omitempty"`
	EntityFavoriteCount int               `json:"entityFavoriteCount,omitempty"`
	QualityGoalCount    int               `json:"qualityGoalCount,omitempty"`
	WantItemCount       int               `json:"wantItemCount,omitempty"`
	DefaultProfileID    string            `json:"defaultProfileId,omitempty"`
	Profiles            []PeachProfile    `json:"profiles"`
	Libraries           []PeachLibrary    `json:"libraries"`
	SuggestedMappings   map[string]string `json:"suggestedMappings"`
	Warnings            []string          `json:"warnings,omitempty"`
}

type peachStorageRoot struct {
	ID        string
	LibraryID string
	Location  string
	Root      string
	Mount     string
	Cost      int
	Transport string
}

type peachConfig struct {
	hasConfig         bool
	directories       map[string]string // only allowlisted keys: database, generated, sources
	libraries         map[string]*PeachLibrary
	storageRoots      []peachStorageRoot
	locations         map[string]string // legacy [media.locations]
	mounts            map[string]string // legacy [media.mounts]
	suggestedMappings map[string]string
	warnings          []string
}

type peachLayout struct {
	rootPath     string // empty when caller passed a standalone .db file
	dbPath       string
	generatedDir string
	sourcesDir   string
	config       peachConfig
	warnings     []string
}

// ignoredPeachGeneratedDirs lists derived/cache directories inside generated/
// that Momo MyGo must never scan or import.
var ignoredPeachGeneratedDirs = map[string]bool{
	"organize-backups": true,
	"transcodes":       true,
	"stream-segments":  true,
	"provider-cache":   true,
	"timeline":         true,
	"photo-thumbs":     true,
	"follow-assets":    true,
	"sample-cache":     true,
}

// DiscoverPeach inspects a Peach Data root folder, database/ subdirectory, or
// direct ledger.db file strictly read-only via a WAL-safe temp snapshot and
// returns a pre-scan summary for the Import UI.
// Inputs: ctx for cancellation, inputPath to the Peach Data folder or DB file.
// Returns: PeachDiscovery summary or an error.
// Notes: strictly ignores secrets/, [tunnel].token, ledger.pre-*.db*,
// config.previous.toml, config.pre-media-identity.toml, logs/, tools/, review/,
// .user-cover-originals/, and temporary/rule/lock/provenance sidecars.
func DiscoverPeach(ctx context.Context, inputPath string) (PeachDiscovery, error) {
	if err := ctx.Err(); err != nil {
		return PeachDiscovery{}, err
	}
	layout, err := resolvePeachLayout(inputPath)
	if err != nil {
		return PeachDiscovery{}, err
	}

	disc := PeachDiscovery{
		RootPath:          layout.rootPath,
		DBPath:            layout.dbPath,
		HasConfig:         layout.config.hasConfig,
		Profiles:          []PeachProfile{},
		Libraries:         layout.config.sortedLibraries(),
		SuggestedMappings: cloneStringMap(layout.config.suggestedMappings),
		Warnings:          append([]string(nil), layout.warnings...),
	}

	if layout.generatedDir != "" {
		idx, idxErr := buildPeachAssetIndex(ctx, layout.rootPath, layout.generatedDir)
		if idxErr != nil {
			if ctx.Err() != nil {
				return PeachDiscovery{}, ctx.Err()
			}
			disc.Warnings = append(disc.Warnings, "asset_scan_incomplete")
		} else {
			disc.CoverCount = idx.coverCount
			disc.FrontCoverCount = idx.frontCoverCount
			disc.PosterCount = idx.posterCount
			disc.AvatarCount = idx.avatarCount
			disc.LogoCount = idx.logoCount
			disc.HasCovers = idx.coverCount > 0 || idx.frontCoverCount > 0 || len(idx.coverThumbs) > 0
			snapCount, snapErr := countPeachSnapshots(ctx, layout.rootPath, idx.snapshotsDir)
			if snapErr != nil {
				if ctx.Err() != nil {
					return PeachDiscovery{}, ctx.Err()
				}
				disc.Warnings = append(disc.Warnings, "snapshot_scan_incomplete")
			} else {
				disc.SnapshotCount = snapCount
			}
		}
	}

	db, cleanup, err := openPeachSnapshot(ctx, layout.dbPath)
	if err != nil {
		return PeachDiscovery{}, err
	}
	defer cleanup()

	stats, err := readPeachDiscoveryStats(ctx, db, &layout.config)
	if err != nil {
		return PeachDiscovery{}, err
	}
	disc.Profiles = stats.profiles
	disc.DefaultProfileID = stats.defaultProfileID
	disc.AssetCount = stats.activeAssets
	disc.ExcludedCount = stats.excludedAssets
	disc.PlaylistCount = stats.playlistCount
	disc.WatchLaterCount = stats.watchLaterCount
	disc.FolderCategoryCount = stats.folderCategoryCount
	disc.CategoryCount = stats.playlistCount + stats.folderCategoryCount
	disc.FavoritesCount = stats.favoritesCount
	disc.SavedFilterCount = stats.savedFilterCount
	disc.EntityFavoriteCount = stats.entityFavoriteCount
	disc.QualityGoalCount = stats.qualityGoalCount
	disc.WantItemCount = stats.wantItemCount

	for i := range disc.Libraries {
		disc.Libraries[i].AssetCount = stats.assetsByLibrary[disc.Libraries[i].ID]
	}
	return disc, nil
}

// resolvePeachLayout normalizes a caller-supplied Peach Data folder, database/
// subdirectory, or direct SQLite file path into safe, validated sub-paths.
func resolvePeachLayout(inputPath string) (peachLayout, error) {
	raw := filepath.Clean(stripWindowsLongPrefix(strings.TrimSpace(inputPath)))
	if raw == "" || raw == "." {
		return peachLayout{}, ErrPeachDBNotFound
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return peachLayout{}, fmt.Errorf("migrate: resolve peach path: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return peachLayout{}, &Error{Code: ErrPeachDBNotFound.Code, Message: ErrPeachDBNotFound.Message, Err: err}
		}
		return peachLayout{}, fmt.Errorf("migrate: stat peach path: %w", err)
	}

	var lay peachLayout
	if !info.IsDir() {
		lay.dbPath = abs
		parent := filepath.Dir(abs)
		if strings.EqualFold(filepath.Base(parent), "database") && strings.EqualFold(filepath.Base(abs), "ledger.db") {
			grand := filepath.Dir(parent)
			if grand != parent {
				lay.rootPath = grand
			}
		}
		if lay.rootPath != "" {
			populatePeachRoot(&lay, true)
		} else {
			lay.config = newEmptyPeachConfig()
		}
		return lay, nil
	}

	// Directory input: check for Peach Data root (database/ledger.db or config.toml)
	// before falling back to a direct database/ directory containing ledger.db.
	hasDefaultDB := fileExistsNonDir(filepath.Join(abs, "database", "ledger.db"))
	hasConfig := fileExistsNonDir(filepath.Join(abs, "config.toml"))
	hasDirectDB := fileExistsNonDir(filepath.Join(abs, "ledger.db"))

	if hasDefaultDB || hasConfig {
		lay.rootPath = abs
		populatePeachRoot(&lay, false)
	} else if hasDirectDB {
		lay.dbPath = filepath.Join(abs, "ledger.db")
		parent := filepath.Dir(abs)
		if parent != abs && (strings.EqualFold(filepath.Base(abs), "database") ||
			fileExistsNonDir(filepath.Join(parent, "config.toml")) ||
			dirExists(filepath.Join(parent, "generated"))) {
			lay.rootPath = parent
			populatePeachRoot(&lay, true)
		} else {
			lay.config = newEmptyPeachConfig()
		}
	} else {
		return peachLayout{}, ErrPeachDBNotFound
	}

	if lay.dbPath == "" || !fileExistsNonDir(lay.dbPath) {
		return peachLayout{}, ErrPeachDBNotFound
	}
	if lay.rootPath != "" {
		if _, err := safefs.PathWithinRoot(lay.rootPath, lay.dbPath); err != nil {
			return peachLayout{}, ErrPeachDBNotFound
		}
	}
	return lay, nil
}

func populatePeachRoot(lay *peachLayout, preserveDBPath bool) {
	lay.config = newEmptyPeachConfig()
	cfgPath := filepath.Join(lay.rootPath, "config.toml")
	if fileExistsNonDir(cfgPath) {
		if safeCfg, err := safefs.PathWithinRoot(lay.rootPath, cfgPath); err == nil {
			cfg, err := parsePeachConfigTOML(safeCfg)
			if err != nil {
				lay.warnings = append(lay.warnings, "config_toml_unreadable")
			} else {
				lay.config = cfg
				lay.warnings = append(lay.warnings, cfg.warnings...)
			}
		} else {
			lay.warnings = append(lay.warnings, "config_toml_rejected")
		}
	}

	defaultDBDir := filepath.Join(lay.rootPath, "database")
	defaultGenDir := filepath.Join(lay.rootPath, "generated")
	defaultSrcDir := filepath.Join(lay.rootPath, "sources")

	dbDir := defaultDBDir
	if raw, ok := lay.config.directories["database"]; ok {
		resolved, valid := resolveSafePeachSubdir(lay.rootPath, raw, defaultDBDir)
		if !valid {
			lay.warnings = append(lay.warnings, "config_directory_rejected:database")
		}
		dbDir = resolved
	}
	if !preserveDBPath {
		lay.dbPath = filepath.Join(dbDir, "ledger.db")
	}

	genDir := defaultGenDir
	if raw, ok := lay.config.directories["generated"]; ok {
		resolved, valid := resolveSafePeachSubdir(lay.rootPath, raw, defaultGenDir)
		if !valid {
			lay.warnings = append(lay.warnings, "config_directory_rejected:generated")
		}
		genDir = resolved
	}
	if dirExists(genDir) {
		if safeGen, err := safefs.PathWithinRoot(lay.rootPath, genDir); err == nil {
			lay.generatedDir = safeGen
		} else {
			lay.warnings = append(lay.warnings, "config_directory_rejected:generated")
		}
	}

	srcDir := defaultSrcDir
	if raw, ok := lay.config.directories["sources"]; ok {
		resolved, valid := resolveSafePeachSubdir(lay.rootPath, raw, defaultSrcDir)
		if !valid {
			lay.warnings = append(lay.warnings, "config_directory_rejected:sources")
		}
		srcDir = resolved
	}
	if dirExists(srcDir) {
		if safeSrc, err := safefs.PathWithinRoot(lay.rootPath, srcDir); err == nil {
			lay.sourcesDir = safeSrc
		} else {
			lay.warnings = append(lay.warnings, "config_directory_rejected:sources")
		}
	}
}

// resolveSafePeachSubdir resolves a [directories] entry from config.toml strictly
// beneath root, rejecting absolute paths, drive-letter paths, '..' segments,
// symlink escapes, and any path pointing into secrets/.
func resolveSafePeachSubdir(root, raw, fallback string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback, true
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) || filepath.IsAbs(trimmed) || hasWindowsDrivePrefix(trimmed) {
		return fallback, false
	}
	slashed := strings.ReplaceAll(trimmed, `\`, "/")
	parts := strings.Split(slashed, "/")
	for _, seg := range parts {
		if seg == ".." {
			return fallback, false
		}
		if strings.EqualFold(seg, "secrets") {
			return fallback, false
		}
	}
	cand := filepath.Join(root, filepath.FromSlash(slashed))
	safe, err := safefs.PathWithinRoot(root, cand)
	if err != nil {
		return fallback, false
	}
	return safe, true
}

func hasWindowsDrivePrefix(p string) bool {
	if len(p) < 2 || p[1] != ':' {
		return false
	}
	c := p[0]
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func newEmptyPeachConfig() peachConfig {
	return peachConfig{
		directories:       map[string]string{},
		libraries:         map[string]*PeachLibrary{},
		locations:         map[string]string{},
		mounts:            map[string]string{},
		suggestedMappings: map[string]string{},
	}
}

func (c *peachConfig) finalize() {
	// Sort storage roots deterministically: longest normalized root prefix first.
	sort.Slice(c.storageRoots, func(i, j int) bool {
		li := len(normSlashPath(c.storageRoots[i].Root))
		lj := len(normSlashPath(c.storageRoots[j].Root))
		if li != lj {
			return li > lj
		}
		return c.storageRoots[i].ID < c.storageRoots[j].ID
	})

	for _, sr := range c.storageRoots {
		if sr.LibraryID != "" && sr.Root != "" {
			lib := c.ensureLibrary(sr.LibraryID)
			lib.Roots = appendUniqueString(lib.Roots, sr.Root)
		}
		if sr.Root != "" && sr.Mount != "" && !strings.EqualFold(normSlashPath(sr.Root), normSlashPath(sr.Mount)) {
			if _, exists := c.suggestedMappings[sr.Root]; !exists {
				c.suggestedMappings[sr.Root] = sr.Mount
			}
		}
	}

	locKeys := make([]string, 0, len(c.locations))
	for k := range c.locations {
		locKeys = append(locKeys, k)
	}
	sort.Strings(locKeys)
	for _, loc := range locKeys {
		root := strings.TrimSpace(c.locations[loc])
		mount := strings.TrimSpace(c.mounts[loc])
		if root != "" && mount != "" && !strings.EqualFold(normSlashPath(root), normSlashPath(mount)) {
			if _, exists := c.suggestedMappings[root]; !exists {
				c.suggestedMappings[root] = mount
			}
		}
	}
}

func (c *peachConfig) ensureLibrary(id string) *PeachLibrary {
	if lib, ok := c.libraries[id]; ok {
		return lib
	}
	lib := &PeachLibrary{ID: id, Name: id}
	c.libraries[id] = lib
	return lib
}

func (c *peachConfig) sortedLibraries() []PeachLibrary {
	if len(c.libraries) == 0 {
		return []PeachLibrary{}
	}
	out := make([]PeachLibrary, 0, len(c.libraries))
	for _, lib := range c.libraries {
		out = append(out, *lib)
	}
	sort.Slice(out, func(i, j int) bool {
		if !strings.EqualFold(out[i].Name, out[j].Name) {
			return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

func (c *peachConfig) resolveLibraryID(location, filePath string) string {
	normPath := normSlashPath(filePath)
	// First pass: storage root matching both location (when set) and root prefix.
	for _, sr := range c.storageRoots {
		if sr.LibraryID == "" || sr.Root == "" {
			continue
		}
		if sr.Location != "" && location != "" && !strings.EqualFold(sr.Location, location) {
			continue
		}
		nr := normSlashPath(sr.Root)
		if nr != "" && (normPath == nr || strings.HasPrefix(normPath, nr+"/")) {
			return sr.LibraryID
		}
	}
	// Second pass: unique storage root matching location.
	if location != "" {
		var found string
		for _, sr := range c.storageRoots {
			if sr.LibraryID != "" && strings.EqualFold(sr.Location, location) {
				if found != "" && found != sr.LibraryID {
					found = ""
					break
				}
				found = sr.LibraryID
			}
		}
		if found != "" {
			return found
		}
		if _, ok := c.libraries[location]; ok {
			return location
		}
	}
	return strings.TrimSpace(location)
}

// normalizeAssetPath rewrites Peach's Windows-format asset.path using
// config.toml storage_roots or legacy locations+mounts when a mount is set.
func (c *peachConfig) normalizeAssetPath(location, filePath string) string {
	raw := strings.TrimSpace(filePath)
	if raw == "" {
		return ""
	}
	normPath := normSlashPath(raw)
	for _, sr := range c.storageRoots {
		if sr.Mount == "" || sr.Root == "" {
			continue
		}
		if sr.Location != "" && location != "" && !strings.EqualFold(sr.Location, location) {
			continue
		}
		nr := normSlashPath(sr.Root)
		if nr != "" && (normPath == nr || strings.HasPrefix(normPath, nr+"/")) {
			rel := strings.TrimPrefix(normPath, nr)
			rel = strings.TrimPrefix(rel, "/")
			mount := strings.TrimRight(strings.ReplaceAll(sr.Mount, `\`, "/"), "/")
			if rel == "" {
				return mount
			}
			// Preserve original tail casing when byte length matches prefix.
			rawSlash := strings.ReplaceAll(raw, `\`, "/")
			rawPrefix := strings.TrimRight(strings.ReplaceAll(strings.TrimSpace(sr.Root), `\`, "/"), "/")
			if len(rawSlash) >= len(rawPrefix) && strings.EqualFold(rawSlash[:len(rawPrefix)], rawPrefix) {
				origRel := strings.TrimPrefix(rawSlash[len(rawPrefix):], "/")
				return mount + "/" + origRel
			}
			return mount + "/" + rel
		}
	}
	if location != "" {
		if mount := strings.TrimSpace(c.mounts[location]); mount != "" {
			mountSlash := strings.TrimRight(strings.ReplaceAll(mount, `\`, "/"), "/")
			if root := strings.TrimSpace(c.locations[location]); root != "" {
				nr := normSlashPath(root)
				if nr != "" && (normPath == nr || strings.HasPrefix(normPath, nr+"/")) {
					rawSlash := strings.ReplaceAll(raw, `\`, "/")
					rawPrefix := strings.TrimRight(strings.ReplaceAll(root, `\`, "/"), "/")
					if len(rawSlash) >= len(rawPrefix) && strings.EqualFold(rawSlash[:len(rawPrefix)], rawPrefix) {
						origRel := strings.TrimPrefix(rawSlash[len(rawPrefix):], "/")
						return mountSlash + "/" + origRel
					}
					rel := strings.TrimPrefix(strings.TrimPrefix(normPath, nr), "/")
					return mountSlash + "/" + rel
				}
			} else if !hasWindowsDrivePrefix(raw) && !strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, `\`) {
				return mountSlash + "/" + strings.TrimPrefix(strings.ReplaceAll(raw, `\`, "/"), "/")
			}
		}
	}
	return raw
}

// parsePeachConfigTOML parses ONLY the non-secret allowlisted sections of
// Peach's config.toml without any external TOML dependency. Lines inside any
// other section (including [tunnel], [secrets], etc.) are skipped immediately
// and never stored, parsed, or echoed in warnings or errors.
func parsePeachConfigTOML(path string) (peachConfig, error) {
	cfg := newEmptyPeachConfig()
	f, err := os.Open(path)
	if err != nil {
		return cfg, err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, maxPeachConfigBytes+1))
	if err != nil {
		return cfg, err
	}
	if len(data) > maxPeachConfigBytes {
		return cfg, errors.New("migrate: config.toml exceeds size limit")
	}
	if !utf8.Valid(data) {
		return cfg, errors.New("migrate: config.toml is not valid UTF-8")
	}
	text := strings.TrimPrefix(string(data), "\xef\xbb\xbf")
	cfg.hasConfig = true

	rootsByID := map[string]*peachStorageRoot{}
	ensureRoot := func(id string) *peachStorageRoot {
		if r, ok := rootsByID[id]; ok {
			return r
		}
		r := &peachStorageRoot{ID: id}
		rootsByID[id] = r
		return r
	}

	var section []string
	allowed := false
	warned := false
	addWarn := func() {
		if !warned {
			cfg.warnings = append(cfg.warnings, "config_toml_partial_parse")
			warned = true
		}
	}

	scanner := bufio.NewScanner(strings.NewReader(text))
	scanner.Buffer(make([]byte, 0, 16<<10), 256<<10)

	var pendingLine string
	for scanner.Scan() {
		line := scanner.Text()
		if pendingLine != "" {
			pendingLine += "\n" + line
			if !tomlValueIncomplete(pendingLine) {
				if allowed {
					k, v, ok := splitTOMLKeyValue(pendingLine)
					if !ok || !applyPeachConfigKV(&cfg, ensureRoot, section, k, v) {
						addWarn()
					}
				}
				pendingLine = ""
			} else if len(pendingLine) > 64<<10 {
				pendingLine = ""
				addWarn()
			}
			continue
		}

		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "[[") {
			// Array-of-tables headers are not in Peach's allowlisted sections.
			section = nil
			allowed = false
			continue
		}
		if strings.HasPrefix(trimmed, "[") {
			hdr, ok := parseTOMLTableHeader(trimmed)
			if !ok {
				section = nil
				allowed = false
				continue
			}
			section = hdr
			allowed = isAllowedPeachConfigSection(section)
			if allowed && len(section) == 3 && section[0] == "media" && section[1] == "library_catalog" {
				cfg.ensureLibrary(section[2])
			}
			continue
		}
		if !allowed {
			// Strictly skip lines outside allowlisted sections (e.g. [tunnel].token).
			continue
		}
		if tomlValueIncomplete(trimmed) {
			pendingLine = trimmed
			continue
		}
		k, v, ok := splitTOMLKeyValue(trimmed)
		if !ok {
			addWarn()
			continue
		}
		if !applyPeachConfigKV(&cfg, ensureRoot, section, k, v) {
			// Ignore unrecognized keys silently in allowed sections so forward-compat
			// fields in newer Peach configs never fail or warn unnecessarily.
			_ = k
		}
	}

	for _, r := range rootsByID {
		cfg.storageRoots = append(cfg.storageRoots, *r)
	}
	cfg.finalize()
	return cfg, nil
}

func isAllowedPeachConfigSection(sec []string) bool {
	if len(sec) == 1 && sec[0] == "directories" {
		return true
	}
	if len(sec) == 2 && sec[0] == "media" {
		switch sec[1] {
		case "locations", "mounts", "libraries":
			return true
		}
	}
	if len(sec) == 3 && sec[0] == "media" && sec[2] != "" {
		switch sec[1] {
		case "library_catalog", "storage_roots", "libraries":
			return true
		}
	}
	return false
}

func applyPeachConfigKV(cfg *peachConfig, ensureRoot func(string) *peachStorageRoot, sec []string, key, rawVal string) bool {
	val := strings.TrimSpace(stripTOMLComment(rawVal))
	if key == "" || val == "" {
		return false
	}
	switch {
	case len(sec) == 1 && sec[0] == "directories":
		switch key {
		case "database", "generated", "sources":
			if s, ok := parseTOMLString(val); ok {
				cfg.directories[key] = s
				return true
			}
		}
		return false

	case len(sec) == 3 && sec[0] == "media" && sec[1] == "library_catalog":
		lib := cfg.ensureLibrary(sec[2])
		switch key {
		case "name":
			if s, ok := parseTOMLString(val); ok && strings.TrimSpace(s) != "" {
				lib.Name = strings.TrimSpace(s)
				return true
			}
		case "icon":
			if s, ok := parseTOMLString(val); ok {
				lib.Icon = s
				return true
			}
		case "color":
			if s, ok := parseTOMLString(val); ok {
				lib.Color = s
				return true
			}
		case "policy":
			if s, ok := parseTOMLString(val); ok {
				lib.Policy = s
				return true
			}
		case "stages":
			if arr, ok := parseTOMLStringArray(val); ok {
				lib.Stages = arr
				return true
			}
		}
		return false

	case len(sec) == 3 && sec[0] == "media" && sec[1] == "storage_roots":
		sr := ensureRoot(sec[2])
		switch key {
		case "library_id":
			if s, ok := parseTOMLString(val); ok {
				sr.LibraryID = strings.TrimSpace(s)
				return true
			}
		case "location":
			if s, ok := parseTOMLString(val); ok {
				sr.Location = strings.TrimSpace(s)
				return true
			}
		case "root":
			if s, ok := parseTOMLString(val); ok {
				sr.Root = strings.TrimSpace(s)
				return true
			}
		case "mount":
			if s, ok := parseTOMLString(val); ok {
				sr.Mount = strings.TrimSpace(s)
				return true
			}
		case "transport":
			if s, ok := parseTOMLString(val); ok {
				sr.Transport = strings.TrimSpace(s)
				return true
			}
		case "cost":
			cleaned := strings.ReplaceAll(val, "_", "")
			if n, err := strconv.Atoi(cleaned); err == nil {
				sr.Cost = n
				return true
			}
		}
		return false

	case len(sec) == 2 && sec[0] == "media" && sec[1] == "locations":
		if s, ok := parseTOMLString(val); ok {
			cfg.locations[key] = strings.TrimSpace(s)
			return true
		}
		return false

	case len(sec) == 2 && sec[0] == "media" && sec[1] == "mounts":
		if s, ok := parseTOMLString(val); ok {
			cfg.mounts[key] = strings.TrimSpace(s)
			return true
		}
		return false

	case len(sec) == 2 && sec[0] == "media" && sec[1] == "libraries":
		if s, ok := parseTOMLString(val); ok && strings.TrimSpace(s) != "" {
			lib := cfg.ensureLibrary(key)
			if lib.Name == lib.ID {
				lib.Name = strings.TrimSpace(s)
			}
			return true
		}
		return false

	case len(sec) == 3 && sec[0] == "media" && sec[1] == "libraries":
		lib := cfg.ensureLibrary(sec[2])
		if key == "name" {
			if s, ok := parseTOMLString(val); ok && strings.TrimSpace(s) != "" {
				lib.Name = strings.TrimSpace(s)
				return true
			}
		}
		return false
	}
	return false
}

func parseTOMLTableHeader(trimmed string) ([]string, bool) {
	if !strings.HasPrefix(trimmed, "[") {
		return nil, false
	}
	var parts []string
	var cur strings.Builder
	inQuote := byte(0)
	escaped := false
	closed := false
	quotedSeg := false
	for i := 1; i < len(trimmed); i++ {
		c := trimmed[i]
		if inQuote != 0 {
			if inQuote == '"' && escaped {
				cur.WriteByte(c)
				escaped = false
				continue
			}
			if inQuote == '"' && c == '\\' {
				escaped = true
				continue
			}
			if c == inQuote {
				inQuote = 0
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
			quotedSeg = true
		case '.':
			seg := cur.String()
			if !quotedSeg {
				seg = strings.TrimSpace(seg)
			}
			if seg == "" && !quotedSeg {
				return nil, false
			}
			parts = append(parts, seg)
			cur.Reset()
			quotedSeg = false
		case ']':
			seg := cur.String()
			if !quotedSeg {
				seg = strings.TrimSpace(seg)
			}
			if seg == "" && !quotedSeg {
				return nil, false
			}
			parts = append(parts, seg)
			rest := strings.TrimSpace(trimmed[i+1:])
			if rest != "" && !strings.HasPrefix(rest, "#") {
				return nil, false
			}
			closed = true
			i = len(trimmed)
		default:
			cur.WriteByte(c)
		}
	}
	if !closed || len(parts) == 0 {
		return nil, false
	}
	return parts, true
}

func splitTOMLKeyValue(line string) (string, string, bool) {
	inQuote := byte(0)
	escaped := false
	eqIdx := -1
	for i := 0; i < len(line); i++ {
		c := line[i]
		if inQuote != 0 {
			if inQuote == '"' && escaped {
				escaped = false
				continue
			}
			if inQuote == '"' && c == '\\' {
				escaped = true
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
			continue
		}
		if c == '#' {
			return "", "", false
		}
		if c == '=' {
			eqIdx = i
			break
		}
	}
	if eqIdx <= 0 {
		return "", "", false
	}
	rawKey := strings.TrimSpace(line[:eqIdx])
	if rawKey == "" {
		return "", "", false
	}
	key := rawKey
	if strings.HasPrefix(rawKey, `"`) || strings.HasPrefix(rawKey, `'`) {
		s, ok := parseTOMLString(rawKey)
		if !ok {
			return "", "", false
		}
		key = s
	}
	return key, strings.TrimSpace(line[eqIdx+1:]), true
}

func tomlValueIncomplete(line string) bool {
	_, val, ok := splitTOMLKeyValue(line)
	if !ok {
		return false
	}
	if strings.HasPrefix(val, `"""`) {
		return !strings.Contains(val[3:], `"""`)
	}
	if strings.HasPrefix(val, `'''`) {
		return !strings.Contains(val[3:], `'''`)
	}
	if !strings.HasPrefix(val, "[") {
		return false
	}
	depth := 0
	inQuote := byte(0)
	escaped := false
	for i := 0; i < len(val); i++ {
		c := val[i]
		if inQuote != 0 {
			if inQuote == '"' && escaped {
				escaped = false
				continue
			}
			if inQuote == '"' && c == '\\' {
				escaped = true
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '#' {
			// Skip until end of line inside multiline array.
			for i < len(val) && val[i] != '\n' {
				i++
			}
			continue
		}
		switch c {
		case '"', '\'':
			inQuote = c
		case '[':
			depth++
		case ']':
			depth--
			if depth <= 0 {
				return false
			}
		}
	}
	return depth > 0
}

func stripTOMLComment(val string) string {
	if strings.HasPrefix(val, `"""`) || strings.HasPrefix(val, `'''`) {
		delim := val[:3]
		if end := strings.Index(val[3:], delim); end >= 0 {
			return val[:3+end+3]
		}
		return val
	}
	var out strings.Builder
	inQuote := byte(0)
	escaped := false
	for i := 0; i < len(val); i++ {
		c := val[i]
		if inQuote != 0 {
			out.WriteByte(c)
			if inQuote == '"' && escaped {
				escaped = false
				continue
			}
			if inQuote == '"' && c == '\\' {
				escaped = true
				continue
			}
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		if c == '#' {
			for i < len(val) && val[i] != '\n' {
				i++
			}
			if i < len(val) {
				out.WriteByte('\n')
			}
			continue
		}
		if c == '"' || c == '\'' {
			inQuote = c
		}
		out.WriteByte(c)
	}
	return out.String()
}

func parseTOMLString(val string) (string, bool) {
	if len(val) >= 6 && strings.HasPrefix(val, `"""`) && strings.HasSuffix(val, `"""`) {
		inner := strings.TrimPrefix(strings.TrimPrefix(val[3:len(val)-3], "\r\n"), "\n")
		return unescapeTOMLBasic(inner)
	}
	if len(val) >= 6 && strings.HasPrefix(val, `'''`) && strings.HasSuffix(val, `'''`) {
		inner := strings.TrimPrefix(strings.TrimPrefix(val[3:len(val)-3], "\r\n"), "\n")
		return inner, true
	}
	if len(val) >= 2 && val[0] == '\'' && val[len(val)-1] == '\'' {
		return val[1 : len(val)-1], true
	}
	if len(val) >= 2 && val[0] == '"' && val[len(val)-1] == '"' {
		return unescapeTOMLBasic(val[1 : len(val)-1])
	}
	return "", false
}

func unescapeTOMLBasic(s string) (string, bool) {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' {
			b.WriteByte(s[i])
			continue
		}
		if i+1 >= len(s) {
			return "", false
		}
		i++
		switch s[i] {
		case '"':
			b.WriteByte('"')
		case '\\':
			b.WriteByte('\\')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			if i+4 >= len(s) {
				return "", false
			}
			v, err := strconv.ParseUint(s[i+1:i+5], 16, 32)
			if err != nil {
				return "", false
			}
			b.WriteRune(rune(v))
			i += 4
		case 'U':
			if i+8 >= len(s) {
				return "", false
			}
			v, err := strconv.ParseUint(s[i+1:i+9], 16, 32)
			if err != nil {
				return "", false
			}
			b.WriteRune(rune(v))
			i += 8
		default:
			return "", false
		}
	}
	return b.String(), true
}

func parseTOMLStringArray(val string) ([]string, bool) {
	if !strings.HasPrefix(val, "[") || !strings.HasSuffix(val, "]") {
		return nil, false
	}
	inner := strings.TrimSpace(val[1 : len(val)-1])
	if inner == "" {
		return nil, true
	}
	var items []string
	i := 0
	for i < len(inner) {
		for i < len(inner) && (inner[i] == ' ' || inner[i] == '\t' || inner[i] == '\r' || inner[i] == '\n' || inner[i] == ',') {
			i++
		}
		if i >= len(inner) {
			break
		}
		if inner[i] != '"' && inner[i] != '\'' {
			return nil, false
		}
		q := inner[i]
		start := i
		i++
		escaped := false
		for i < len(inner) {
			c := inner[i]
			if q == '"' && escaped {
				escaped = false
				i++
				continue
			}
			if q == '"' && c == '\\' {
				escaped = true
				i++
				continue
			}
			if c == q {
				i++
				break
			}
			i++
		}
		s, ok := parseTOMLString(inner[start:i])
		if !ok {
			return nil, false
		}
		items = append(items, s)
	}
	return items, true
}

func countPeachSnapshots(ctx context.Context, rootPath, snapshotsDir string) (int, error) {
	if snapshotsDir == "" || !dirExists(snapshotsDir) {
		return 0, nil
	}
	if rootPath != "" {
		if _, err := safefs.PathWithinRoot(rootPath, snapshotsDir); err != nil {
			return 0, nil
		}
	}
	count := 0
	err := filepath.WalkDir(snapshotsDir, func(p string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		if err != nil {
			return nil
		}
		name := d.Name()
		if p != snapshotsDir && (strings.HasPrefix(name, ".") || isIgnoredPeachFilename(name)) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if rootPath != "" {
				if _, werr := safefs.PathWithinRoot(rootPath, p); werr != nil {
					if d.IsDir() {
						return filepath.SkipDir
					}
					return nil
				}
			}
		}
		if !d.IsDir() && imageExtRank(filepath.Ext(name)) > 0 {
			count++
		}
		return nil
	})
	return count, err
}

func isIgnoredPeachFilename(name string) bool {
	low := strings.ToLower(name)
	if strings.HasPrefix(low, ".") ||
		strings.HasPrefix(low, "ledger.pre-") ||
		low == "config.previous.toml" ||
		low == "config.pre-media-identity.toml" ||
		strings.HasSuffix(low, ".rule") ||
		strings.HasSuffix(low, ".lock") ||
		strings.HasSuffix(low, ".provenance.json") ||
		strings.HasSuffix(low, ".face.json") ||
		strings.HasSuffix(low, ".scraping.json") ||
		strings.HasSuffix(low, ".img.ct") ||
		strings.HasSuffix(low, ".nfo") ||
		strings.Contains(low, ".tmp") {
		return true
	}
	return false
}

func fileExistsNonDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func dirExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

func cloneStringMap(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func appendUniqueString(dst []string, v string) []string {
	for _, existing := range dst {
		if existing == v {
			return dst
		}
	}
	return append(dst, v)
}
