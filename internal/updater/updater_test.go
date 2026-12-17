package updater

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

func TestSignedManifestAndSafeUpgradeRollback(t *testing.T) {
	ctx := context.Background()

	// 1. Ed25519 manifest signature & artifact SHA-256 verification.
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	artPath := filepath.Join(t.TempDir(), "momo-v0.1.0.exe")
	artData := []byte("signed-release-binary-payload")
	if err := os.WriteFile(artPath, artData, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(artData)
	m := ReleaseManifest{
		Version:  "0.1.0",
		Platform: "windows/arm64",
		SHA256:   hex.EncodeToString(sum[:]),
		Download: "https://example.invalid/momo-v0.1.0.exe",
	}
	SignManifest(&m, priv)
	if err := VerifyManifest(m, pub); err != nil {
		t.Fatalf("VerifyManifest valid: %v", err)
	}
	if err := VerifyArtifactSHA256(artPath, m.SHA256); err != nil {
		t.Fatalf("VerifyArtifactSHA256 valid: %v", err)
	}
	tampered := m
	tampered.Version = "0.9.9"
	if err := VerifyManifest(tampered, pub); err == nil {
		t.Fatal("expected tampered manifest signature to fail")
	}

	// 2. Pre-upgrade VACUUM INTO snapshot + simulated corruption + RollbackUpgrade.
	dataDir := t.TempDir()
	nodeID := identity.NewNodeID()
	st, err := storage.Open(ctx, dataDir, nodeID, nil)
	if err != nil {
		t.Fatal(err)
	}
	lib, err := st.CreateLibrary(ctx, storage.Library{Name: "BeforeUpgrade", Roots: []string{t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	backupDir, err := PrepareSafeUpgrade(ctx, st, dataDir, "0.0.9")
	if err != nil {
		t.Fatalf("PrepareSafeUpgrade: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Simulate failed migration corrupting the real db/media.db and adding a bad library.
	realMediaDB := filepath.Join(dataDir, "db", "media.db")
	if err := os.WriteFile(realMediaDB, []byte("corrupted-by-failed-migration"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Remove(realMediaDB + "-wal")
	_ = os.Remove(realMediaDB + "-shm")

	if err := RollbackUpgrade(backupDir, dataDir); err != nil {
		t.Fatalf("RollbackUpgrade: %v", err)
	}
	st2, err := storage.Open(ctx, dataDir, nodeID, nil)
	if err != nil {
		t.Fatalf("reopen after rollback: %v", err)
	}
	defer st2.Close()
	libs, err := st2.ListLibraries(ctx)
	if err != nil || len(libs) != 1 || libs[0].LibraryID != lib.LibraryID {
		t.Fatalf("expected restored library BeforeUpgrade, got %+v err=%v", libs, err)
	}
}
