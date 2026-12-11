// Package pccore implements the local PC Core HTTP server that pairs with
// Android v0.8.227 over LAN or Tailscale, exposing health, event replay,
// heavy distillation jobs, conflict resolution, and body sync endpoints.
package pccore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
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
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

// MinDeviceTokenLen is the minimum PC Core device token length required by
// Android v0.8.227.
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
	isProjectOpen  func(projectID string) bool
	onBodyConflict func(projectID string, recovery models.BodyRecoveryPoint)
	token          string
	modelName      string
	server         *http.Server
	listenAddr     string
	running        bool

	sources     map[string]storedSource
	jobs        map[string]models.DistillationJob
	idempotency map[string]string
	jobOrder    []string
	patches     map[string]models.VerifiedPatch
	conflicts   map[string]models.ConflictCase
	cancels     map[string]context.CancelFunc
	events      []models.DistillationEvent
	nextSeq     int64
}

type storedSource struct {
	meta models.DistillationSource
	text string
	sha  string
}

// NewServer constructs a PC Core Server backed by st and diag.
func NewServer(st *store.Store, diag *diagnostics.Recorder, appVersion string, distillFn DistillChunkFunc) *Server {
	return &Server{
		store:       st,
		diagnostics: diag,
		appVersion:  appVersion,
		distillFn:   distillFn,
		sources:     make(map[string]storedSource),
		jobs:        make(map[string]models.DistillationJob),
		idempotency: make(map[string]string),
		patches:     make(map[string]models.VerifiedPatch),
		conflicts:   make(map[string]models.ConflictCase),
		cancels:     make(map[string]context.CancelFunc),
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

// Start binds and serves the PC Core HTTP API. bindMode is "loopback", "lan",
// or "tailscale"; non-loopback modes require len(token) >= MinDeviceTokenLen.
func (s *Server) Start(port int, token, bindMode string) error {
	if port <= 0 || port > 65535 {
		return fmt.Errorf("无效端口: %d", port)
	}
	if bindMode != "loopback" && len(strings.TrimSpace(token)) < MinDeviceTokenLen {
		return fmt.Errorf("非本机回环监听需要至少 %d 位的设备令牌", MinDeviceTokenLen)
	}

	s.Stop()

	host := "0.0.0.0"
	if bindMode == "loopback" {
		host = "127.0.0.1"
	} else if bindMode == "tailscale" {
		_, ts := LocalInterfaceIPs()
		if len(ts) == 0 {
			return fmt.Errorf("未检测到 Tailscale 虚拟网卡地址（100.64.0.0/10）")
		}
		host = ts[0]
	}
	addr := fmt.Sprintf("%s:%d", host, port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}

	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	s.mu.Lock()
	s.token = strings.TrimSpace(token)
	s.server = srv
	s.listenAddr = ln.Addr().String()
	s.running = true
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
	for _, cancel := range s.cancels {
		cancel()
	}
	s.cancels = make(map[string]context.CancelFunc)
	s.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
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
	s.mu.Unlock()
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

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		s.mu.RLock()
		out := make([]models.DistillationSource, 0, len(s.sources))
		for _, src := range s.sources {
			out = append(out, src.meta)
		}
		s.mu.RUnlock()
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		writeJSON(w, http.StatusOK, models.DistillationSourceListResponse{Sources: out})
	case http.MethodPost:
		var req models.CreateSourceRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		if strings.TrimSpace(req.Text) == "" {
			writeJSONError(w, http.StatusBadRequest, "empty_source", "text is required")
			return
		}
		sum := sha256.Sum256([]byte(req.Text))
		sha := hex.EncodeToString(sum[:])

		s.mu.Lock()
		for _, existing := range s.sources {
			if existing.sha == sha {
				dup := existing.meta
				dup.Duplicate = true
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, dup)
				return
			}
		}
		id := models.NewID()
		meta := models.DistillationSource{
			ID:        id,
			Title:     req.Title,
			CharCount: utf8.RuneCountInString(req.Text),
			State:     "ready",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		s.sources[id] = storedSource{meta: meta, text: req.Text, sha: sha}
		s.mu.Unlock()
		writeJSON(w, http.StatusCreated, meta)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleSourceByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/distillation/sources/")
	s.mu.RLock()
	src, ok := s.sources[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "source not found")
		return
	}
	writeJSON(w, http.StatusOK, src.meta)
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		s.mu.RLock()
		out := make([]models.DistillationJob, 0, len(s.jobOrder))
		for i := len(s.jobOrder) - 1; i >= 0; i-- {
			if job, ok := s.jobs[s.jobOrder[i]]; ok {
				out = append(out, job)
			}
		}
		s.mu.RUnlock()
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		writeJSON(w, http.StatusOK, models.DistillationJobListResponse{Jobs: out})
	case http.MethodPost:
		var req models.CreateJobRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		s.mu.RLock()
		src, ok := s.sources[req.SourceID]
		var existingJob models.DistillationJob
		hasExisting := false
		if key := strings.TrimSpace(req.IdempotencyKey); key != "" {
			if prevID, found := s.idempotency[key]; found {
				if prevJob, jobOK := s.jobs[prevID]; jobOK {
					existingJob = prevJob
					hasExisting = true
				}
			}
		}
		s.mu.RUnlock()
		if hasExisting {
			writeJSON(w, http.StatusOK, existingJob)
			return
		}
		if !ok {
			writeJSONError(w, http.StatusNotFound, "source_not_found", "unknown sourceId")
			return
		}
		jobID := models.NewID()
		now := time.Now().UTC().Format(time.RFC3339)
		job := models.DistillationJob{
			ID:        jobID,
			SourceID:  req.SourceID,
			State:     "queued",
			Stage:     0,
			CreatedAt: now,
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.mu.Lock()
		s.jobs[jobID] = job
		s.jobOrder = append(s.jobOrder, jobID)
		s.cancels[jobID] = cancel
		if key := strings.TrimSpace(req.IdempotencyKey); key != "" {
			s.idempotency[key] = jobID
		}
		s.mu.Unlock()

		s.emitEvent("distillation.job.queued", jobID, req.SourceID, "queued", "已加入蒸馏队列")
		go s.runDistillationJob(ctx, jobID, src, req.Baseline)
		writeJSON(w, http.StatusCreated, job)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) runDistillationJob(ctx context.Context, jobID string, src storedSource, baseline *models.DistillationBaseline) {
	defer func() {
		s.mu.Lock()
		if cancel, ok := s.cancels[jobID]; ok {
			cancel()
			delete(s.cancels, jobID)
		}
		s.mu.Unlock()
	}()
	started := time.Now().UnixMilli()
	startedISO := time.Now().UTC().Format(time.RFC3339)
	s.updateJob(jobID, func(j *models.DistillationJob) {
		j.State = "running"
		j.Stage = 1
		j.StartedAt = startedISO
		j.Rounds = 1
	})
	s.emitEvent("distillation.job.started", jobID, src.meta.ID, "extracting", "开始重型蒸馏")

	var patch models.VerifiedPatch
	var err error
	if s.distillFn != nil {
		patch, err = s.distillFn(ctx, src.text, baseline, func(done, total int, stage string) {
			prog := 0.0
			if total > 0 {
				prog = float64(done) / float64(total)
			}
			stageNum := 1
			if stage == "merging" {
				stageNum = 2
			}
			s.updateJob(jobID, func(j *models.DistillationJob) {
				j.ChunksDone = done
				j.ChunksTotal = total
				j.Stage = stageNum
				j.Progress = prog
			})
			s.emitEvent("distillation.job.stage_changed", jobID, src.meta.ID, stage, fmt.Sprintf("%d/%d", done, total))
		})
	} else {
		patch = models.VerifiedPatch{
			SchemaVersion:  models.DistillationPatchSchemaVersion,
			SourceID:       src.meta.ID,
			BaselineSHA256: src.sha,
			Cursor: models.DistillationCursor{
				ProcessedUTF16: len(utf16.Encode([]rune(src.text))),
				PrefixHash:     src.sha,
			},
		}
	}

	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		finishedISO := time.Now().UTC().Format(time.RFC3339)
		s.updateJob(jobID, func(j *models.DistillationJob) {
			j.State = "cancelled"
			j.Stage = -1
			j.FinishedAt = finishedISO
		})
		s.emitEvent("distillation.job.cancelled", jobID, src.meta.ID, "cancelled", "任务已取消")
		return
	}
	if err != nil {
		finishedISO := time.Now().UTC().Format(time.RFC3339)
		s.updateJob(jobID, func(j *models.DistillationJob) {
			j.State = "failed"
			j.Stage = -1
			j.ErrorCode = err.Error()
			j.FinishedAt = finishedISO
		})
		s.emitEvent("distillation.job.failed", jobID, src.meta.ID, "failed", err.Error())
		if s.diagnostics != nil {
			s.diagnostics.Record(models.DiagnosticEvent{
				TaskRef:   jobID,
				Operation: "distillation",
				Stage:     "extract",
				Result:    "error",
				Failure:   err.Error(),
				ElapsedMs: time.Now().UnixMilli() - started,
			})
		}
		return
	}

	if patch.SchemaVersion == "" {
		patch.SchemaVersion = models.DistillationPatchSchemaVersion
	}
	patch.SourceID = src.meta.ID
	if patch.BaselineSHA256 == "" {
		patch.BaselineSHA256 = src.sha
	}

	highConflicts := 0
	s.mu.Lock()
	s.patches[jobID] = patch
	for _, c := range patch.Conflicts {
		s.conflicts[c.ConflictID] = c
		if strings.EqualFold(c.Priority, "high") {
			highConflicts++
		}
	}
	delete(s.cancels, jobID)
	s.mu.Unlock()

	s.updateJob(jobID, func(j *models.DistillationJob) {
		j.State = "completed"
		j.Stage = 3
		j.Progress = 1.0
		j.Coverage = 1.0
		j.HighConflicts = highConflicts
		j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	})
	s.emitEvent("distillation.job.completed", jobID, src.meta.ID, "completed", "重型蒸馏完成")
}

func (s *Server) updateJob(jobID string, fn func(*models.DistillationJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[jobID]; ok {
		fn(&j)
		s.jobs[jobID] = j
	}
}

func (s *Server) handleJobByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/distillation/jobs/")
	if strings.HasSuffix(rest, "/cancel") && r.Method == http.MethodPost {
		id := strings.TrimSuffix(rest, "/cancel")
		s.mu.RLock()
		cancel, ok := s.cancels[id]
		s.mu.RUnlock()
		if !ok {
			writeJSONError(w, http.StatusNotFound, "not_found", "active job not found")
			return
		}
		cancel()
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "id": id})
		return
	}
	if strings.HasSuffix(rest, "/metrics") && r.Method == http.MethodGet {
		id := strings.TrimSuffix(rest, "/metrics")
		s.mu.RLock()
		job, ok := s.jobs[id]
		s.mu.RUnlock()
		if !ok {
			writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"metrics": []map[string]any{
				{"metric": "chunks_done", "value": strconv.Itoa(job.ChunksDone)},
				{"metric": "chunks_total", "value": strconv.Itoa(job.ChunksTotal)},
				{"metric": "rounds", "value": strconv.Itoa(job.Rounds)},
				{"metric": "high_open_conflicts", "value": strconv.Itoa(job.HighConflicts)},
				{"metric": "evidence_coverage", "value": fmt.Sprintf("%.4f", job.Coverage)},
			},
		})
		return
	}
	if strings.HasSuffix(rest, "/cancel") && r.Method == http.MethodPost {
		id := strings.TrimSuffix(rest, "/cancel")
		s.mu.Lock()
		cancel, running := s.cancels[id]
		s.mu.Unlock()
		if !running {
			writeJSONError(w, http.StatusNotFound, "not_found", "job not running")
			return
		}
		cancel()
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true})
		return
	}
	if strings.HasSuffix(rest, "/patch") && r.Method == http.MethodGet {
		id := strings.TrimSuffix(rest, "/patch")
		s.mu.RLock()
		patch, ok := s.patches[id]
		s.mu.RUnlock()
		if !ok {
			writeJSONError(w, http.StatusNotFound, "not_found", "patch not ready")
			return
		}
		writeJSON(w, http.StatusOK, patch)
		return
	}
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	s.mu.RLock()
	job, ok := s.jobs[rest]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/distillation/conflicts/")
	id := strings.TrimSuffix(rest, "/resolve")
	var req models.ResolveConflictRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	s.mu.Lock()
	c, ok := s.conflicts[id]
	if ok {
		c.Resolution = req.Resolution
		s.conflicts[id] = c
	}
	s.mu.Unlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "conflict not found")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) findProject(projectID string) (models.Project, error) {
	projects, err := s.store.LoadProjects()
	if err != nil {
		return models.Project{}, err
	}
	for _, p := range projects {
		if p.ID == projectID {
			return p, nil
		}
	}
	return models.Project{}, errors.New("project not found")
}

