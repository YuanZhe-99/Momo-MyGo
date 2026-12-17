// Package safefs provides cross-platform, zero-overwrite filesystem primitives
// shared by the AV1 optimizer, library organizer, backup receiver, offline
// cache, and upgrade rollback paths.
//
// Invariants:
//   - Existing files are never overwritten by default (hard-link atomic commit
//     or O_CREATE|O_EXCL exclusive allocation).
//   - Cross-volume moves can stage and verify a SHA-256 copy while leaving the
//     source untouched until the caller commits its database transaction.
//   - Containment helpers validate paths against symlink escapes.
package safefs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// ErrPathEscape reports that a candidate path resolves outside its allowed root.
var ErrPathEscape = errors.New("safefs: path escapes allowed root")

// SamePath reports whether a and b refer to the same cleaned filesystem path,
// accounting for case-insensitive defaults on Windows and macOS.
func SamePath(a, b string) bool {
	ca := filepath.Clean(a)
	cb := filepath.Clean(b)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// PathWithinRoot validates that candidate resolves strictly inside root (after
// cleaning and resolving symlinks on existing path components).
// Inputs: root (must be an existing directory or cleanable path) and candidate.
// Returns: the cleaned absolute candidate path or ErrPathEscape.
func PathWithinRoot(root, candidate string) (string, error) {
	absRoot, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		realRoot = absRoot
	}
	absCand, err := filepath.Abs(filepath.Clean(candidate))
	if err != nil {
		return "", err
	}
	// Resolve symlinks on the deepest existing ancestor of absCand so a newly
	// created destination file inside a symlinked subdirectory is caught too.
	realCand, err := resolveExistingPrefix(absCand)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(realRoot, realCand)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%w: %s", ErrPathEscape, filepath.Base(candidate))
	}
	return absCand, nil
}

func resolveExistingPrefix(p string) (string, error) {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved, nil
	}
	var tail []string
	cur := p
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return p, nil
		}
		tail = append([]string{filepath.Base(cur)}, tail...)
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{resolved}, tail...)
			return filepath.Join(parts...), nil
		}
	}
}

