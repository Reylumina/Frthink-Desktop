package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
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
	return h.server.Start(port, token, bindMode)
}

// Stop shuts down the local PC Core server.
func (h *PCCoreHost) Stop() {
	h.server.Stop()
}

// Status reports whether the server is running and its bound address.
func (h *PCCoreHost) Status() (bool, string) {
	return h.server.Status()
}

// SetModelName updates the active model name advertised by server capabilities.
func (h *PCCoreHost) SetModelName(name string) {
	h.server.SetModelName(name)
}

// SetProjectOpenCheck registers the predicate checking whether a project is
// currently open in the desktop editor.
func (h *PCCoreHost) SetProjectOpenCheck(fn func(string) bool) {
	h.server.SetProjectOpenCheck(fn)
}

// SetBodyConflictHandler registers the callback invoked when remote body sync
// conflicts with local edits.
func (h *PCCoreHost) SetBodyConflictHandler(fn func(string, models.BodyRecoveryPoint)) {
	h.server.SetBodyConflictHandler(fn)
}

// SetEnhancedCaller wires an enhance.Caller into the server's enhanced writing jobs.
func (h *PCCoreHost) SetEnhancedCaller(caller enhance.Caller) {
	h.server.SetEnhancedRunner(pccore.NewEnhancedRunnerFromCaller(caller))
}

// SetTranslationFunc configures the chunk translator for managed translation tasks.
func (h *PCCoreHost) SetTranslationFunc(fn pccore.TranslationChunkFunc) {
	h.server.SetTranslationFunc(fn)
}

// SetLocalLLMBackend configures the backend backing /v1/local-llm/* endpoints.
func (h *PCCoreHost) SetLocalLLMBackend(backend pccore.LocalLLMBackend) {
	h.server.SetLocalLLMBackend(backend)
}

// PCCoreProviderLoader returns a snapshot of the active app settings, provider
// configuration, and API key for PC Core HTTP handlers.
type PCCoreProviderLoader func() (models.AppSettings, models.ProviderSetting, string, error)

// ConfigureProviderRuntime wires enhanced writing jobs, managed translation
// tasks, and local LLM endpoints on h using ai and the dynamic provider loader.
func (h *PCCoreHost) ConfigureProviderRuntime(ai *ProviderRuntime, load PCCoreProviderLoader) {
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

func newPCCoreTranslationFunc(ai *ProviderRuntime, load PCCoreProviderLoader) pccore.TranslationChunkFunc {
	return func(ctx context.Context, req pccore.TranslationTaskRequest, _ int, chunk string) (string, error) {
		_, provider, apiKey, err := load()
		if err != nil {
			return "", err
		}
		llmReq := buildPCCoreTranslationRequest(provider, req, chunk)
		client := ai.NewClient(provider, apiKey)
		text, err := client.Complete(ctx, llmReq)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(text), nil
	}
}

func buildPCCoreTranslationRequest(
	provider models.ProviderSetting,
	req pccore.TranslationTaskRequest,
	chunk string,
) llm.Request {
	llmReq := workflow.BuildTranslationRequest(provider)
	if model := strings.TrimPrefix(strings.TrimSpace(req.Model), pccore.CoreLocalModelPrefix); model != "" {
		llmReq.Model = model
	}
	if req.OutputLimit != nil && *req.OutputLimit > 0 {
		llmReq.MaxTokens = *req.OutputLimit
	}
	glossaryIndex := models.CompileGlossary(translationGlossaryEntries(req.TranslationTerms))
	_, llmReq.Messages = prompts.TranslationWithGlossaryHits(
		chunk,
		glossaryIndex.Match(chunk, models.MaxTranslationGlossaryHitsPerSegment),
	)
	return llmReq
}

func translationGlossaryEntries(terms map[string]string) []models.TranslationGlossaryEntry {
	if len(terms) == 0 {
		return nil
	}
	glossary := make([]models.TranslationGlossaryEntry, 0, len(terms))
	for src, dst := range terms {
		if strings.TrimSpace(src) == "" {
			continue
		}
		glossary = append(glossary, models.TranslationGlossaryEntry{Source: src, Target: dst})
	}
	return glossary
}

type pcCoreLocalLLMBackend struct {
	ai   *ProviderRuntime
	load PCCoreProviderLoader
}

func (b pcCoreLocalLLMBackend) ListModels(ctx context.Context) ([]pccore.LocalModelEntry, error) {
	_, provider, apiKey, err := b.load()
	if err != nil {
		return nil, err
	}
	ids, err := b.ai.ListModels(ctx, provider, apiKey)
	if err != nil {
		return nil, err
	}
	out := make([]pccore.LocalModelEntry, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		out = append(out, pccore.LocalModelEntry{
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
		default:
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
