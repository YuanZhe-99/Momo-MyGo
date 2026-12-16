package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

func TestLoadOrCreateDefaultsAndPersistence(t *testing.T) {
	dir := t.TempDir()
	cfg, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("LoadOrCreate: %v", err)
	}
	if !identity.ValidID(string(cfg.NodeID)) {
		t.Fatalf("invalid generated NodeID %q", cfg.NodeID)
	}
	if cfg.RemoteAccessEnabled {
		t.Fatal("RemoteAccessEnabled must default to false")
	}
	if cfg.ListenAddr != "127.0.0.1:0" {
		t.Fatalf("ListenAddr = %q, want 127.0.0.1:0", cfg.ListenAddr)
	}

	cfg.PrivacyBlur = true
	if err := Save(dir, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	reloaded, err := LoadOrCreate(dir)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.NodeID != cfg.NodeID || !reloaded.PrivacyBlur {
		t.Fatalf("reloaded config mismatch: %+v vs %+v", reloaded, cfg)
	}
	if _, err := os.Stat(filepath.Join(dir, "node.json")); err != nil {
		t.Fatalf("node.json missing: %v", err)
	}
}
