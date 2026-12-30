package runtime

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/workspace"
)

// Re-exported PC Core v0.8.405 protocol types so callers in internal/app stay
// decoupled from internal/core/pccore.

// CoreClient calls the v0.8.405 PC Core protocol extensions.
type CoreClient = pccore.Client

// EnhancedJobRequest is the v0.8.405 enhanced writing job request.
type EnhancedJobRequest = pccore.EnhancedJobRequest

// EnhancedJob is the v0.8.405 enhanced writing job snapshot.
type EnhancedJob = pccore.EnhancedJob

// EnhancedStep is a single progress step in an enhanced writing job.
type EnhancedStep = pccore.EnhancedStep

// EnhancedJobRunner executes a managed enhanced writing job on the server.
type EnhancedJobRunner = pccore.EnhancedJobRunner

// TranslationTaskRequest is the v0.8.405 managed translation task request.
type TranslationTaskRequest = pccore.TranslationTaskRequest

// TranslationTask is the v0.8.405 managed translation task snapshot.
type TranslationTask = pccore.TranslationTask

// TranslationSegment is one translated chunk returned by a translation task.
type TranslationSegment = pccore.TranslationSegment

// TranslationChunkFunc translates one chunk for a managed translation task.
type TranslationChunkFunc = pccore.TranslationChunkFunc

// LocalModelEntry describes one model returned by /v1/local-llm/v1/models.
type LocalModelEntry = pccore.LocalModelEntry

// LocalCompletionStatus is the response shape of /v1/local-llm/completions/{id}.
type LocalCompletionStatus = pccore.LocalCompletionStatus

// LocalLLMBackend backs the PC Core /v1/local-llm/* endpoints.
type LocalLLMBackend = pccore.LocalLLMBackend

// PollPolicy configures local completion polling and 404 resend recovery.
type PollPolicy = pccore.PollPolicy

// ErrPauseUnconfirmed is returned when a remote translation pause cannot be confirmed.
var ErrPauseUnconfirmed = pccore.ErrPauseUnconfirmed

// NewCoreClient constructs a client for the v0.8.405 PC Core extensions.
func NewCoreClient(baseURL, token string, httpClient *http.Client) *CoreClient {
	return pccore.NewClient(baseURL, token, httpClient)
}

// DefaultPollPolicy returns the v0.8.405 local completion polling defaults.
func DefaultPollPolicy() PollPolicy {
	return pccore.DefaultPollPolicy()
}

// ClassifyEnhancedHTTPError formats an HTTP status according to v0.8.405 §3.5.
func ClassifyEnhancedHTTPError(status int) string {
	return pccore.ClassifyEnhancedHTTPError(status)
}

// PCCoreConfig captures the runtime settings needed to synchronize the local
// PC Core HTTP server.
type PCCoreConfig struct {
	Enabled   bool
	Port      int
	Token     string
	BindMode  string
	ModelName string
}

// PCCoreHost owns the local PC Core server lifecycle and routes heavy
// distillation between the online in-process path and the local PC Core server.
type PCCoreHost struct {
	server     *pccore.Server
	diag       *diagnostics.Recorder
	version    string
	loadConfig func() (workflow.DistillConfig, error)
}

// NewPCCoreHost constructs a PCCoreHost backed by ws, diag, appVersion, and
// the dynamic distillation config loader.
func NewPCCoreHost(
	ws *workspace.Service,
	diag *diagnostics.Recorder,
	appVersion string,
	loadConfig func() (workflow.DistillConfig, error),
) *PCCoreHost {
	h := &PCCoreHost{
		diag:       diag,
		version:    appVersion,
		loadConfig: loadConfig,
	}
	h.server = pccore.NewServer(ws.Store(), diag, appVersion, h.onlineDistillFunc())
	return h
}

func (h *PCCoreHost) onlineDistillFunc() pccore.DistillChunkFunc {
	return workflow.NewDistillFunc(h.loadConfig, func(ev models.DiagnosticEvent) {
		if h.diag != nil {
			h.diag.Record(ev)
		}
	})
}

// Start begins listening on port with token and bindMode.
func (h *PCCoreHost) Start(port int, token, bindMode string) error {
	if h == nil || h.server == nil {
		return errors.New("PC Core host is not initialized")
	}
	return h.server.Start(port, token, bindMode)
}

// Stop shuts down the local PC Core server.
func (h *PCCoreHost) Stop() {
	if h == nil || h.server == nil {
		return
	}
	h.server.Stop()
}

