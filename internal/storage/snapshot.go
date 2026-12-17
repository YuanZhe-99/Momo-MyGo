package storage

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// SnapshotAll creates consistent SQLite snapshots of catalog.db, media.db, and
// userdata.db inside destDir using VACUUM INTO and verifies PRAGMA integrity_check
// on every output file.
// Inputs: ctx and destination directory destDir.
// Returns: nil only when all three snapshots succeed and pass integrity_check.
// Notes: never copies live SQLite files directly, ensuring safe backup during
// concurrent writes.
func (s *Store) SnapshotAll(ctx context.Context, destDir string) error {
	if err := os.MkdirAll(destDir, 0o700); err != nil {
		return fmt.Errorf("storage: create snapshot dir: %w", err)
	}
	targets := []struct {
		name string
		db   *sql.DB
	}{
		{"catalog.db", s.catalogDB},
		{"media.db", s.mediaDB},
		{"userdata.db", s.userdataDB},
	}
	for _, t := range targets {
		dest := filepath.Join(destDir, t.name)
		_ = os.Remove(dest)
		if err := vacuumSnapshot(ctx, t.db, dest); err != nil {
			return fmt.Errorf("storage: snapshot %s: %w", t.name, err)
		}
	}
	return nil
}

func vacuumSnapshot(ctx context.Context, db *sql.DB, dest string) error {
	abs, err := filepath.Abs(dest)
	if err != nil {
		return err
	}
	tmp := abs + ".snap.tmp"
	_ = os.Remove(tmp)
	defer os.Remove(tmp)
	escaped := strings.ReplaceAll(tmp, "'", "''")
	if _, err := db.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s';", escaped)); err != nil {
		return err
	}
	dsn, err := sqliteDSN(tmp, true)
	if err != nil {
		return err
	}
	verifyDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return err
	}
	var result string
	err = verifyDB.QueryRowContext(ctx, "PRAGMA integrity_check;").Scan(&result)
	_ = verifyDB.Close()
	if err != nil {
		return err
	}
	if result != "ok" {
		return fmt.Errorf("integrity_check failed: %s", result)
	}
	_ = os.Remove(abs)
	return os.Rename(tmp, abs)
}
