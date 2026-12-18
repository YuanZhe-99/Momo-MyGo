// Package updater implements Momo MyGo's Ed25519 signed release manifest
// verifier and pre-update SQLite snapshot & automatic rollback guard.
package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/safefs"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	_ "modernc.org/sqlite"
)

// BackupInfo describes one verified 3-database pre-upgrade snapshot directory
// stored under <dataDir>/upgrade-backup-*.
type BackupInfo struct {
	Name       string    `json:"name"`
	Dir        string    `json:"dir"`
	TotalBytes int64     `json:"totalBytes"`
	CreatedAt  time.Time `json:"createdAt"`
}

// ListBackups enumerates valid local upgrade-backup-* directories under dataDir
// containing all three non-empty SQLite files, ordered newest first.
func ListBackups(dataDir string) ([]BackupInfo, error) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []BackupInfo
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "upgrade-backup-") || strings.HasSuffix(e.Name(), ".tmp") || strings.HasSuffix(e.Name(), ".prev") {
			continue
		}
		dir := filepath.Join(dataDir, e.Name())
		var total int64
		var mod time.Time
		ok := true
		for _, dbName := range []string{"catalog.db", "media.db", "userdata.db"} {
			st, serr := os.Stat(filepath.Join(dir, dbName))
			if serr != nil || st.IsDir() || st.Size() == 0 {
				ok = false
				break
			}
			total += st.Size()
			if st.ModTime().After(mod) {
				mod = st.ModTime()
			}
		}
		if ok {
			out = append(out, BackupInfo{Name: e.Name(), Dir: dir, TotalBytes: total, CreatedAt: mod.UTC()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// DeleteBackup permanently deletes a single local upgrade-backup-* snapshot
// directory under dataDir.
// Inputs: dataDir (node data root) and name (single directory basename starting
// with "upgrade-backup-").
// Side effects: removes the snapshot directory via os.RemoveAll after verifying
// strict root containment and rejecting symlinks or traversal segments.
func DeleteBackup(dataDir, name string) error {
	clean := strings.TrimSpace(name)
	if !strings.HasPrefix(clean, "upgrade-backup-") || clean == "upgrade-backup-" ||
		strings.ContainsAny(clean, `/\`) || strings.Contains(clean, "..") || filepath.Base(clean) != clean {
		return errors.New("updater: invalid snapshot name")
	}
	target := filepath.Join(dataDir, clean)
	if _, err := safefs.PathWithinRoot(dataDir, target); err != nil {
		return err
	}
	fi, err := os.Lstat(target)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return errors.New("updater: snapshot target is not a directory")
	}
	return os.RemoveAll(target)
}

// PruneBackups deletes local upgrade-backup-* snapshot directories beyond the
// newest keep entries, returning the number removed and bytes reclaimed.
func PruneBackups(dataDir string, keep int) (int, int64, error) {
	if keep < 0 {
		return 0, 0, errors.New("updater: keep must be >= 0")
	}
	items, err := ListBackups(dataDir)
	if err != nil || len(items) <= keep {
		return 0, 0, err
	}
	deleted := 0
	var freed int64
	for _, it := range items[keep:] {
		if derr := DeleteBackup(dataDir, it.Name); derr != nil {
			return deleted, freed, derr
		}
		deleted++
		freed += it.TotalBytes
	}
	return deleted, freed, nil
}

// ReleaseManifest describes one signed Momo MyGo release artifact.
type ReleaseManifest struct {
	Version    string `json:"version"`
	Platform   string `json:"platform"`
	SHA256     string `json:"sha256"`
	Download   string `json:"download"`
	Notes      string `json:"notes,omitempty"`
	SignatureH string `json:"signatureHex"`
}

// VerifyManifest verifies the Ed25519 signature over the canonical manifest
// payload using pubKey.
func VerifyManifest(m ReleaseManifest, pubKey ed25519.PublicKey) error {
	if len(pubKey) != ed25519.PublicKeySize {
		return errors.New("updater: invalid Ed25519 public key")
	}
	sig, err := hex.DecodeString(m.SignatureH)
	if err != nil || len(sig) != ed25519.SignatureSize {
		return errors.New("updater: invalid signature encoding")
	}
	payload := canonicalPayload(m)
	if !ed25519.Verify(pubKey, payload, sig) {
		return errors.New("updater: manifest signature verification failed")
	}
	return nil
}

// SignManifest signs m with privKey and sets SignatureH (used by release
// tooling and unit tests).
func SignManifest(m *ReleaseManifest, privKey ed25519.PrivateKey) {
	sig := ed25519.Sign(privKey, canonicalPayload(*m))
	m.SignatureH = hex.EncodeToString(sig)
}

func canonicalPayload(m ReleaseManifest) []byte {
	canon := struct {
		Version  string `json:"version"`
		Platform string `json:"platform"`
		SHA256   string `json:"sha256"`
		Download string `json:"download"`
	}{
		Version:  m.Version,
		Platform: m.Platform,
		SHA256:   m.SHA256,
		Download: m.Download,
	}
	b, _ := json.Marshal(canon)
	return b
}

// VerifyArtifactSHA256 computes the SHA-256 of artifactPath and verifies it
// matches wantHex.
func VerifyArtifactSHA256(artifactPath, wantHex string) error {
	f, err := os.Open(artifactPath)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != wantHex {
		return fmt.Errorf("updater: artifact sha256 mismatch (got %s, want %s)", got, wantHex)
	}
	return nil
}

// PrepareSafeUpgrade takes a consistent VACUUM INTO backup of catalog.db,
// media.db, and userdata.db into <dataDir>/upgrade-backup-<fromVersion>/ before
// any update or schema migration runs, staging into a temporary directory first
// so an existing backup is never removed until the new snapshot succeeds.
func PrepareSafeUpgrade(ctx context.Context, store *storage.Store, dataDir, fromVersion string) (string, error) {
	safeVer := sanitizeVersion(fromVersion)
	backupDir := filepath.Join(dataDir, "upgrade-backup-"+safeVer)
	if _, err := safefs.PathWithinRoot(dataDir, backupDir); err != nil {
		return "", fmt.Errorf("updater: invalid version %q: %w", fromVersion, err)
	}
	tmpDir := backupDir + ".tmp"
	_ = os.RemoveAll(tmpDir)
	if err := store.SnapshotAll(ctx, tmpDir); err != nil {
		_ = os.RemoveAll(tmpDir)
		return "", fmt.Errorf("updater: pre-upgrade snapshot failed: %w", err)
	}
	prevDir := backupDir + ".prev"
	_ = os.RemoveAll(prevDir)
	hadPrev := false
	if _, err := os.Stat(backupDir); err == nil {
		if err := os.Rename(backupDir, prevDir); err != nil {
			_ = os.RemoveAll(tmpDir)
			return "", fmt.Errorf("updater: rotate previous backup: %w", err)
		}
		hadPrev = true
	}
	if err := os.Rename(tmpDir, backupDir); err != nil {
		if hadPrev {
			_ = os.Rename(prevDir, backupDir)
		}
		_ = os.RemoveAll(tmpDir)
		return "", fmt.Errorf("updater: publish backup: %w", err)
	}
	if hadPrev {
		_ = os.RemoveAll(prevDir)
	}
	return backupDir, nil
}

func sanitizeVersion(v string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(v) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "unknown"
	}
	return b.String()
}

// RollbackUpgrade restores catalog.db, media.db, and userdata.db from backupDir
// into <dataDir>/db after a failed migration or update health check.
// Inputs: backupDir containing the three snapshot files; dataDir holding db/.
// Returns: nil only when all three files are staged, pass PRAGMA integrity_check,
// and replace the live database files cleanly; otherwise returns an error.
// Notes: caller must close the active *storage.Store before calling RollbackUpgrade.
// All three staged copies are verified with PRAGMA integrity_check before any live
// database file (or its WAL/SHM sidecar) is moved or removed, and existing live
// files are restored if committing any database fails.
func RollbackUpgrade(backupDir, dataDir string) error {
	names := []string{"catalog.db", "media.db", "userdata.db"}
	for _, name := range names {
		src := filepath.Join(backupDir, name)
		st, err := os.Stat(src)
		if err != nil {
			return fmt.Errorf("updater: backup file %s missing or unreadable: %w", name, err)
		}
		if st.IsDir() || st.Size() == 0 {
			return fmt.Errorf("updater: backup file %s is a directory or empty", name)
		}
	}
	dbDir := filepath.Join(dataDir, "db")
	if err := os.MkdirAll(dbDir, 0o700); err != nil {
		return err
	}
	stageDir := filepath.Join(dbDir, ".rollback.tmp")
	if err := os.RemoveAll(stageDir); err != nil {
		return fmt.Errorf("updater: clean rollback staging dir: %w", err)
	}
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		return fmt.Errorf("updater: create rollback staging dir: %w", err)
	}
	defer os.RemoveAll(stageDir)

	for _, name := range names {
		src := filepath.Join(backupDir, name)
		staged := filepath.Join(stageDir, name)
		if err := copyFileTo(src, staged); err != nil {
			return fmt.Errorf("updater: stage %s failed: %w", name, err)
		}
		if err := verifySQLiteIntegrity(staged); err != nil {
			return fmt.Errorf("updater: backup %s failed integrity check: %w", name, err)
		}
	}

	var swapped []struct{ dst, old string }
	revert := func() {
		for i := len(swapped) - 1; i >= 0; i-- {
			_ = os.Remove(swapped[i].dst)
			if swapped[i].old != "" {
				_ = os.Rename(swapped[i].old, swapped[i].dst)
			}
		}
	}
	for _, name := range names {
		staged := filepath.Join(stageDir, name)
		dst := filepath.Join(dbDir, name)
		oldPath := ""
		if _, err := os.Stat(dst); err == nil {
			oldPath = dst + ".pre-rollback"
			_ = os.Remove(oldPath)
			if err := os.Rename(dst, oldPath); err != nil {
				revert()
				return fmt.Errorf("updater: preserve live %s failed: %w", name, err)
			}
		}
		_ = os.Remove(dst + "-wal")
		_ = os.Remove(dst + "-shm")
		if err := os.Rename(staged, dst); err != nil {
			if oldPath != "" {
				_ = os.Rename(oldPath, dst)
			}
			revert()
			return fmt.Errorf("updater: commit restored %s failed: %w", name, err)
		}
		swapped = append(swapped, struct{ dst, old string }{dst, oldPath})
	}
	for _, sw := range swapped {
		if sw.old != "" {
			_ = os.Remove(sw.old)
		}
	}
	return nil
}

// verifySQLiteIntegrity opens path strictly read-only with the pure-Go SQLite
// driver, runs PRAGMA integrity_check, and closes the handle before returning
// so callers on Windows can immediately rename or delete path.
func verifySQLiteIntegrity(path string) error {
	dsn, err := storage.ReadOnlySQLiteDSN(path)
	if err != nil {
		return err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	var res string
	qerr := db.QueryRowContext(context.Background(), "PRAGMA integrity_check;").Scan(&res)
	cerr := db.Close()
	if qerr != nil {
		return qerr
	}
	if cerr != nil {
		return fmt.Errorf("close verification handle: %w", cerr)
	}
	if res != "ok" {
		return errors.New(res)
	}
	return nil
}

func copyFileTo(src, tmp string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// ExportSnapshotToDir writes a verified VACUUM INTO snapshot of catalog.db,
// media.db, and userdata.db into destDir using temporary staging so an existing
// snapshot in destDir is never left half-written.
func ExportSnapshotToDir(ctx context.Context, store *storage.Store, destDir string) error {
	destDir = filepath.Clean(strings.TrimSpace(destDir))
	if destDir == "" {
		return errors.New("updater: destination directory is required")
	}
	return store.SnapshotAll(ctx, destDir)
}
