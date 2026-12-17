// Package watcher monitors registered library roots with a debounced file
// stability check so newly copied local or NAS media files are only scanned
// once their size and modification time settle.
package watcher

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

type fileSig struct {
	size    int64
	mtimeNs int64
}

type pendingState struct {
	sig        fileSig
	quietPolls int
}

// Watcher polls configured library roots and fires onReady only after newly
// added or modified video/NFO files stop changing across quietPolls consecutive
// observations.
type Watcher struct {
	mu           sync.Mutex
	store        *storage.Store
	quietPolls   int
	onReady      func(context.Context, identity.LibraryID)
	known        map[string]fileSig
	pending      map[string]pendingState
	initialized  bool
	pollInterval time.Duration
}

// New creates a Watcher for store that invokes onReady whenever a library has
// newly stabilized files.
// Inputs: store, pollInterval (defaults to 5s), quietPolls (defaults to 2), onReady callback.
func New(store *storage.Store, pollInterval time.Duration, quietPolls int, onReady func(context.Context, identity.LibraryID)) *Watcher {
	if pollInterval <= 0 {
		pollInterval = 5 * time.Second
	}
	if quietPolls <= 0 {
		quietPolls = 2
	}
	return &Watcher{
		store:        store,
		quietPolls:   quietPolls,
		onReady:      onReady,
		known:        map[string]fileSig{},
		pending:      map[string]pendingState{},
		pollInterval: pollInterval,
	}
}

// Run polls library roots until ctx is cancelled.
func (w *Watcher) Run(ctx context.Context) {
	_, _ = w.Poll(ctx)
	ticker := time.NewTicker(w.pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = w.Poll(ctx)
		}
	}
}

// Poll performs one stability observation pass across all library roots and
// returns the LibraryIDs that became ready and triggered onReady.
func (w *Watcher) Poll(ctx context.Context) ([]identity.LibraryID, error) {
	libs, err := w.store.ListLibraries(ctx)
	if err != nil {
		return nil, err
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	if !w.initialized {
		for _, lib := range libs {
			for _, root := range lib.Roots {
				for p, sig := range snapshotRoot(ctx, root) {
					w.known[p] = sig
				}
			}
		}
		w.initialized = true
		return nil, nil
	}

	readyLibs := map[identity.LibraryID]bool{}
	for _, lib := range libs {
		for _, root := range lib.Roots {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			st, statErr := os.Stat(root)
			if statErr != nil || !st.IsDir() {
				// Root offline (e.g. unmounted external drive or NAS): retain known/pending safely.
				continue
			}
			cur := snapshotRoot(ctx, root)
			rootPrefix := filepath.Clean(root) + string(filepath.Separator)
			for p := range w.pending {
				if strings.HasPrefix(p, rootPrefix) {
					if _, stillThere := cur[p]; !stillThere {
						delete(w.pending, p)
					}
				}
			}
			for p, sig := range cur {
				if prev, ok := w.known[p]; ok && prev == sig {
					continue
				}
				ps, exists := w.pending[p]
				if !exists || ps.sig != sig {
					w.pending[p] = pendingState{sig: sig, quietPolls: 1}
					continue
				}
				ps.quietPolls++
				if ps.quietPolls >= w.quietPolls {
					w.known[p] = sig
					delete(w.pending, p)
					readyLibs[lib.LibraryID] = true
				} else {
					w.pending[p] = ps
				}
			}
		}
	}

	var triggered []identity.LibraryID
	for lid := range readyLibs {
		triggered = append(triggered, lid)
	}
	for _, lid := range triggered {
		if w.onReady != nil {
			w.onReady(ctx, lid)
		}
	}
	return triggered, nil
}

func snapshotRoot(ctx context.Context, root string) map[string]fileSig {
	out := map[string]fileSig{}
	st, err := os.Stat(root)
	if err != nil || !st.IsDir() {
		return out
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || ctx.Err() != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if !isWatchedExt(d.Name()) {
			return nil
		}
		fi, err := d.Info()
		if err != nil {
			return nil
		}
		out[filepath.Clean(path)] = fileSig{size: fi.Size(), mtimeNs: fi.ModTime().UnixNano()}
		return nil
	})
	return out
}

func isWatchedExt(name string) bool {
	if strings.HasSuffix(strings.ToLower(name), ".momo-part") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mkv", ".mov", ".m4v", ".webm", ".avi", ".ts", ".m2ts", ".nfo":
		return true
	default:
		return false
	}
}
