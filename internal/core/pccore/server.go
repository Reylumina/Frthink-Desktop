// Package pccore implements the local PC Core HTTP server that pairs with
// Android v0.8.227 and v0.8.236 over LAN or Tailscale, exposing health, event
// replay, heavy distillation jobs, conflict resolution, and body sync
// endpoints.
package pccore

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// MinDeviceTokenLen is the minimum PC Core device token length required by
// paired Android clients.
const MinDeviceTokenLen = 32

// GenerateDeviceToken returns a cryptographically random 48-character hex token.
func GenerateDeviceToken() (string, error) {
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// LocalInterfaceIPs returns LAN private IPv4 addresses and Tailscale CGNAT
// (100.64.0.0/10) addresses for display in the PC Core pairing UI.
func LocalInterfaceIPs() (lanIPs, tailscaleIPs []string) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, nil
	}
	cgnat := netip.MustParsePrefix("100.64.0.0/10")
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
			ip4 := ipNet.IP.To4()
			if ip4 == nil {
				continue
			}
			addr, ok := netip.AddrFromSlice(ip4)
			if !ok {
				continue
			}
			if cgnat.Contains(addr) {
				tailscaleIPs = append(tailscaleIPs, addr.String())
			} else if addr.IsPrivate() {
				lanIPs = append(lanIPs, addr.String())
			}
		}
	}
	return lanIPs, tailscaleIPs
}

// DistillChunkFunc is called by the distillation runner to process a source
// text against an optional baseline and emit a VerifiedPatch.
type DistillChunkFunc func(ctx context.Context, sourceText string, baseline *models.DistillationBaseline, onProgress func(done, total int, stage string)) (models.VerifiedPatch, error)

// Server hosts the PC Core HTTP API.
type Server struct {
	store       *store.Store
	diagnostics *diagnostics.Recorder
	appVersion  string
	distillFn   DistillChunkFunc

	mu             sync.RWMutex
	bodySyncMu     sync.Mutex
	jobWG          sync.WaitGroup
	isProjectOpen  func(projectID string) bool
	onBodyConflict func(projectID string, recovery models.BodyRecoveryPoint)
	token          string
	modelName      string
	server         *http.Server
	listenAddr     string
	running        bool
	stopping       bool

	sources     map[string]storedSource
	sourceOrder []string
	sourceBytes int
	// sourceByteBudget bounds retained source text in memory. It defaults to
	// maxStoredSourceBytes and is a field so tests can exercise eviction with
	// small payloads.
	sourceByteBudget int
	jobs             map[string]models.DistillationJob
	idempotency      map[string]string
	jobOrder         []string
	patches          map[string]models.VerifiedPatch
	patchOrder       []string
	patchBytes       int
	patchByteBudget  int
	conflicts        map[string]map[string]models.ConflictCase
	cancels          map[string]context.CancelFunc
	events           []models.DistillationEvent
	nextSeq          int64
}

type storedSource struct {
	meta models.DistillationSource
	text string
	sha  string
}

// NewServer constructs a PC Core Server backed by st and diag.
func NewServer(st *store.Store, diag *diagnostics.Recorder, appVersion string, distillFn DistillChunkFunc) *Server {
	return &Server{
		store:            st,
		diagnostics:      diag,
		appVersion:       appVersion,
		distillFn:        distillFn,
		sources:          make(map[string]storedSource),
		sourceByteBudget: maxStoredSourceBytes,
		jobs:             make(map[string]models.DistillationJob),
		idempotency:      make(map[string]string),
		patches:          make(map[string]models.VerifiedPatch),
		patchByteBudget:  maxStoredPatchBytes,
		conflicts:        make(map[string]map[string]models.ConflictCase),
		cancels:          make(map[string]context.CancelFunc),
	}
}

