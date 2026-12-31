package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"frthink/internal/core/diagnostics"
	"frthink/internal/core/enhance"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/prompts"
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

// PCCoreProviderLoader returns a snapshot of the active app settings, provider
// configuration, and API key for PC Core HTTP handlers.
type PCCoreProviderLoader func() (models.AppSettings, models.ProviderSetting, string, error)

// ConfigureProviderRuntime wires enhanced writing jobs, managed translation
// tasks, and local LLM endpoints on h using ai and the dynamic provider loader.
func (h *PCCoreHost) ConfigureProviderRuntime(ai *ProviderRuntime, load PCCoreProviderLoader) {
	if h == nil || h.server == nil || ai == nil || load == nil {
		return
	}
	h.SetEnhancedCaller(dynamicEnhanceCaller{ai: ai, load: load})
	h.SetTranslationFunc(newPCCoreTranslationFunc(ai, load))
	h.SetLocalLLMBackend(pcCoreLocalLLMBackend{ai: ai, load: load})
}

type dynamicEnhanceCaller struct {
	ai   *ProviderRuntime
	load PCCoreProviderLoader
}

func (c dynamicEnhanceCaller) Call(
	ctx context.Context,
	role models.ModelRole,
	messages []models.LLMMessage,
	attemptID string,
) (string, error) {
	settings, provider, apiKey, err := c.load()
	if err != nil {
		return "", err
	}
	caller := runtimeEnhanceCaller{
		runtime:  c.ai,
		settings: settings,
		provider: provider,
		apiKey:   apiKey,
		maxToks:  cmp.Or(provider.MaxTokens, 4096),
	}
	return caller.Call(ctx, role, messages, attemptID)
}

func newPCCoreTranslationFunc(ai *ProviderRuntime, load PCCoreProviderLoader) TranslationChunkFunc {
	return func(ctx context.Context, req TranslationTaskRequest, _ int, chunk string) (string, error) {
		_, provider, apiKey, err := load()
		if err != nil {
			return "", err
		}
		llmReq := workflow.BuildTranslationRequest(provider)
		if model := strings.TrimPrefix(strings.TrimSpace(req.Model), pccore.CoreLocalModelPrefix); model != "" {
			llmReq.Model = model
		}
		if req.OutputLimit != nil && *req.OutputLimit > 0 {
			llmReq.MaxTokens = *req.OutputLimit
		}
		var glossary []models.TranslationGlossaryEntry
		if len(req.TranslationTerms) > 0 {
			glossary = make([]models.TranslationGlossaryEntry, 0, len(req.TranslationTerms))
			for src, dst := range req.TranslationTerms {
				if strings.TrimSpace(src) == "" {
					continue
				}
				glossary = append(glossary, models.TranslationGlossaryEntry{Source: src, Target: dst})
			}
		}
		llmReq.Messages = prompts.TranslationWithGlossary(chunk, glossary)
		client := ai.NewClient(provider, apiKey)
		text, err := client.Complete(ctx, llmReq)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(text), nil
	}
}

type pcCoreLocalLLMBackend struct {
	ai   *ProviderRuntime
	load PCCoreProviderLoader
}

func (b pcCoreLocalLLMBackend) ListModels(ctx context.Context) ([]LocalModelEntry, error) {
	_, provider, apiKey, err := b.load()
	if err != nil {
		return nil, err
	}
	ids, err := b.ai.ListModels(ctx, provider, apiKey)
	if err != nil {
		return nil, err
	}
	out := make([]LocalModelEntry, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		out = append(out, LocalModelEntry{
			ID:     id,
			Object: "model",
		})
	}
	return out, nil
}

func (b pcCoreLocalLLMBackend) buildLocalLLMRequest(attemptID string, payload json.RawMessage, stream bool) (models.ProviderSetting, string, string, llm.Request, error) {
	_, provider, apiKey, err := b.load()
	if err != nil {
		return models.ProviderSetting{}, "", "", llm.Request{}, err
	}
	var body struct {
		Model               string              `json:"model"`
		Messages            []models.LLMMessage `json:"messages"`
		Temperature         *float64            `json:"temperature"`
		MaxTokens           int                 `json:"max_tokens"`
		MaxCompletionTokens int                 `json:"max_completion_tokens"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return models.ProviderSetting{}, "", "", llm.Request{}, err
	}
	model := strings.TrimPrefix(strings.TrimSpace(body.Model), pccore.CoreLocalModelPrefix)
	if model == "" {
		model = provider.ResolvedModel()
	}
	llmReq := llm.NewRequest(model, body.Messages)
	llmReq.Stream = stream
	llmReq.AttemptID = attemptID
	if body.Temperature != nil {
		llmReq.Temperature = *body.Temperature
	}
	if maxToks := cmp.Or(body.MaxCompletionTokens, body.MaxTokens, provider.MaxTokens); maxToks > 0 {
		llmReq.MaxTokens = maxToks
	}
	return provider, apiKey, model, llmReq, nil
}

func localCompletionSnapshot(attemptID, model, text string, detail llm.UsageDetail) (json.RawMessage, error) {
	resp := map[string]any{
		"id":     attemptID,
		"object": "chat.completion",
		"model":  model,
		"choices": []map[string]any{
			{
				"index": 0,
				"message": map[string]any{
					"role":    "assistant",
					"content": text,
				},
				"finish_reason": "stop",
			},
		},
	}
	if detail.Reported {
		resp["usage"] = map[string]any{
			"prompt_tokens":     detail.PromptTokens,
			"completion_tokens": detail.CompletionTokens,
			"total_tokens":      detail.PromptTokens + detail.CompletionTokens,
		}
	}
	return json.Marshal(resp)
}

func (b pcCoreLocalLLMBackend) ChatCompletion(ctx context.Context, attemptID string, payload json.RawMessage) (json.RawMessage, error) {
	provider, apiKey, model, llmReq, err := b.buildLocalLLMRequest(attemptID, payload, false)
	if err != nil {
		return nil, err
	}
	client := b.ai.NewClient(provider, apiKey)
	text, err := client.Complete(ctx, llmReq)
	if err != nil {
		return nil, err
	}
	return localCompletionSnapshot(attemptID, model, text, llm.UsageDetail{})
}

func (b pcCoreLocalLLMBackend) StreamChatCompletion(ctx context.Context, attemptID string, payload json.RawMessage, onDelta func(delta string)) (json.RawMessage, error) {
	provider, apiKey, model, llmReq, err := b.buildLocalLLMRequest(attemptID, payload, true)
	if err != nil {
		return nil, err
	}
	client := b.ai.NewClient(provider, apiKey)
	var full strings.Builder
	var detail llm.UsageDetail
	for ev := range client.Stream(ctx, llmReq) {
		switch ev.Type {
		case llm.EventDelta:
			full.WriteString(ev.Text)
			if onDelta != nil {
				onDelta(ev.Text)
			}
		case llm.EventFinished:
			if ev.Detail.Reported {
				detail = ev.Detail
			}
		case llm.EventError:
			if ev.Err != nil {
				return nil, ev.Err
			}
			return nil, errors.New("stream error")
		}
	}
	return localCompletionSnapshot(attemptID, model, full.String(), detail)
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
