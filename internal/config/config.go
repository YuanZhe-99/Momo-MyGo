// Package config manages Momo MyGo's node configuration and data directory
// layout. It never stores plaintext peer credentials or API tokens.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
)

// DefaultPeerListenAddr is the default TCP bind address for the mTLS 1.3 peer
// listener when remote access is enabled without an explicit override.
const DefaultPeerListenAddr = "0.0.0.0:42891"

// NodeConfig holds persistent per-node settings stored in node.json.
// Notes: RemoteAccessEnabled defaults to false (local-only until explicitly
// enabled by the user).
type NodeConfig struct {
	NodeID              identity.NodeID `json:"nodeId"`
	DisplayName         string          `json:"displayName"`
	RemoteAccessEnabled bool            `json:"remoteAccessEnabled"`
	ListenAddr          string          `json:"listenAddr"`
	PeerListenAddr      string          `json:"peerListenAddr"`
	PrivacyBlur         bool            `json:"privacyBlur"`
	HideTitles          bool            `json:"hideTitles"`
	PlayerInWindow      bool            `json:"playerInWindow"`
}

// DefaultDataDir returns the per-user configuration and database directory for
// Momo MyGo, isolated by profile when non-empty.
// Inputs: profile, optional development or test profile suffix.
// Returns: the absolute path under os.UserConfigDir() or an error.
func DefaultDataDir(profile string) (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: user config dir: %w", err)
	}
	name := "Momo-MyGo"
	if p := sanitizeProfile(profile); p != "" {
		name += "-" + p
	}
	return filepath.Join(base, name), nil
}

// DefaultDisplayName returns a human-friendly node label for this machine.
func DefaultDisplayName() string {
	if host, err := os.Hostname(); err == nil && strings.TrimSpace(host) != "" {
		h := strings.TrimSpace(host)
		if !(runtime.GOOS == "android" && strings.EqualFold(h, "localhost")) {
			return h
		}
	}
	switch runtime.GOOS {
	case "darwin":
		return "This Mac"
	case "android":
		return "Android"
	default:
		return "This PC"
	}
}

// LoadOrCreate reads node.json from dir, or generates and atomically writes a
// new local-only NodeConfig with a fresh NodeID on first boot.
// Inputs: dir, the node's data directory.
// Returns: the loaded or newly persisted NodeConfig, or an error.
// Side effects: creates dir (0700) and node.json (0600) on first boot.
func LoadOrCreate(dir string) (NodeConfig, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return NodeConfig{}, fmt.Errorf("config: create dir: %w", err)
	}
	path := filepath.Join(dir, "node.json")
	b, err := os.ReadFile(path)
	if err == nil {
		var cfg NodeConfig
		if err := json.Unmarshal(b, &cfg); err != nil {
			return NodeConfig{}, fmt.Errorf("config: parse node.json: %w", err)
		}
		if !identity.ValidID(string(cfg.NodeID)) {
			return NodeConfig{}, errors.New("config: invalid nodeId in node.json")
		}
		if cfg.DisplayName == "" {
			cfg.DisplayName = DefaultDisplayName()
		}
		if cfg.ListenAddr == "" {
			cfg.ListenAddr = "127.0.0.1:0"
		}
		if cfg.PeerListenAddr == "" {
			cfg.PeerListenAddr = DefaultPeerListenAddr
		}
		return cfg, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return NodeConfig{}, fmt.Errorf("config: read node.json: %w", err)
	}
	cfg := NodeConfig{
		NodeID:              identity.NewNodeID(),
		DisplayName:         DefaultDisplayName(),
		RemoteAccessEnabled: false,
		ListenAddr:          "127.0.0.1:0",
		PeerListenAddr:      DefaultPeerListenAddr,
	}
	if err := Save(dir, cfg); err != nil {
		return NodeConfig{}, err
	}
	return cfg, nil
}

// Save writes cfg atomically to <dir>/node.json with 0600 permissions.
func Save(dir string, cfg NodeConfig) error {
	if !identity.ValidID(string(cfg.NodeID)) {
		return errors.New("config: invalid nodeId")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := filepath.Join(dir, "node.json.tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, "node.json"))
}

func sanitizeProfile(p string) string {
	p = strings.TrimSpace(p)
	var b strings.Builder
	for _, r := range p {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	return b.String()
}
