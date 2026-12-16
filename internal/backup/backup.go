// Package backup implements Momo MyGo's selective multi-node backup protocol
// (resumable staging, SHA-256 verification before commit, non-mirror deletion
// safety, loop prevention, and non-destructive restore drills) and bilateral
// userdata_oplog synchronization over mutual TLS 1.3.
package backup

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/probe"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// RegisterPeerRoutes mounts the mTLS-authenticated backup receiver, live hash
// verification, and userdata op-log sync endpoints on srv.
func RegisterPeerRoutes(srv *peer.Server, store *storage.Store, resolveFileFn func(context.Context, identity.FileID) (string, string, error)) {
	r := &receiver{store: store, resolveFile: resolveFileFn}
	srv.HandleAuthenticated("HEAD /peer/v1/backup/upload/{transferID}", r.handleUploadHead)
	srv.HandleAuthenticated("PUT /peer/v1/backup/upload/{transferID}", r.handleUploadChunk)
	srv.HandleAuthenticated("POST /peer/v1/backup/commit/{transferID}", r.handleCommit)
	srv.HandleAuthenticated("GET /peer/v1/backup/verify/{fileID}", r.handleVerifyFile)
	srv.HandleAuthenticated("GET /peer/v1/userdata/ops", r.handleUserdataOps)
	srv.HandleAuthenticated("POST /peer/v1/userdata/push", r.handleUserdataPush)
}

type receiver struct {
	store       *storage.Store
	resolveFile func(context.Context, identity.FileID) (string, string, error)
}

func (r *receiver) findBackupTarget(ctx context.Context, caller identity.NodeID) (storage.Library, string, error) {
	libs, err := r.store.ListLibraries(ctx)
	if err != nil {
		return storage.Library{}, "", err
	}
	for _, lib := range libs {
		perm, err := r.store.GetPeerLibraryPermission(ctx, caller, lib.LibraryID)
		if err == nil && perm.CanBackup && len(lib.Roots) > 0 {
			return lib, filepath.Clean(lib.Roots[0]), nil
		}
	}
	return storage.Library{}, "", errors.New("backup permission denied on target node")
}

func stagingPath(root, transferID string) (string, error) {
	if !identity.ValidID(transferID) {
		return "", errors.New("invalid transferId")
	}
	dir := filepath.Join(root, ".momo-staging")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(dir, transferID+".part"), nil
}

