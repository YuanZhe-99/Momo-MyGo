package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Error carries a stable machine-readable Code alongside a safe human-readable
// message (never containing tokens, secrets, or URL credentials).
type Error struct {
	Code    string
	Message string
	Err     error
}

// Error formats the structured migration error with its stable Code prefix.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return "migrate: " + e.Code + ": " + e.Message
	}
	return "migrate: " + e.Code
}

// Unwrap returns the underlying cause error, if any.
func (e *Error) Unwrap() error { return e.Err }

// Is matches another *Error carrying the same non-empty Code so callers can
// check sentinel errors with errors.Is.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t != nil && t.Code != "" && t.Code == e.Code
}

// Stable sentinel errors returned by migration connectors and planner.
var (
	ErrPeachDBBusy                = &Error{Code: "peach_db_busy", Message: "Peach database changed while snapshotting; close Peach or retry"}
	ErrPeachDBNotFound            = &Error{Code: "peach_db_not_found", Message: "Peach ledger.db was not found at the selected path"}
	ErrUnknownTargetLibrary       = &Error{Code: "unknown_target_library", Message: "target library does not exist"}
	ErrInvalidJellyfinURL         = &Error{Code: "invalid_jellyfin_url", Message: "Jellyfin server URL must use http or https"}
	ErrJellyfinUserLookupDenied   = &Error{Code: "jellyfin_user_lookup_denied", Message: "Jellyfin API key cannot look up users; enter the user ID directly"}
	ErrJellyfinUserNotFound       = &Error{Code: "jellyfin_user_not_found", Message: "Jellyfin user was not found"}
	ErrJellyfinAccessDenied       = &Error{Code: "jellyfin_access_denied", Message: "Jellyfin rejected the API key or user permission"}
	ErrJellyfinInvalidCredentials = &Error{Code: "jellyfin_invalid_credentials", Message: "Jellyfin rejected the username or password"}
)

type fileStamp struct {
	exists  bool
	size    int64
	mtimeNs int64
}

type sqliteSidecarStamps struct {
	db      fileStamp
	wal     fileStamp
	journal fileStamp
}

const (
	snapshotMaxRetries = 3
	snapshotRetryDelay = 200 * time.Millisecond
)