// Status reports whether the server is running and its bound address.
func (h *PCCoreHost) Status() (bool, string) {
	if h == nil || h.server == nil {
		return false, ""
	}
	return h.server.Status()
}

// SetModelName updates the active model name advertised by server capabilities.
func (h *PCCoreHost) SetModelName(name string) {
	if h == nil || h.server == nil {
		return
	}
	h.server.SetModelName(name)
}

// SetProjectOpenCheck registers the predicate checking whether a project is
// currently open in the desktop editor.
func (h *PCCoreHost) SetProjectOpenCheck(fn func(string) bool) {
	if h == nil || h.server == nil {
		return
	}
	h.server.SetProjectOpenCheck(fn)
}

// SetBodyConflictHandler registers the callback invoked when remote body sync
// conflicts with local edits.
func (h *PCCoreHost) SetBodyConflictHandler(fn func(string, models.BodyRecoveryPoint)) {
	if h == nil || h.server == nil {
		return
	}
	h.server.SetBodyConflictHandler(fn)
}

// SetEnhancedRunner configures the runner for managed enhanced writing jobs.
func (h *PCCoreHost) SetEnhancedRunner(runner EnhancedJobRunner) {
	if h == nil || h.server == nil {
		return
	}
	h.server.SetEnhancedRunner(runner)
}

// SetEnhancedCaller wires an enhance.Caller into the server's enhanced writing jobs.
func (h *PCCoreHost) SetEnhancedCaller(caller enhance.Caller) {
	if h == nil || h.server == nil || caller == nil {
		return
	}
	h.server.SetEnhancedRunner(pccore.NewEnhancedRunnerFromCaller(caller))
}

// SetTranslationFunc configures the chunk translator for managed translation tasks.
func (h *PCCoreHost) SetTranslationFunc(fn TranslationChunkFunc) {
	if h == nil || h.server == nil {
		return
	}
	h.server.SetTranslationFunc(fn)
}

// SetLocalLLMBackend configures the backend backing /v1/local-llm/* endpoints.
func (h *PCCoreHost) SetLocalLLMBackend(backend LocalLLMBackend) {
	if h == nil || h.server == nil {
		return
	}
	h.server.SetLocalLLMBackend(backend)
}

// RunDistillation runs heavy distillation on the configured backend ("pc_core"
// or "online"). If pc_core is stopped or fails before cancellation, it falls
// back to the online path and reports the fallback message through onFallbackToast.
func (h *PCCoreHost) RunDistillation(
	ctx context.Context,
	backend string,
	deviceToken string,
	sourceText string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
	onFallbackToast func(msg string),
) (models.VerifiedPatch, error) {
	online := h.onlineDistillFunc()
	if backend != "pc_core" {
		return online(ctx, sourceText, baseline, onProgress)
	}
	running, addr := h.Status()
	if !running || strings.TrimSpace(addr) == "" {
		if onFallbackToast != nil {
			onFallbackToast("本地 PC Core 未运行，已回退在线蒸馏")
		}
		return online(ctx, sourceText, baseline, onProgress)
	}
	client := pccore.NewDistillClient(addr, deviceToken)
	patch, err := client.Run(ctx, sourceText, baseline, onProgress)
	if err == nil || ctx.Err() != nil || errors.Is(err, pccore.ErrJobCancelled) {
		return patch, err
	}
	if onFallbackToast != nil {
		onFallbackToast("PC Core 蒸馏失败，已回退在线蒸馏：" + err.Error())
	}
	return online(ctx, sourceText, baseline, onProgress)
}

// ApplyVerifiedPatch merges a verified distillation patch into world.
func ApplyVerifiedPatch(world *models.WorldBook, patch models.VerifiedPatch, applyConflicts bool) (int, int) {
	return pccore.ApplyVerifiedPatch(world, patch, applyConflicts)
}

// LocalInterfaceIPs returns discovered LAN and Tailscale IP addresses.
func LocalInterfaceIPs() (lan, tailscale []string) {
	return pccore.LocalInterfaceIPs()
}

// GenerateDeviceToken generates a new random device token for PC Core auth.
func GenerateDeviceToken() (string, error) {
	return pccore.GenerateDeviceToken()
}

// MinDeviceTokenLen returns the minimum required length for non-loopback tokens.
func MinDeviceTokenLen() int {
	return pccore.MinDeviceTokenLen
}
