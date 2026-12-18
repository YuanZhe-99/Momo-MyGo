package peer

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/YuanZhe-99/Momo-MyGo/internal/config"
	"github.com/YuanZhe-99/Momo-MyGo/internal/identity"
	"github.com/YuanZhe-99/Momo-MyGo/internal/storage"
)

// PeerProtocolVersion is the version of the mTLS /peer/v1 protocol.
// Version 2 adds deviceKind/preferredAv1Encoder negotiation and symmetric
// library sync under /peer/v1/sync/*. Peers advertising protocolVersion < 2
// are capped at "stream" mode.
const PeerProtocolVersion = 2

// DefaultDeviceKind returns the device_kind ("mobile" or "desktop") for the
// current runtime operating system.
func DefaultDeviceKind() string {
	return NormalizeDeviceKind("", runtime.GOOS)
}

// NormalizeDeviceKind returns "mobile" or "desktop", honoring an explicit
// value when valid and otherwise inferring from platform (android*/ios*).
func NormalizeDeviceKind(kind, platform string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case storage.DeviceKindMobile:
		return storage.DeviceKindMobile
	case storage.DeviceKindDesktop:
		return storage.DeviceKindDesktop
	}
	lp := strings.ToLower(strings.TrimSpace(platform))
	if strings.HasPrefix(lp, "android") || strings.HasPrefix(lp, "ios") {
		return storage.DeviceKindMobile
	}
	return storage.DeviceKindDesktop
}

// EffectiveSyncModeForProtocol caps a requested local sync mode when talking
// to an older peer whose protocolVersion is below 2 (downgrading "sync" to
// "stream" so legacy peers continue browsing and streaming cleanly).
func EffectiveSyncModeForProtocol(localMode string, remoteProtocolVersion int) string {
	if remoteProtocolVersion < 2 && localMode == storage.SyncModeSync {
		return storage.SyncModeStream
	}
	return localMode
}

type peerCtxKey struct{}

// WithCallerContext returns a child context carrying caller as the
// authenticated paired peer (primarily for handler tests and mounted routers).
func WithCallerContext(ctx context.Context, caller storage.PairedPeer) context.Context {
	return context.WithValue(ctx, peerCtxKey{}, caller)
}

// CallerFromContext returns the authenticated paired peer attached by mTLS middleware.
func CallerFromContext(ctx context.Context) (storage.PairedPeer, bool) {
	p, ok := ctx.Value(peerCtxKey{}).(storage.PairedPeer)
	return p, ok
}

// Server hosts the mutual-TLS 1.3 /peer/v1 HTTPS listener for one Momo MyGo
// node. It is started only when RemoteAccessEnabled is true.
type Server struct {
	mu                  sync.Mutex
	id                  Identity
	displayName         string
	store               *storage.Store
	pairing             *pairingManager
	mux                 *http.ServeMux
	srv                 *http.Server
	ln                  net.Listener
	onPaired            func(storage.PairedPeer)
	canTranscode        func() bool
	preferredAV1Encoder func() string
	deviceKind          string
}

// SetDisplayName updates the human-readable node name advertised during pairing
// and authenticated /peer/v1/ping responses.
func (s *Server) SetDisplayName(name string) {
	s.mu.Lock()
	s.displayName = strings.TrimSpace(name)
	s.mu.Unlock()
}

// DisplayName returns the server's current advertised display name.
func (s *Server) DisplayName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.displayName
}

// NewServer constructs a peer Server backed by id and store.
func NewServer(id Identity, displayName string, store *storage.Store, onPaired func(storage.PairedPeer)) *Server {
	s := &Server{
		id:          id,
		displayName: displayName,
		store:       store,
		pairing:     &pairingManager{},
		mux:         http.NewServeMux(),
		onPaired:    onPaired,
	}
	s.mux.HandleFunc("POST /peer/v1/pair", s.handlePair)
	s.mux.HandleFunc("GET /peer/v1/ping", s.requirePeer(s.handlePing))
	return s
}

// HandleAuthenticated registers an additional mTLS-authenticated peer route
// (used by Workflow 06 catalog sync and on-demand metadata handlers).
func (s *Server) HandleAuthenticated(pattern string, h http.HandlerFunc) {
	s.mux.HandleFunc(pattern, s.requirePeer(h))
}

