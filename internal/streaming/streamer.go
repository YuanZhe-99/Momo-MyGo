// Package streaming manages ephemeral loopback playback tickets for remote
// mTLS Direct Play (HTTP Range proxy) and optional FFmpeg live remux/transcode
// streams that never touch or modify original media files.
package streaming

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"strconv"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/peer"
	"github.com/YuanZhe-99/Momo-MyGo/internal/resolver"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// Ticket describes one short-lived local loopback playback session.
type Ticket struct {
	ID             string
	Mode           string // direct_play, direct_stream, live_transcode
	MaxHeight      int
	MaxBitrateKbps int
	IsLocal        bool
	LocalPath      string
	Peer           storage.PairedPeer
	FileID         identity.FileID
	ExpiresAt      time.Time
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

// RevokePeer invalidates every active playback ticket referencing peerNodeID
// (called immediately when a peer is revoked).
func (m *Manager) RevokePeer(peerNodeID identity.NodeID) {
	m.mu.Lock()
	for id, t := range m.tickets {
		if !t.IsLocal && t.Peer.NodeID == peerNodeID {
			delete(m.tickets, id)
		}
	}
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

	if !t.IsLocal {
		m.proxyRemoteRange(w, r, t)
		return
	}
	switch t.Mode {
	case resolver.ModeDirectStream, resolver.ModeLiveTranscode:
		m.serveFFmpegPipe(w, r, t)
	default:
		http.ServeFile(w, r, t.LocalPath)
	}
}

func (m *Manager) proxyRemoteRange(w http.ResponseWriter, r *http.Request, t Ticket) {
	cli := peer.NewPinnedHTTPClient(m.localID, t.Peer.CertSHA256, 0)
	targetURL := "https://" + t.Peer.Address + "/peer/v1/files/" + string(t.FileID) + "/stream"
	if t.Mode == resolver.ModeDirectStream || t.Mode == resolver.ModeLiveTranscode {
		q := url.Values{}
		q.Set("mode", t.Mode)
		if t.MaxHeight > 0 {
			q.Set("height", strconv.Itoa(t.MaxHeight))
		}
		if t.MaxBitrateKbps > 0 {
			q.Set("bitrate", strconv.Itoa(t.MaxBitrateKbps))
		}
		targetURL += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, targetURL, nil)
	if err != nil {
		http.Error(w, "bad remote stream request", http.StatusBadGateway)
		return
	}
	if rng := r.Header.Get("Range"); rng != "" && t.Mode == resolver.ModeDirectPlay {
		req.Header.Set("Range", rng)
	}
	resp, err := cli.Do(req)
	if err != nil {
		http.Error(w, "remote peer unreachable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	for _, hdr := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "X-Momo-Delivery-Mode", "X-Momo-Transcode-Height"} {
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

	args := peer.BuildFFmpegLiveArgs(t.LocalPath, t.Mode, t.MaxHeight, t.MaxBitrateKbps)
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
	w.Header().Set("X-Momo-Delivery-Mode", t.Mode)
	if t.Mode == resolver.ModeLiveTranscode {
		nh, _, _ := peer.NormalizeTranscodeProfile(t.MaxHeight, t.MaxBitrateKbps)
		w.Header().Set("X-Momo-Transcode-Height", strconv.Itoa(nh))
	}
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