// SetProjectOpenCheck registers a guard that reports whether a project is
// currently open in the desktop editor so remote body-sync will not clobber it.
func (s *Server) SetProjectOpenCheck(fn func(projectID string) bool) {
	s.mu.Lock()
	s.isProjectOpen = fn
	s.mu.Unlock()
}

// SetBodyConflictHandler registers a callback invoked when a remote body-sync
// operation detects a version conflict and produces a BodyRecoveryPoint.
func (s *Server) SetBodyConflictHandler(fn func(projectID string, recovery models.BodyRecoveryPoint)) {
	s.mu.Lock()
	s.onBodyConflict = fn
	s.mu.Unlock()
}

// SetModelName updates the model label reported by /v1/distillation/capabilities.
func (s *Server) SetModelName(name string) {
	s.mu.Lock()
	s.modelName = name
	s.mu.Unlock()
}

// Start binds and serves the PC Core HTTP API. bindMode is models.CoreBindLoopback,
// CoreBindLAN or CoreBindTailscale; non-loopback modes require len(token) >=
// MinDeviceTokenLen.
func (s *Server) Start(port int, token, bindMode string) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("无效端口: %d", port)
	}
	if bindMode != models.CoreBindLoopback && len(strings.TrimSpace(token)) < MinDeviceTokenLen {
		return fmt.Errorf("非本机回环监听需要至少 %d 位的设备令牌", MinDeviceTokenLen)
	}

	s.Stop()

	var host string
	switch bindMode {
	case models.CoreBindLoopback:
		host = "127.0.0.1"
	case models.CoreBindLAN:
		host = "0.0.0.0"
	case models.CoreBindTailscale:
		_, ts := LocalInterfaceIPs()
		if len(ts) == 0 {
			return fmt.Errorf("未检测到 Tailscale 虚拟网卡地址（100.64.0.0/10）")
		}
		host = ts[0]
	default:
		return fmt.Errorf("不支持的监听模式: %q", bindMode)
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	s.mu.Lock()
	s.token = strings.TrimSpace(token)
	s.server = srv
	s.listenAddr = ln.Addr().String()
	s.running = true
	s.stopping = false
	s.mu.Unlock()

	go func() {
		err := srv.Serve(ln)
		if err != nil && !errors.Is(err, http.ErrServerClosed) && s.diagnostics != nil {
			s.diagnostics.Record(models.DiagnosticEvent{
				Operation: "pc_core_server",
				Stage:     "serve",
				Result:    "error",
				Failure:   err.Error(),
			})
		}
		s.mu.Lock()
		if s.server == srv {
			s.running = false
		}
		s.mu.Unlock()
	}()
	return nil
}

// Stop gracefully shuts down the HTTP server if running.
func (s *Server) Stop() {
	s.mu.Lock()
	srv := s.server
	s.server = nil
	s.running = false
	s.listenAddr = ""
	s.stopping = true
	s.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
		cancel()
	}
	s.mu.Lock()
	for _, cancel := range s.cancels {
		cancel()
	}
	s.cancels = make(map[string]context.CancelFunc)
	s.mu.Unlock()
	s.jobWG.Wait()
	s.mu.Lock()
	s.sources = make(map[string]storedSource)
	s.sourceOrder = nil
	s.sourceBytes = 0
	s.patches = make(map[string]models.VerifiedPatch)
	s.patchOrder = nil
	s.patchBytes = 0
	s.conflicts = make(map[string]map[string]models.ConflictCase)
	s.stopping = false
	s.mu.Unlock()
}

// Status reports whether the server is listening and its bound address.
func (s *Server) Status() (running bool, addr string) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.running, s.listenAddr
}