// Start binds addr with TLS 1.3 (requesting client certificates so /pair and
// authenticated mTLS routes share one port securely).
func (s *Server) Start(addr string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln != nil {
		return nil
	}
	if strings.TrimSpace(addr) == "" {
		addr = config.DefaultPeerListenAddr
	}
	rawLn, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	tlsCfg := &tls.Config{
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{s.id.Certificate},
		ClientAuth:   tls.RequestClientCert,
	}
	tlsLn := tls.NewListener(rawLn, tlsCfg)
	srv := &http.Server{
		Handler:           s.mux,
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.ln = tlsLn
	s.srv = srv
	go func() {
		_ = srv.Serve(tlsLn)
	}()
	return nil
}

// Stop shuts down the peer TLS listener immediately.
func (s *Server) Stop(ctx context.Context) error {
	s.mu.Lock()
	srv := s.srv
	ln := s.ln
	s.srv = nil
	s.ln = nil
	s.mu.Unlock()
	if srv != nil {
		return srv.Shutdown(ctx)
	}
	if ln != nil {
		return ln.Close()
	}
	return nil
}

// Addr returns the bound listener address, or empty string when stopped.
func (s *Server) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ln == nil {
		return ""
	}
	return s.ln.Addr().String()
}

// Running reports whether the peer mTLS listener is currently active.
func (s *Server) Running() bool { return s.Addr() != "" }

// Identity returns this node's TLS Identity.
func (s *Server) Identity() Identity { return s.id }

// SetCanTranscodeFunc registers a callback reporting whether this node has a
// working FFmpeg binary for authorized live remote transcoding.
func (s *Server) SetCanTranscodeFunc(fn func() bool) {
	s.mu.Lock()
	s.canTranscode = fn
	s.mu.Unlock()
}

// CanTranscode reports whether this node advertises live transcoding support.
func (s *Server) CanTranscode() bool {
	s.mu.Lock()
	fn := s.canTranscode
	s.mu.Unlock()
	if fn == nil {
		return false
	}
	return fn()
}

// SetDeviceKind overrides the advertised device_kind ("desktop" or "mobile")
// returned in /pair and /ping responses.
func (s *Server) SetDeviceKind(kind string) {
	s.mu.Lock()
	s.deviceKind = NormalizeDeviceKind(kind, runtime.GOOS)
	s.mu.Unlock()
}

// DeviceKind returns the node's advertised device_kind ("desktop" or "mobile").
func (s *Server) DeviceKind() string {
	s.mu.Lock()
	k := s.deviceKind
	s.mu.Unlock()
	if k == "" {
		return DefaultDeviceKind()
	}
	return k
}

// SetPreferredAV1EncoderFunc registers an optional callback returning this
// node's preferred AV1 encoder label for /pair and /ping capability negotiation.
func (s *Server) SetPreferredAV1EncoderFunc(fn func() string) {
	s.mu.Lock()
	s.preferredAV1Encoder = fn
	s.mu.Unlock()
}

// PreferredAV1Encoder returns this node's advertised preferred AV1 encoder label.
func (s *Server) PreferredAV1Encoder() string {
	s.mu.Lock()
	fn := s.preferredAV1Encoder
	s.mu.Unlock()
	if fn == nil {
		return ""
	}
	return strings.TrimSpace(fn())
}

// AdvertisedAddr returns a client-connectable host:port for this server,
// replacing wildcard bind addresses (0.0.0.0 / ::) with a detected LAN IPv4
// address while preserving explicit hosts such as 127.0.0.1.
func (s *Server) AdvertisedAddr() string {
	addr := s.Addr()
	if addr == "" {
		return ""
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		if lan := preferredAdvertiseIPv4(); lan != "" {
			return net.JoinHostPort(lan, port)
		}
		return net.JoinHostPort("127.0.0.1", port)
	}
	return addr
}

func preferredAdvertiseIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return ""
	}
	var fallback string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip := ipNet.IP.To4()
			if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
				continue
			}
			if ip.IsPrivate() {
				return ip.String()
			}
			if fallback == "" {
				fallback = ip.String()
			}
		}
	}
	return fallback
}