// openPeachSnapshot copies dbPath (and any sibling -wal or -journal file, while
// deliberately omitting -shm so SQLite rebuilds it locally) into a private temp
// directory and opens that copy strictly read-only to callers.
// Inputs: ctx for cancellation, dbPath pointing to Peach's SQLite database.
// Returns: an open *sql.DB, a cleanup callback that closes the DB and deletes the
// temp directory, or an error (ErrPeachDBBusy if the source keeps changing).
// Side effects: creates and populates a mode-0700 temp directory removed by
// cleanup; NEVER writes to, locks via SQLite, or checkpoints the source folder.
func openPeachSnapshot(ctx context.Context, dbPath string) (*sql.DB, func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	clean := filepath.Clean(stripWindowsLongPrefix(strings.TrimSpace(dbPath)))
	if clean == "" || clean == "." {
		return nil, nil, ErrPeachDBNotFound
	}
	info, err := os.Stat(clean)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, &Error{Code: ErrPeachDBNotFound.Code, Message: ErrPeachDBNotFound.Message, Err: err}
		}
		return nil, nil, fmt.Errorf("migrate: stat peach db: %w", err)
	}
	if info.IsDir() {
		return nil, nil, &Error{Code: ErrPeachDBNotFound.Code, Message: "selected Peach database path is a directory"}
	}

	walPath := clean + "-wal"
	journalPath := clean + "-journal"

	var tmpDir string
	var hasWALOrJournal bool
	for attempt := 0; attempt <= snapshotMaxRetries; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		before, err := statSQLiteStamps(clean, walPath, journalPath)
		if err != nil {
			return nil, nil, err
		}
		if !before.db.exists {
			return nil, nil, ErrPeachDBNotFound
		}

		dir, err := os.MkdirTemp("", "momo-peach-*")
		if err != nil {
			return nil, nil, fmt.Errorf("migrate: create peach snapshot dir: %w", err)
		}
		_ = os.Chmod(dir, 0o700)

		copyErr := copyFileReadOnly(ctx, clean, filepath.Join(dir, "ledger.db"))
		if copyErr == nil && before.wal.exists {
			copyErr = copyFileReadOnly(ctx, walPath, filepath.Join(dir, "ledger.db-wal"))
		}
		if copyErr == nil && before.journal.exists {
			copyErr = copyFileReadOnly(ctx, journalPath, filepath.Join(dir, "ledger.db-journal"))
		}
		if copyErr != nil {
			_ = os.RemoveAll(dir)
			// A sidecar may vanish mid-copy if Peach just checkpointed; retry.
			if errors.Is(copyErr, os.ErrNotExist) && attempt < snapshotMaxRetries {
				if err := sleepWithContext(ctx, snapshotRetryDelay); err != nil {
					return nil, nil, err
				}
				continue
			}
			return nil, nil, copyErr
		}

		after, err := statSQLiteStamps(clean, walPath, journalPath)
		if err != nil {
			_ = os.RemoveAll(dir)
			return nil, nil, err
		}
		if before == after {
			tmpDir = dir
			hasWALOrJournal = before.wal.exists || before.journal.exists
			break
		}
		_ = os.RemoveAll(dir)
		if attempt < snapshotMaxRetries {
			if err := sleepWithContext(ctx, snapshotRetryDelay); err != nil {
				return nil, nil, err
			}
		}
	}
	if tmpDir == "" {
		return nil, nil, ErrPeachDBBusy
	}

	tmpDB := filepath.Join(tmpDir, "ledger.db")
	// When -wal or -journal is present, open the private copy read-write once so
	// SQLite can recover uncheckpointed transactions locally, then lock the
	// single pooled connection to query_only = ON. Otherwise open immutable RO.
	dsn, err := buildSQLiteFileURI(tmpDB, !hasWALOrJournal)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, nil, fmt.Errorf("migrate: open peach snapshot: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if hasWALOrJournal {
		var probe int
		if err := db.QueryRowContext(ctx, `SELECT 1 FROM sqlite_master LIMIT 1`).Scan(&probe); err != nil && !errors.Is(err, sql.ErrNoRows) {
			_ = db.Close()
			_ = os.RemoveAll(tmpDir)
			return nil, nil, fmt.Errorf("migrate: recover peach snapshot: %w", err)
		}
		if _, err := db.ExecContext(ctx, `PRAGMA query_only = ON`); err != nil {
			_ = db.Close()
			_ = os.RemoveAll(tmpDir)
			return nil, nil, fmt.Errorf("migrate: lock peach snapshot read-only: %w", err)
		}
	} else {
		_, _ = db.ExecContext(ctx, `PRAGMA query_only = ON`)
	}

	cleanup := func() {
		_ = db.Close()
		_ = os.RemoveAll(tmpDir)
	}
	return db, cleanup, nil
}

func statOne(path string) (fileStamp, error) {
	st, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fileStamp{}, nil
		}
		return fileStamp{}, err
	}
	if st.IsDir() {
		return fileStamp{}, nil
	}
	return fileStamp{exists: true, size: st.Size(), mtimeNs: st.ModTime().UnixNano()}, nil
}

func statSQLiteStamps(dbPath, walPath, journalPath string) (sqliteSidecarStamps, error) {
	dbS, err := statOne(dbPath)
	if err != nil {
		return sqliteSidecarStamps{}, err
	}
	walS, err := statOne(walPath)
	if err != nil {
		return sqliteSidecarStamps{}, err
	}
	jS, err := statOne(journalPath)
	if err != nil {
		return sqliteSidecarStamps{}, err
	}
	return sqliteSidecarStamps{db: dbS, wal: walS, journal: jS}, nil
}

func copyFileReadOnly(ctx context.Context, src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			_ = out.Close()
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				return werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = out.Close()
			return rerr
		}
	}
	return out.Close()
}

func buildSQLiteFileURI(path string, immutableRO bool) (string, error) {
	abs, err := filepath.Abs(stripWindowsLongPrefix(path))
	if err != nil {
		return "", err
	}
	slashed := filepath.ToSlash(filepath.Clean(abs))
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout(5000)")
	if immutableRO {
		q.Set("mode", "ro")
		q.Set("immutable", "1")
		q.Add("_pragma", "query_only(1)")
	}
	u := &url.URL{
		Scheme:   "file",
		Path:     slashed,
		RawQuery: q.Encode(),
	}
	raw := u.String()
	if strings.HasPrefix(raw, "file:/") && !strings.HasPrefix(raw, "file:///") {
		raw = "file://" + strings.TrimPrefix(raw, "file:")
	}
	return raw, nil
}

func stripWindowsLongPrefix(p string) string {
	if strings.HasPrefix(p, `\\?\UNC\`) || strings.HasPrefix(p, `\\?\unc\`) {
		return `\\` + p[8:]
	}
	if strings.HasPrefix(p, `\\?\`) {
		return p[4:]
	}
	return p
}

func sleepWithContext(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
