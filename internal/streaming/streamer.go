// Package streaming manages ephemeral loopback playback tickets for remote
// mTLS Direct Play (HTTP Range proxy) and optional FFmpeg live remux/transcode
// streams that never touch or modify original media files.
package streaming

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os/exec"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// Ticket describes one short-lived local loopback playback session.
type Ticket struct {
	ID        string
	Mode      string // direct_play, direct_stream, live_transcode
	IsLocal   bool
	LocalPath string
	Peer      storage.PairedPeer
	FileID    identity.FileID
	ExpiresAt time.Time
}

// Manager issues and serves short-lived 128-bit loopback stream tickets.
type Manager struct {
	mu      sync.RWMutex
	localID peer.Identity
	tickets map[string]Ticket
}

// NewManager constructs a stream ticket Manager bound to localID.
func NewManager(localID peer.Identity) *Manager {
	return &Manager{
		localID: localID,
		tickets: map[string]Ticket{},
	}
}

// CanLiveTranscode reports whether ffmpeg is available on PATH for live
// remuxing (direct_stream) or on-demand playback transcoding.
func CanLiveTranscode() bool {
	_, err := exec.LookPath("ffmpeg")
	return err == nil
}

// Issue registers a new 128-bit random loopback playback ticket valid for ttl.
func (m *Manager) Issue(t Ticket, ttl time.Duration) string {
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	t.ID = string(identity.NewFileID())
	t.ExpiresAt = time.Now().UTC().Add(ttl)
	m.mu.Lock()
	m.tickets[t.ID] = t
	m.mu.Unlock()
	return t.ID
}

// Revoke deletes an active playback ticket.
func (m *Manager) Revoke(ticketID string) {
	m.mu.Lock()
	delete(m.tickets, ticketID)
	m.mu.Unlock()
}

// ServeHTTP serves GET /stream/{ticketID} on loopback for Direct Play (local
// or pinned mTLS 1.3 Range proxy) and temporary FFmpeg live remux/transcode.
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tid := r.PathValue("ticketID")
	m.mu.RLock()
	t, ok := m.tickets[tid]
	m.mu.RUnlock()
	if !ok || time.Now().UTC().After(t.ExpiresAt) {
		http.Error(w, "invalid or expired stream ticket", http.StatusUnauthorized)
		return
	}

	switch t.Mode {
	case resolver.ModeDirectStream, resolver.ModeLiveTranscode:
		m.serveFFmpegPipe(w, r, t)
	default:
		if t.IsLocal {
			http.ServeFile(w, r, t.LocalPath)
			return
		}
		m.proxyRemoteRange(w, r, t)
	}
}

func (m *Manager) proxyRemoteRange(w http.ResponseWriter, r *http.Request, t Ticket) {
	cli := peer.NewPinnedHTTPClient(m.localID, t.Peer.CertSHA256, 0)
	targetURL := "https://" + t.Peer.Address + "/peer/v1/files/" + string(t.FileID) + "/stream"
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		http.Error(w, "bad remote stream request", http.StatusBadGateway)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" {
		req.Header.Set("Range", rng)
	}
	resp, err := cli.Do(req)
	if err != nil {
		http.Error(w, "remote peer unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges"} {
		if v := resp.Header.Get(hdr); v != "" {
			w.Header().Set(hdr, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func (m *Manager) serveFFmpegPipe(w http.ResponseWriter, r *http.Request, t Ticket) {
	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		http.Error(w, "ffmpeg not installed for live transcoding", http.StatusServiceUnavailable)
		return
	}
	if !t.IsLocal || t.LocalPath == "" {
		http.Error(w, "live transcoding requires local input path", http.StatusBadRequest)
		return
	}

	var args []string
	if t.Mode == resolver.ModeDirectStream {
		// Lossless remux to fragmented MP4 pipe — never touches the original file!
		args = []string{
			"-hide_banner", "-loglevel", "error",
			"-i", t.LocalPath,
			"-c", "copy",
			"-f", "mp4", "-movflags", "frag_keyframe+empty_moov",
			"pipe:1",
		}
	} else {
		// Temporary 720p H.264 + AAC live stream — never modifies or replaces originals!
		args = []string{
			"-hide_banner", "-loglevel", "error",
			"-i", t.LocalPath,
			"-vf", "scale=-2:720",
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
			"-c:a", "aac", "-b:a", "128k",
			"-f", "mp4", "-movflags", "frag_keyframe+empty_moov",
			"pipe:1",
		}
	}

	cmd := exec.CommandContext(r.Context(), ffmpegPath, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		http.Error(w, "failed to open transcode pipe", http.StatusInternalServerError)
		return
	}
	if err := cmd.Start(); err != nil {
		http.Error(w, "failed to start ffmpeg", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "video/mp4")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, stdout)
	_ = cmd.Wait()
}

// StreamError reports a playback routing or permission failure.
var ErrNoPlayableSource = errors.New("streaming: no playable source available")

// ProbePeerRTT returns cached or live RTT in ms; helper for callers.
func ProbePeerRTT(ctx context.Context, localID peer.Identity, p storage.PairedPeer) (int, error) {
	return peer.PingPeer(ctx, localID, p)
}