// IssuePairingInvite generates a single-use 6-digit code and QR URI.
func (s *Server) IssuePairingInvite(ttl time.Duration) (PairingInvite, error) {
	addr := s.AdvertisedAddr()
	if addr == "" {
		return PairingInvite{}, errors.New("peer: remote access must be enabled before creating a pairing code")
	}
	return s.pairing.issue(s.id.NodeID, addr, s.id.CertSHA256, ttl)
}

func (s *Server) requirePeer(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
			http.Error(w, "client certificate required", http.StatusForbidden)
			return
		}
		fp := CertFingerprintHex(r.TLS.PeerCertificates[0].Raw)
		peerRec, err := s.store.GetPairedPeerByCert(r.Context(), fp)
		if err != nil {
			http.Error(w, "untrusted or revoked peer", http.StatusForbidden)
			return
		}
		_ = s.store.TouchPeerSeen(r.Context(), peerRec.NodeID, "")
		_ = s.store.SetPeerOnline(r.Context(), peerRec.NodeID, true)
		ctx := context.WithValue(r.Context(), peerCtxKey{}, peerRec)
		next(w, r.WithContext(ctx))
	}
}

type pairRequest struct {
	NodeID      identity.NodeID `json:"nodeId"`
	DisplayName string          `json:"displayName"`
	Platform    string          `json:"platform"`
	DeviceKind  string          `json:"deviceKind,omitempty"`
	PeerAddr    string          `json:"peerAddr"`
	Code        string          `json:"code"`
	Proof       string          `json:"proof"`
}

type pairResponse struct {
	ProtocolVersion     int             `json:"protocolVersion"`
	NodeID              identity.NodeID `json:"nodeId"`
	DisplayName         string          `json:"displayName"`
	Platform            string          `json:"platform"`
	DeviceKind          string          `json:"deviceKind,omitempty"`
	PreferredAV1Encoder string          `json:"preferredAv1Encoder,omitempty"`
	CertSHA256          string          `json:"certSha256"`
	Proof               string          `json:"proof"`
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	if r.TLS == nil || len(r.TLS.PeerCertificates) == 0 {
		http.Error(w, "client TLS certificate required for pairing", http.StatusForbidden)
		return
	}
	var req pairRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&req); err != nil {
		http.Error(w, "invalid pairing request", http.StatusBadRequest)
		return
	}
	if !identity.ValidID(string(req.NodeID)) || req.NodeID == s.id.NodeID {
		http.Error(w, "invalid peer nodeId", http.StatusBadRequest)
		return
	}
	clientDER := r.TLS.PeerCertificates[0].Raw
	if err := s.pairing.verifyAndConsume(req.Code, clientDER, s.id.CertDER, req.Proof); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}

	peerRec := storage.PairedPeer{
		NodeID:      req.NodeID,
		DisplayName: strings.TrimSpace(req.DisplayName),
		Address:     strings.TrimSpace(req.PeerAddr),
		CertSHA256:  CertFingerprintHex(clientDER),
		Platform:    req.Platform,
		DeviceKind:  NormalizeDeviceKind(req.DeviceKind, req.Platform),
		Online:      true,
	}
	if peerRec.DisplayName == "" {
		peerRec.DisplayName = "Peer PC"
	}
	if err := s.store.UpsertPairedPeer(r.Context(), peerRec); err != nil {
		http.Error(w, "failed to record peer", http.StatusInternalServerError)
		return
	}
	if s.onPaired != nil {
		s.onPaired(peerRec)
	}

	serverProof := hex.EncodeToString(computePairingProof(strings.ReplaceAll(strings.TrimSpace(req.Code), " ", ""), clientDER, s.id.CertDER, "server"))
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(pairResponse{
		ProtocolVersion:     PeerProtocolVersion,
		NodeID:              s.id.NodeID,
		DisplayName:         s.DisplayName(),
		Platform:            runtime.GOOS + "/" + runtime.GOARCH,
		DeviceKind:          s.DeviceKind(),
		PreferredAV1Encoder: s.PreferredAV1Encoder(),
		CertSHA256:          s.id.CertSHA256,
		Proof:               serverProof,
	})
}