func (r *receiver) handleUploadHead(w http.ResponseWriter, req *http.Request) {
	caller, ok := peer.CallerFromContext(req.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, root, err := r.findBackupTarget(req.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	partPath, err := stagingPath(root, req.PathValue("transferID"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var offset int64
	if st, err := os.Stat(partPath); err == nil {
		offset = st.Size()
	}
	w.Header().Set("X-Momo-Offset", strconv.FormatInt(offset, 10))
	w.WriteHeader(http.StatusOK)
}

func (r *receiver) handleUploadChunk(w http.ResponseWriter, req *http.Request) {
	caller, ok := peer.CallerFromContext(req.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	_, root, err := r.findBackupTarget(req.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	partPath, err := stagingPath(root, req.PathValue("transferID"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	offset, _ := strconv.ParseInt(req.Header.Get("X-Momo-Offset"), 10, 64)
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		http.Error(w, "staging open failed", http.StatusInternalServerError)
		return
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			http.Error(w, "seek failed", http.StatusBadRequest)
			return
		}
	}
	written, err := io.Copy(f, req.Body)
	if err != nil {
		http.Error(w, "write failed", http.StatusInternalServerError)
		return
	}
	_ = f.Sync()
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"offset": offset + written})
}

type commitRequest struct {
	MediaID      identity.MediaID   `json:"mediaId"`
	EditionID    identity.EditionID `json:"editionId"`
	OriginFileID identity.FileID    `json:"originFileId"`
	Namespace    string             `json:"namespace"`
	Code         string             `json:"code"`
	Title        string             `json:"title"`
	EditionLabel string             `json:"editionLabel"`
	CutKind      string             `json:"cutKind"`
	DurationMs   int64              `json:"durationMs"`
	VideoCodec   string             `json:"videoCodec"`
	AudioCodec   string             `json:"audioCodec"`
	Container    string             `json:"container"`
	Width        int                `json:"width"`
	Height       int                `json:"height"`
	FileName     string             `json:"fileName"`
	ExpectedSize int64              `json:"expectedSize"`
	ExpectedHash string             `json:"expectedHash"`
}

func (r *receiver) handleCommit(w http.ResponseWriter, req *http.Request) {
	caller, ok := peer.CallerFromContext(req.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	lib, root, err := r.findBackupTarget(req.Context(), caller.NodeID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	partPath, err := stagingPath(root, req.PathValue("transferID"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var body commitRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 64<<10)).Decode(&body); err != nil {
		http.Error(w, "invalid commit payload", http.StatusBadRequest)
		return
	}

	st, err := os.Stat(partPath)
	if err != nil {
		http.Error(w, "staged file missing", http.StatusBadRequest)
		return
	}
	gotHash, err := probe.HashFile(req.Context(), partPath)
	if err != nil || st.Size() != body.ExpectedSize || !strings.EqualFold(gotHash, body.ExpectedHash) {
		_ = os.Remove(partPath)
		http.Error(w, "hash or size verification failed", http.StatusUnprocessableEntity)
		return
	}

	// Place verified backup copy under <root>/Backups/<Code>/<base> without ever overwriting unknown files.
	safeDir := body.Code
	if safeDir == "" {
		safeDir = string(body.MediaID)[:8]
	}
	safeName := filepath.Base(strings.ReplaceAll(body.FileName, `\`, "/"))
	if safeName == "" || safeName == "." || safeName == ".." {
		safeName = safeDir + ".mp4"
	}
	dstRel := filepath.ToSlash(filepath.Join("Backups", safeDir, safeName))
	dstAbs := filepath.Join(root, filepath.FromSlash(dstRel))
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		http.Error(w, "mkdir failed", http.StatusInternalServerError)
		return
	}
	if _, statErr := os.Lstat(dstAbs); statErr == nil {
		// Deduplicate if existing file has the exact same SHA-256; otherwise allocate unique suffix.
		if existHash, herr := probe.HashFile(req.Context(), dstAbs); herr == nil && strings.EqualFold(existHash, gotHash) {
			_ = os.Remove(partPath)
		} else {
			ext := filepath.Ext(safeName)
			dstRel = filepath.ToSlash(filepath.Join("Backups", safeDir, strings.TrimSuffix(safeName, ext)+"-"+req.PathValue("transferID")[:8]+ext))
			dstAbs = filepath.Join(root, filepath.FromSlash(dstRel))
			if err := os.Rename(partPath, dstAbs); err != nil {
				http.Error(w, "commit rename failed", http.StatusInternalServerError)
				return
			}
		}
	} else {
		if err := os.Rename(partPath, dstAbs); err != nil {
			http.Error(w, "commit rename failed", http.StatusInternalServerError)
			return
		}
	}

	// Register verified copy in target's media.db & catalog.db so it automatically joins global catalog & playback!
	wk, err := r.store.UpsertWork(req.Context(), storage.WorkMetadataUpdate{
		MediaID:   body.MediaID,
		Namespace: body.Namespace,
		Code:      body.Code,
		Title:     body.Title,
		Source:    storage.SourceImport,
	})
	if err != nil {
		http.Error(w, "upsert work failed", http.StatusInternalServerError)
		return
	}
	ed, err := r.store.AddEdition(req.Context(), identity.Edition{
		EditionID:  body.EditionID,
		MediaID:    wk.MediaID,
		Label:      body.EditionLabel,
		CutKind:    body.CutKind,
		DurationMs: body.DurationMs,
	})
	if err != nil {
		http.Error(w, "add edition failed", http.StatusInternalServerError)
		return
	}
	mf, err := r.store.AddMediaFile(req.Context(), identity.MediaFile{
		MediaID:      wk.MediaID,
		EditionID:    ed.EditionID,
		LibraryID:    lib.LibraryID,
		RootPath:     root,
		RelPath:      dstRel,
		ContentHash:  gotHash,
		SizeBytes:    st.Size(),
		DurationMs:   body.DurationMs,
		VideoCodec:   body.VideoCodec,
		AudioCodec:   body.AudioCodec,
		Container:    body.Container,
		Width:        body.Width,
		Height:       body.Height,
		OriginFileID: body.OriginFileID, // prevents backup loops!
		Available:    true,
	})
	if err != nil {
		http.Error(w, "add media file failed", http.StatusInternalServerError)
		return
	}
	_, _ = r.store.UpsertLocalCatalogEntry(req.Context(), wk.MediaID, lib.LibraryID, wk.Namespace, wk.Code, storage.AvailabilityAvailable, wk.MetadataRevision)

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"remoteFileId": mf.FileID,
		"verifiedHash": gotHash,
	})
}

func (r *receiver) handleVerifyFile(w http.ResponseWriter, req *http.Request) {
	if _, ok := peer.CallerFromContext(req.Context()); !ok || r.resolveFile == nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	fid := identity.FileID(req.PathValue("fileID"))
	absPath, _, err := r.resolveFile(req.Context(), fid)
	if err != nil {
		http.Error(w, "file unavailable", http.StatusNotFound)
		return
	}
	h, err := probe.HashFile(req.Context(), absPath)
	if err != nil {
		http.Error(w, "hash failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"fileId": fid, "sha256": h})
}

func (r *receiver) handleUserdataOps(w http.ResponseWriter, req *http.Request) {
	if _, ok := peer.CallerFromContext(req.Context()); !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	afterSeq, _ := strconv.ParseInt(req.URL.Query().Get("afterSeq"), 10, 64)
	ops, err := r.store.UserdataOpsSince(req.Context(), afterSeq, 500)
	if err != nil {
		http.Error(w, "oplog query failed", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ops": ops})
}

func (r *receiver) handleUserdataPush(w http.ResponseWriter, req *http.Request) {
	caller, ok := peer.CallerFromContext(req.Context())
	if !ok {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	var body struct {
		Ops []storage.UserdataOp `json:"ops"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, req.Body, 4<<20)).Decode(&body); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	applied, err := r.store.ApplyPeerUserdataOps(req.Context(), caller.NodeID, body.Ops)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"applied": applied})
}

// PushUserdataToPeer pushes local userdata_oplog operations to a paired peer
// over pinned mutual TLS 1.3 so mobile edits replicate immediately.
func PushUserdataToPeer(ctx context.Context, store *storage.Store, localID peer.Identity, remote storage.PairedPeer) (int, error) {
	ops, err := store.UserdataOpsSince(ctx, 0, 500)
	if err != nil || len(ops) == 0 {
		return 0, err
	}
	cli := peer.NewPinnedHTTPClient(localID, remote.CertSHA256, 15*time.Second)
	raw, _ := json.Marshal(map[string]any{"ops": ops})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+remote.Address+"/peer/v1/userdata/push", bytes.NewReader(raw))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("backup: userdata push status %d", resp.StatusCode)
	}
	var out struct {
		Applied int `json:"applied"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return out.Applied, nil
}

// RunRule executes one selective backup rule over mTLS 1.3 with resumable
// staging and mandatory SHA-256 verification before recording each backup copy.
func RunRule(ctx context.Context, store *storage.Store, localID peer.Identity, rule storage.BackupRule, resolveFileFn func(context.Context, identity.FileID) (string, string, error)) (int, error) {
	if rule.Mode == storage.BackupIndexOnly || rule.Mode == storage.BackupMetadataOnly {
		return 0, nil
	}
	targetPeer, err := store.GetPairedPeer(ctx, rule.TargetNodeID)
	if err != nil {
		return 0, err
	}
	libs, err := store.ListLibraries(ctx)
	if err != nil {
		return 0, err
	}
	var lib storage.Library
	for _, l := range libs {
		if l.LibraryID == rule.LibraryID {
			lib = l
			break
		}
	}
	if lib.LibraryID == "" {
		return 0, errors.New("backup: source library not found")
	}

	cli := peer.NewPinnedHTTPClient(localID, targetPeer.CertSHA256, 30*time.Second)
	backedUp := 0
	var usedBytes int64 = rule.VerifiedBytes

	for _, root := range lib.Roots {
		files, _ := store.ListLibraryRootFiles(ctx, lib.LibraryID, root)
		for _, mf := range files {
			if !mf.Available || mf.OriginFileID != "" {
				// Skip unavailable files and already-received backup copies (loop prevention).
				continue
			}
			if rule.Mode == storage.BackupFavorites {
				fav, _ := store.GetFavorite(ctx, mf.MediaID)
				if !fav.Favored {
					continue
				}
			}
			if rule.QuotaBytes > 0 && usedBytes+mf.SizeBytes > rule.QuotaBytes {
				break
			}
			absPath, _, err := resolveFileFn(ctx, mf.FileID)
			if err != nil {
				continue
			}
			hash := mf.ContentHash
			if hash == "" {
				hash, err = probe.HashFile(ctx, absPath)
				if err != nil {
					continue
				}
			}
			st, err := os.Stat(absPath)
			if err != nil {
				continue
			}
			wk, _ := store.GetWork(ctx, mf.MediaID)
			edLabel := "Original"
			cutKind := identity.CutStandard
			if eds, _ := store.ListEditions(ctx, mf.MediaID); len(eds) > 0 {
				for _, ed := range eds {
					if ed.EditionID == mf.EditionID {
						edLabel = ed.Label
						cutKind = ed.CutKind
						break
					}
				}
			}

			transferID := string(mf.FileID) // deterministic per FileID so interrupted transfers resume!
			remoteFileID, err := uploadAndCommit(ctx, cli, targetPeer.Address, transferID, absPath, commitRequest{
				MediaID:      mf.MediaID,
				EditionID:    mf.EditionID,
				OriginFileID: mf.FileID,
				Namespace:    wk.Namespace,
				Code:         wk.Code,
				Title:        wk.Title,
				EditionLabel: edLabel,
				CutKind:      cutKind,
				DurationMs:   mf.DurationMs,
				VideoCodec:   mf.VideoCodec,
				AudioCodec:   mf.AudioCodec,
				Container:    mf.Container,
				Width:        mf.Width,
				Height:       mf.Height,
				FileName:     filepath.Base(mf.RelPath),
				ExpectedSize: st.Size(),
				ExpectedHash: hash,
			})
			if err != nil {
				return backedUp, err
			}
			if err := store.RecordBackupCopy(ctx, storage.BackupCopy{
				CopyID:       string(mf.FileID) + ":" + string(rule.TargetNodeID),
				RuleID:       rule.RuleID,
				MediaID:      mf.MediaID,
				EditionID:    mf.EditionID,
				SrcFileID:    mf.FileID,
				TargetNodeID: rule.TargetNodeID,
				RemoteFileID: remoteFileID,
				SizeBytes:    st.Size(),
				ContentHash:  hash,
				Verified:     true,
			}); err != nil {
				return backedUp, err
			}
			usedBytes += st.Size()
			backedUp++
		}
	}
	return backedUp, nil
}

func uploadAndCommit(ctx context.Context, cli *http.Client, addr, transferID, absPath string, commit commitRequest) (identity.FileID, error) {
	base := "https://" + addr
	// 1. HEAD to check existing resumable offset.
	hReq, _ := http.NewRequestWithContext(ctx, http.MethodHead, base+"/peer/v1/backup/upload/"+transferID, nil)
	hResp, err := cli.Do(hReq)
	if err != nil {
		return "", err
	}
	hResp.Body.Close()
	if hResp.StatusCode == http.StatusForbidden {
		return "", errors.New("backup: target denied backup permission (403)")
	}
	offset, _ := strconv.ParseInt(hResp.Header.Get("X-Momo-Offset"), 10, 64)

	// 2. PUT remaining bytes from offset.
	if offset < commit.ExpectedSize {
		f, err := os.Open(absPath)
		if err != nil {
			return "", err
		}
		if offset > 0 {
			_, _ = f.Seek(offset, io.SeekStart)
		}
		pReq, _ := http.NewRequestWithContext(ctx, http.MethodPut, base+"/peer/v1/backup/upload/"+transferID, f)
		pReq.Header.Set("X-Momo-Offset", strconv.FormatInt(offset, 10))
		pResp, err := cli.Do(pReq)
		_ = f.Close()
		if err != nil {
			return "", err
		}
		pResp.Body.Close()
		if pResp.StatusCode != http.StatusOK {
			return "", fmt.Errorf("backup: upload HTTP %d", pResp.StatusCode)
		}
	}

	// 3. POST commit -> target verifies SHA-256 and atomically commits.
	payload, _ := json.Marshal(commit)
	cReq, _ := http.NewRequestWithContext(ctx, http.MethodPost, base+"/peer/v1/backup/commit/"+transferID, bytes.NewReader(payload))
	cReq.Header.Set("Content-Type", "application/json")
	cResp, err := cli.Do(cReq)
	if err != nil {
		return "", err
	}
	defer cResp.Body.Close()
	if cResp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("backup: commit verification failed (HTTP %d)", cResp.StatusCode)
	}
	var out struct {
		RemoteFileID identity.FileID `json:"remoteFileId"`
	}
	if err := json.NewDecoder(cResp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.RemoteFileID, nil
}

// RunRestoreDrill verifies a consistent VACUUM INTO snapshot of all three local
// SQLite databases (PRAGMA integrity_check) plus live remote SHA-256 checks of
// verified backup copies without touching active databases.
func RunRestoreDrill(ctx context.Context, store *storage.Store, localID peer.Identity) (storage.RestoreDrillRecord, error) {
	snapDir, err := os.MkdirTemp("", "momo-restore-drill-")
	if err != nil {
		return storage.RestoreDrillRecord{}, err
	}
	defer os.RemoveAll(snapDir)

	snapOK := true
	if err := store.SnapshotAll(ctx, snapDir); err != nil {
		snapOK = false
	} else {
		for _, dbName := range []string{"catalog.db", "media.db", "userdata.db"} {
			db, err := sql.Open("sqlite", filepath.Join(snapDir, dbName))
			if err != nil {
				snapOK = false
				continue
			}
			var res string
			if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&res); err != nil || res != "ok" {
				snapOK = false
			}
			_ = db.Close()
		}
	}

	copies, _ := store.ListVerifiedBackupCopies(ctx, "")
	checked, passed := 0, 0
	for _, c := range copies {
		if checked >= 10 {
			break
		}
		p, err := store.GetPairedPeer(ctx, c.TargetNodeID)
		if err != nil || !p.Online || p.Address == "" {
			continue
		}
		checked++
		cli := peer.NewPinnedHTTPClient(localID, p.CertSHA256, 8*time.Second)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+p.Address+"/peer/v1/backup/verify/"+string(c.RemoteFileID), nil)
		resp, err := cli.Do(req)
		if err != nil {
			continue
		}
		var ver struct {
			SHA256 string `json:"sha256"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&ver)
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK && strings.EqualFold(ver.SHA256, c.ContentHash) {
			passed++
		}
	}

	status := "passed"
	if !snapOK || passed < checked {
		status = "failed"
	}
	return store.RecordRestoreDrill(ctx, storage.RestoreDrillRecord{
		CheckedFiles: checked,
		PassedFiles:  passed,
		SnapshotOK:   snapOK,
		Status:       status,
		Summary:      fmt.Sprintf("Snapshot ok=%v · Verified %d/%d remote backup copies", snapOK, passed, checked),
	})
}

// SyncUserdataFromPeer pulls incremental userdata_oplog entries from peerRec
// over mTLS 1.3 and applies them deterministically.
func SyncUserdataFromPeer(ctx context.Context, store *storage.Store, localID peer.Identity, peerRec storage.PairedPeer) (int, error) {
	afterSeq, err := store.UserdataPeerCursor(ctx, peerRec.NodeID)
	if err != nil {
		return 0, err
	}
	cli := peer.NewPinnedHTTPClient(localID, peerRec.CertSHA256, 8*time.Second)
	u := fmt.Sprintf("https://%s/peer/v1/userdata/ops?afterSeq=%d", peerRec.Address, afterSeq)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	resp, err := cli.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("backup: userdata sync HTTP %d", resp.StatusCode)
	}
	var wire struct {
		Ops []storage.UserdataOp `json:"ops"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&wire); err != nil {
		return 0, err
	}
	return store.ApplyPeerUserdataOps(ctx, peerRec.NodeID, wire.Ops)
}