// HashFile computes the streaming lowercase hex SHA-256 digest of path.
func HashFile(ctx context.Context, path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = h.Write(buf[:n])
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// LinkOrMoveNoOverwrite publishes src at dst without ever overwriting an
// existing file at dst. On filesystems supporting hard links (NTFS, ext4, APFS,
// etc.), os.Link is atomic and fails with os.ErrExist if dst already exists.
// When hard links are unsupported on the target filesystem, it falls back to
// os.Rename only after verifying os.Lstat(dst) reports os.ErrNotExist.
func LinkOrMoveNoOverwrite(src, dst string) error {
	if SamePath(src, dst) {
		return nil
	}
	if _, err := os.Lstat(dst); err == nil {
		return os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Link(src, dst); err == nil {
		if rmErr := os.Remove(src); rmErr != nil {
			return rmErr
		}
		return nil
	} else if errors.Is(err, os.ErrExist) {
		return os.ErrExist
	} else {
		// Hard link may be unsupported (e.g. FAT32/exFAT/SMB) or cross-device.
		if _, stErr := os.Lstat(dst); stErr == nil {
			return os.ErrExist
		}
		return os.Rename(src, dst)
	}
}

// StageCopyNoOverwrite copies src into an exclusive temp file next to dst,
// fsyncs it, verifies its SHA-256 digest matches expectedHash (or the computed
// digest of src when expectedHash is empty), and atomically publishes it to dst
// without overwriting any existing file and WITHOUT removing src.
// Returns the verified SHA-256 hex digest.
func StageCopyNoOverwrite(ctx context.Context, src, dst, expectedHash string) (string, error) {
	if _, err := os.Lstat(dst); err == nil {
		return "", os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	tmp, tmpPath, err := CreateTempExclusive(filepath.Dir(dst), filepath.Base(dst)+".momo-part-")
	if err != nil {
		_ = in.Close()
		return "", err
	}
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()

	srcHash := sha256.New()
	buf := make([]byte, 1<<20)
	for {
		if err := ctx.Err(); err != nil {
			_ = tmp.Close()
			_ = in.Close()
			return "", err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			if _, werr := tmp.Write(buf[:n]); werr != nil {
				_ = tmp.Close()
				_ = in.Close()
				return "", werr
			}
			_, _ = srcHash.Write(buf[:n])
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = tmp.Close()
			_ = in.Close()
			return "", rerr
		}
	}
	syncErr := tmp.Sync()
	closeTmpErr := tmp.Close()
	_ = in.Close()
	if syncErr != nil || closeTmpErr != nil {
		return "", errors.Join(syncErr, closeTmpErr)
	}
	want := hex.EncodeToString(srcHash.Sum(nil))
	if expectedHash != "" && !strings.EqualFold(want, expectedHash) {
		return "", fmt.Errorf("safefs: source hash mismatch (got %s, want %s)", want, expectedHash)
	}
	// Re-read the synced temp file from disk to verify persistence against storage corruption.
	got, err := HashFile(ctx, tmpPath)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(got, want) {
		return "", fmt.Errorf("safefs: staged copy verification mismatch (got %s, want %s)", got, want)
	}
	if err := LinkOrMoveNoOverwrite(tmpPath, dst); err != nil {
		return "", err
	}
	cleanupTmp = false
	return got, nil
}

// MoveNoOverwrite moves src to dst without ever overwriting an existing file.
// When crossVolume is false it first attempts a same-filesystem no-overwrite
// link+unlink (falling back to copy-verify-publish-remove across devices).
// Returns (usedCopy, verifiedHash, error).
// Note: when callers must keep src alive until a database transaction commits,
// call StageCopyNoOverwrite directly and remove src after commit.
func MoveNoOverwrite(ctx context.Context, src, dst, expectedHash string, crossVolume bool) (bool, string, error) {
	if _, err := os.Lstat(dst); err == nil {
		return false, "", os.ErrExist
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, "", err
	}
	if !crossVolume {
		if err := LinkOrMoveNoOverwrite(src, dst); err == nil {
			return false, expectedHash, nil
		} else if errors.Is(err, os.ErrExist) {
			return false, "", os.ErrExist
		}
		// Fall through to cross-volume copy-verify-publish-remove.
	}
	hash, err := StageCopyNoOverwrite(ctx, src, dst, expectedHash)
	if err != nil {
		return true, "", err
	}
	if err := os.Remove(src); err != nil {
		return true, hash, err
	}
	return true, hash, nil
}

// CreateTempExclusive creates a new file inside dir with O_CREATE|O_EXCL|O_RDWR.
func CreateTempExclusive(dir, prefix string) (*os.File, string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", err
	}
	f, err := os.CreateTemp(dir, prefix+"*")
	if err != nil {
		return nil, "", err
	}
	return f, f.Name(), nil
}

// MoveToUniqueNoOverwrite moves src into dir under baseName, appending
// -<suffix> (and -1, -2, ...) if a file already exists, never overwriting any
// existing path. Returns the final destination path.
func MoveToUniqueNoOverwrite(ctx context.Context, src, dir, baseName, suffix string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	ext := filepath.Ext(baseName)
	stem := strings.TrimSuffix(baseName, ext)
	candidates := []string{baseName}
	if suffix != "" {
		candidates = append(candidates, stem+"-"+suffix+ext)
	}
	for i := 1; i <= 1000; i++ {
		if suffix != "" {
			candidates = append(candidates, fmt.Sprintf("%s-%s-%d%s", stem, suffix, i, ext))
		} else {
			candidates = append(candidates, fmt.Sprintf("%s-%d%s", stem, i, ext))
		}
	}
	for _, name := range candidates {
		dst := filepath.Join(dir, name)
		_, _, err := MoveNoOverwrite(ctx, src, dst, "", false)
		if err == nil {
			return dst, nil
		}
		if errors.Is(err, os.ErrExist) {
			continue
		}
		return "", err
	}
	return "", fmt.Errorf("safefs: could not allocate unique filename for %s", baseName)
}