// PingInfo carries the authenticated capability payload returned by
// GET /peer/v1/ping along with the measured round-trip time in milliseconds.
type PingInfo struct {
	OK                  bool            `json:"ok"`
	ProtocolVersion     int             `json:"protocolVersion"`
	NodeID              identity.NodeID `json:"nodeId"`
	DisplayName         string          `json:"displayName"`
	Platform            string          `json:"platform"`
	DeviceKind          string          `json:"deviceKind,omitempty"`
	PreferredAV1Encoder string          `json:"preferredAv1Encoder,omitempty"`
	CanTranscode        bool            `json:"canTranscode"`
	ServerAddr          string          `json:"serverAddr,omitempty"`
	RTTMs               int             `json:"-"`
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(PingInfo{
		OK:                  true,
		ProtocolVersion:     PeerProtocolVersion,
		NodeID:              s.id.NodeID,
		DisplayName:         s.DisplayName(),
		Platform:            runtime.GOOS + "/" + runtime.GOARCH,
		DeviceKind:          s.DeviceKind(),
		PreferredAV1Encoder: s.PreferredAV1Encoder(),
		CanTranscode:        s.CanTranscode(),
		ServerAddr:          s.AdvertisedAddr(),
	})
}

// PairWithPeer initiates a mutual TLS 1.3 pairing handshake against addr using
// a single-use 6-digit code and optional expectedCertSHA256 fingerprint pin.
func PairWithPeer(ctx context.Context, localID Identity, localName, localPeerAddr, addr, code, expectedCertSHA256 string) (storage.PairedPeer, error) {
	addr = strings.TrimSpace(addr)
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if addr == "" || len(code) != 6 {
		return storage.PairedPeer{}, errors.New("peer: address and 6-digit pairing code are required")
	}

	var serverDER []byte
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{Timeout: 8 * time.Second},
		Config: &tls.Config{
			MinVersion:         tls.VersionTLS13,
			Certificates:       []tls.Certificate{localID.Certificate},
			InsecureSkipVerify: true, // verified via expectedCertSHA256 pin + HMAC binding proof below
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("peer: server presented no certificate")
				}
				fp := CertFingerprintHex(rawCerts[0])
				if expectedCertSHA256 != "" && !strings.EqualFold(fp, strings.TrimSpace(expectedCertSHA256)) {
					return errors.New("peer: server TLS certificate fingerprint mismatch (possible MITM)")
				}
				serverDER = append([]byte(nil), rawCerts[0]...)
				return nil
			},
		},
	}

	// Probe TLS handshake first to obtain exact serverDER for HMAC binding.
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return storage.PairedPeer{}, fmt.Errorf("peer: connect %s: %w", addr, err)
	}
	_ = conn.Close()
	if len(serverDER) == 0 {
		return storage.PairedPeer{}, errors.New("peer: missing server certificate")
	}

	clientProof := hex.EncodeToString(computePairingProof(code, localID.CertDER, serverDER, "client"))
	cli := NewPinnedHTTPClient(localID, CertFingerprintHex(serverDER), 10*time.Second)

	payload, _ := json.Marshal(pairRequest{
		NodeID:      localID.NodeID,
		DisplayName: localName,
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		DeviceKind:  DefaultDeviceKind(),
		PeerAddr:    localPeerAddr,
		Code:        code,
		Proof:       clientProof,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+addr+"/peer/v1/pair", bytes.NewReader(payload))
	if err != nil {
		return storage.PairedPeer{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return storage.PairedPeer{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusOK {
		return storage.PairedPeer{}, fmt.Errorf("peer: pairing rejected (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var pr pairResponse
	if err := json.Unmarshal(body, &pr); err != nil {
		return storage.PairedPeer{}, err
	}
	wantServerProof := computePairingProof(code, localID.CertDER, serverDER, "server")
	gotServerProof, err := hex.DecodeString(pr.Proof)
	if err != nil || !hmac.Equal(gotServerProof, wantServerProof) {
		return storage.PairedPeer{}, errors.New("peer: server pairing proof verification failed")
	}

	return storage.PairedPeer{
		NodeID:      pr.NodeID,
		DisplayName: pr.DisplayName,
		Address:     addr,
		CertSHA256:  CertFingerprintHex(serverDER),
		Platform:    pr.Platform,
		DeviceKind:  NormalizeDeviceKind(pr.DeviceKind, pr.Platform),
		Online:      true,
	}, nil
}

// NewPinnedHTTPClient returns an HTTPS client enforcing TLS 1.3 mutual
// authentication with strict SHA-256 certificate pinning to expectedCertSHA256.
func NewPinnedHTTPClient(localID Identity, expectedCertSHA256 string, timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	want := strings.ToLower(strings.TrimSpace(expectedCertSHA256))
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				MinVersion:         tls.VersionTLS13,
				Certificates:       []tls.Certificate{localID.Certificate},
				InsecureSkipVerify: true, // strictly pinned in VerifyPeerCertificate below
				VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
					if len(rawCerts) == 0 {
						return errors.New("peer: missing remote certificate")
					}
					if CertFingerprintHex(rawCerts[0]) != want {
						return errors.New("peer: certificate pin mismatch")
					}
					return nil
				},
			},
		},
	}
}

// NewPinnedStreamingHTTPClient returns a pinned mTLS 1.3 HTTPS client suitable
// for long-running streaming or chunked Range transfers. Unlike
// NewPinnedHTTPClient (which substitutes a 10s whole-request Timeout when passed
// 0), it leaves Client.Timeout at 0 so per-chunk context deadlines control body
// reads, while bounding connection setup and response headers.
// Inputs: localID, expectedCertSHA256, and responseHeaderTimeout (defaults to 30s).
// Returns: a configured *http.Client with Timeout == 0.
func NewPinnedStreamingHTTPClient(localID Identity, expectedCertSHA256 string, responseHeaderTimeout time.Duration) *http.Client {
	if responseHeaderTimeout <= 0 {
		responseHeaderTimeout = 30 * time.Second
	}
	cli := NewPinnedHTTPClient(localID, expectedCertSHA256, 10*time.Second)
	cli.Timeout = 0
	if tr, ok := cli.Transport.(*http.Transport); ok && tr != nil {
		tr.DialContext = (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext
		tr.TLSHandshakeTimeout = 10 * time.Second
		tr.ResponseHeaderTimeout = responseHeaderTimeout
		tr.IdleConnTimeout = 90 * time.Second
	}
	return cli
}

// PingPeer sends an authenticated mTLS GET /peer/v1/ping and returns RTT in ms.
func PingPeer(ctx context.Context, localID Identity, peerRec storage.PairedPeer) (int, error) {
	info, err := PingPeerInfo(ctx, localID, peerRec)
	if err != nil {
		return 0, err
	}
	return info.RTTMs, nil
}

// PingPeerInfo sends an authenticated mTLS GET /peer/v1/ping and returns the
// peer's protocol version, device kind, optional preferred AV1 encoder, and RTT.
func PingPeerInfo(ctx context.Context, localID Identity, peerRec storage.PairedPeer) (PingInfo, error) {
	if strings.TrimSpace(peerRec.Address) == "" {
		return PingInfo{}, errors.New("peer: empty address")
	}
	cli := NewPinnedHTTPClient(localID, peerRec.CertSHA256, 5*time.Second)
	defer cli.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+peerRec.Address+"/peer/v1/ping", nil)
	if err != nil {
		return PingInfo{}, err
	}
	start := time.Now()
	resp, err := cli.Do(req)
	if err != nil {
		return PingInfo{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusForbidden {
		return PingInfo{}, errors.New("peer: access revoked (403)")
	}
	if resp.StatusCode != http.StatusOK {
		return PingInfo{}, fmt.Errorf("peer: ping HTTP %d", resp.StatusCode)
	}
	var info PingInfo
	if err := json.NewDecoder(io.LimitReader(resp.Body, 32<<10)).Decode(&info); err != nil {
		return PingInfo{}, err
	}
	if info.ProtocolVersion <= 0 {
		info.ProtocolVersion = 1
	}
	info.DeviceKind = NormalizeDeviceKind(info.DeviceKind, info.Platform)
	info.RTTMs = int(time.Since(start).Milliseconds())
	return info, nil
}
