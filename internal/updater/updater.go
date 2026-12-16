// Package updater implements Momo MyGo's Ed25519 signed release manifest
// verifier and pre-update SQLite snapshot & automatic rollback guard.
package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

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
// any update or schema migration runs.
func PrepareSafeUpgrade(ctx context.Context, store *storage.Store, dataDir, fromVersion string) (string, error) {
	backupDir := filepath.Join(dataDir, "upgrade-backup-"+fromVersion)
	if err := os.RemoveAll(backupDir); err != nil {
		return "", err
	}
	if err := store.SnapshotAll(ctx, backupDir); err != nil {
		return "", fmt.Errorf("updater: pre-upgrade snapshot failed: %w", err)
	}
	return backupDir, nil
}

// RollbackUpgrade restores catalog.db, media.db, and userdata.db from backupDir
// into dataDir after a failed migration or update health check.
// Notes: caller must close the active *storage.Store before calling RollbackUpgrade.
func RollbackUpgrade(backupDir, dataDir string) error {
	for _, name := range []string{"catalog.db", "media.db", "userdata.db"} {
		src := filepath.Join(backupDir, name)
		dst := filepath.Join(dataDir, name)
		if _, err := os.Stat(src); err != nil {
			return fmt.Errorf("updater: backup file %s missing: %w", name, err)
		}
		// Remove stale WAL/SHM sidecars before restoring the clean snapshot.
		_ = os.Remove(dst + "-wal")
		_ = os.Remove(dst + "-shm")
		if err := copyFile(src, dst); err != nil {
			return fmt.Errorf("updater: restore %s failed: %w", name, err)
		}
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".rollback.tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