func (s *Server) loadProjectBodyText(projectID string, payload models.ProjectPayload) (string, error) {
	if s.store.HasBodyPages(projectID) {
		text, exists, err := s.store.LoadBody(projectID)
		if err != nil {
			return "", err
		}
		if exists {
			return text, nil
		}
	}
	return payload.Manuscript, nil
}

func (s *Server) hasDeletionTombstone(projectID string) bool {
	if s.store == nil || projectID == "" {
		return false
	}
	items, err := s.store.LoadDeletionTombstones()
	if err != nil {
		return false
	}
	for _, item := range items {
		if item.ProjectID == projectID {
			return true
		}
	}
	return false
}

// handleTombstones exchanges permanent-delete tombstones with a paired
// client. The merge keeps the newer markedAt per project, so replaying an
// older list is harmless and a later delete still wins.
func (s *Server) handleTombstones(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	switch r.Method {
	case http.MethodGet:
		items, err := s.store.LoadDeletionTombstones()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "tombstones_error", err.Error())
			return
		}
		if items == nil {
			items = []models.ProjectDeletionTombstone{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tombstones": items})
	case http.MethodPost:
		var body struct {
			Tombstones []models.ProjectDeletionTombstone `json:"tombstones"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		merged, err := s.store.MergeDeletionTombstones(body.Tombstones)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "tombstones_save_error", err.Error())
			return
		}
		if merged == nil {
			merged = []models.ProjectDeletionTombstone{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"tombstones": merged})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleBodySyncSession(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return
	}
	proj, err := s.findProject(projectID)
	if err != nil {
		if s.hasDeletionTombstone(projectID) {
			writeJSON(w, http.StatusOK, models.BodySyncSession{
				CoreIdentity: "frthink-pc-core",
				ProjectID:    projectID,
				DocumentID:   projectID,
				Deleted:      true,
				Creation:     time.Now().UnixMilli(),
			})
			return
		}
		writeJSONError(w, http.StatusNotFound, "project_not_found", err.Error())
		return
	}
	payload, err := s.store.LoadPayload(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "payload_error", err.Error())
		return
	}
	body, err := s.loadProjectBodyText(projectID, payload)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "body_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.BodySyncSession{
		CoreIdentity: "frthink-pc-core",
		ProjectID:    projectID,
		DocumentID:   projectID,
		BaseVersion:  proj.Revision,
		BaseText:     body,
		LocalText:    body,
		Deleted:      proj.IsTrashed(),
		Creation:     time.Now().UnixMilli(),
	})
}

func (s *Server) handleBodySyncLocks(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return
	}
	switch r.Method {
	case http.MethodGet:
		locks, err := s.store.LoadBodyLocks(projectID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "locks_error", err.Error())
			return
		}
		if locks == nil {
			locks = []models.BodyLockSnapshot{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"locks": locks})
	case http.MethodPost:
		var body struct {
			Locks []models.BodyLockSnapshot `json:"locks"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
			return
		}
		if err := s.store.SaveBodyLocks(projectID, body.Locks); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "locks_save_error", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"locks": body.Locks})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) handleBodySyncOperations(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	if s.store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "no_store", "store unavailable")
		return
	}
	projectID := strings.TrimSpace(r.URL.Query().Get("projectId"))
	if err := store.ValidProjectID(projectID); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_project_id", err.Error())
		return
	}
	var op models.BodySyncOperation
	if err := json.NewDecoder(r.Body).Decode(&op); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	s.mu.RLock()
	openCheck := s.isProjectOpen
	s.mu.RUnlock()
	if openCheck != nil && openCheck(projectID) {
		writeJSONError(w, http.StatusConflict, "project_open_in_desktop", "桌面端正在编辑该项目，请先关闭或保存后再同步")
		return
	}

	s.bodySyncMu.Lock()
	defer s.bodySyncMu.Unlock()

	proj, err := s.findProject(projectID)
	if err != nil {
		if s.hasDeletionTombstone(projectID) {
			writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止恢复待同步正文")
			return
		}
		writeJSONError(w, http.StatusNotFound, "project_not_found", err.Error())
		return
	}
	if proj.IsTrashed() {
		writeJSONError(w, http.StatusConflict, "project_deleted", "项目已删除，禁止恢复待同步正文")
		return
	}
	payload, err := s.store.LoadPayload(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "payload_error", err.Error())
		return
	}
	body, err := s.loadProjectBodyText(projectID, payload)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "body_error", err.Error())
		return
	}
	locks, err := s.store.LoadBodyLocks(projectID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "locks_error", err.Error())
		return
	}
	newBody, newVer, recovery, err := store.ApplyBodySyncOperation(body, proj.Revision, locks, op)
	if errors.Is(err, store.ErrBodyLocked) {
		writeJSONError(w, http.StatusLocked, "body_locked", err.Error())
		return
	}
	if recovery != nil {
		s.mu.RLock()
		handler := s.onBodyConflict
		s.mu.RUnlock()
		if handler != nil {
			handler(projectID, *recovery)
		}
		writeJSON(w, http.StatusConflict, models.BodySyncSession{
			CoreIdentity:   "frthink-pc-core",
			ProjectID:      projectID,
			DocumentID:     projectID,
			BaseVersion:    proj.Revision,
			BaseText:       body,
			LocalText:      body,
			Conflict:       true,
			RemoteConflict: recovery.Remote,
			Recovery:       recovery,
		})
		return
	}
	payload.Manuscript = newBody
	payload.Chapters = models.ScanChapters(newBody)
	proj.Revision = newVer
	if s.store.HasBodyPages(projectID) {
		if err := s.store.SaveBody(projectID, newBody, payload.Chapters); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "save_body_error", err.Error())
			return
		}
		payload.Manuscript = ""
	}
	if err := s.store.SavePayload(projectID, payload); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "save_payload_error", err.Error())
		return
	}
	if err := s.store.SaveProject(proj); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "save_project_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, models.BodySyncSession{
		CoreIdentity: "frthink-pc-core",
		ProjectID:    projectID,
		DocumentID:   projectID,
		BaseVersion:  newVer,
		BaseText:     newBody,
		LocalText:    newBody,
	})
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