// Handler returns the http.Handler for direct testing or serving.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/v1/health", s.withAuth(s.handleHealth))
	mux.HandleFunc("/v1/launcher/health", s.withAuth(s.handleLauncherHealth))
	mux.HandleFunc("/v1/events", s.withAuth(s.handleEvents))
	mux.HandleFunc("/v1/events/replay", s.withAuth(s.handleEventsReplay))
	mux.HandleFunc("/v1/distillation/capabilities", s.withAuth(s.handleCapabilities))
	mux.HandleFunc("/v1/distillation/sources", s.withAuth(s.handleSources))
	mux.HandleFunc("/v1/distillation/sources/", s.withAuth(s.handleSourceByID))
	mux.HandleFunc("/v1/distillation/jobs", s.withAuth(s.handleJobs))
	mux.HandleFunc("/v1/distillation/jobs/", s.withAuth(s.handleJobByID))
	mux.HandleFunc("/v1/distillation/conflicts/", s.withAuth(s.handleResolveConflict))
	mux.HandleFunc("/v1/body-sync/session", s.withAuth(s.handleBodySyncSession))
	mux.HandleFunc("/v1/body-sync/locks", s.withAuth(s.handleBodySyncLocks))
	mux.HandleFunc("/v1/body-sync/operations", s.withAuth(s.handleBodySyncOperations))
	mux.HandleFunc("/v1/tombstones", s.withAuth(s.handleTombstones))
	return mux
}

func (s *Server) withAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.RLock()
		tok := s.token
		s.mu.RUnlock()

		if tok != "" {
			auth := strings.TrimSpace(r.Header.Get("Authorization"))
			const prefix = "Bearer "
			if !strings.HasPrefix(auth, prefix) {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
				return
			}
			got := strings.TrimSpace(strings.TrimPrefix(auth, prefix))
			if subtle.ConstantTimeCompare([]byte(got), []byte(tok)) != 1 {
				writeJSONError(w, http.StatusUnauthorized, "unauthorized", "invalid device token")
				return
			}
		}
		next(w, r)
	}
}

func (s *Server) emitEvent(typ, jobID, sourceID, stage, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitEventLocked(typ, jobID, sourceID, stage, msg)
}

func (s *Server) emitEventLocked(typ, jobID, sourceID, stage, msg string) {
	s.nextSeq++
	ev := models.DistillationEvent{
		Seq:       s.nextSeq,
		Type:      typ,
		JobID:     jobID,
		SourceID:  sourceID,
		Stage:     stage,
		Message:   msg,
		Timestamp: time.Now().UnixMilli(),
	}
	s.events = append(s.events, ev)
	if len(s.events) > 1000 {
		s.events = append([]models.DistillationEvent(nil), s.events[len(s.events)-1000:]...)
	}
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"service":  "frthink-pc-core",
		"version":  s.appVersion,
		"protocol": "frthink-agent-connection-v1",
	})
}

func (s *Server) handleLauncherHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":            "ok",
		"ready":             true,
		"distillationReady": true,
	})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	s.handleEventsReplay(w, r)
}

func (s *Server) handleEventsReplay(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	afterSeq, _ := strconv.ParseInt(r.URL.Query().Get("after_seq"), 10, 64)
	s.mu.RLock()
	var out []models.DistillationEvent
	for _, ev := range s.events {
		if ev.Seq > afterSeq {
			out = append(out, ev)
		}
	}
	lastSeq := s.nextSeq
	s.mu.RUnlock()
	if out == nil {
		out = []models.DistillationEvent{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"events":  out,
		"lastSeq": lastSeq,
	})
}

func (s *Server) handleCapabilities(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	s.mu.RLock()
	modelName := s.modelName
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, models.DistillationCapabilities{
		Schema:        models.DistillationPatchSchemaVersion,
		ContextTokens: 32768,
		ChunkChars:    12000,
		OverlapChars:  750,
		FTS:           "trigram",
		Preemptible:   true,
		Model:         modelName,
		Backend:       "frthink-desktop-core",
	})
}

const maxJSONBodyBytes = 32 << 20

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeJSONError(w, http.StatusRequestEntityTooLarge, "payload_too_large", err.Error())
			return false
		}
		writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{
		"error":   code,
		"message": msg,
		"detail":  msg,
	})
}
