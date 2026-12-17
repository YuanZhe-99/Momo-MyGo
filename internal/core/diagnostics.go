package core

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
	"github.com/YuanZhe-99/Momo-MyGo/internal/updater"
	"github.com/YuanZhe-99/Momo-MyGo/internal/version"
)

// DiagnosticsBundle is a strictly redacted technical health report safe to
// inspect or export. It never contains tokens, private disk paths, or media titles.
type DiagnosticsBundle struct {
	GeneratedAt     time.Time        `json:"generatedAt"`
	ProductVersion  string           `json:"productVersion"`
	ProtocolVersion int              `json:"protocolVersion"`
	Platform        string           `json:"platform"`
	Telemetry       string           `json:"telemetry"`
	DatabaseBytes   map[string]int64 `json:"databaseBytes"`
	LibraryCount    int              `json:"libraryCount"`
	GlobalWorks     int              `json:"globalWorks"`
	PairedPeers     int              `json:"pairedPeers"`
	RedactedLogs    []string         `json:"redactedLogs"`
}

// ExportDiagnosticsBundle collects a redacted technical summary of the node.
func (n *Node) ExportDiagnosticsBundle(ctx context.Context) (DiagnosticsBundle, error) {
	st, err := n.Status(ctx)
	if err != nil {
		return DiagnosticsBundle{}, err
	}
	dbSizes := map[string]int64{}
	for _, name := range []string{"catalog.db", "media.db", "userdata.db"} {
		if info, err := os.Stat(filepath.Join(n.dir, "db", name)); err == nil {
			dbSizes[name] = info.Size()
		}
	}
	tasks, _ := n.store.ListTasks(ctx, 20)
	logs := make([]string, 0, len(tasks))
	for _, t := range tasks {
		if t.RedactedLog != "" {
			logs = append(logs, storage.RedactLog(t.RedactedLog))
		}
	}
	return DiagnosticsBundle{
		GeneratedAt:     n.clock().UTC(),
		ProductVersion:  version.Version,
		ProtocolVersion: ProtocolVersion,
		Platform:        runtime.GOOS + "/" + runtime.GOARCH,
		Telemetry:       "permanently_off",
		DatabaseBytes:   dbSizes,
		LibraryCount:    st.LibraryCount,
		GlobalWorks:     st.GlobalWorks,
		PairedPeers:     st.TotalPeers,
		RedactedLogs:    logs,
	}, nil
}

// PrepareSafeUpgrade snapshots all three SQLite databases before an in-place
// application upgrade and returns the snapshot directory for rollback.
func (n *Node) PrepareSafeUpgrade(ctx context.Context, targetVersion string) (string, error) {
	return updater.PrepareSafeUpgrade(ctx, n.store, n.dir, targetVersion)
}

// RollbackUpgrade restores the three SQLite databases from snapshotDir.
// Notes: close active Node handles before invoking RollbackUpgrade on disk.
func (n *Node) RollbackUpgrade(snapshotDir string) error {
	return updater.RollbackUpgrade(snapshotDir, n.dir)
}
