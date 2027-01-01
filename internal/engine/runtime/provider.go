package runtime

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/workflow"
)

type reasoningLister interface {
	ModelReasoning(context.Context) (map[string]models.ReasoningCapability, error)
}

// ProviderRuntime owns LLM client creation and high-level provider operations
// with a shared token-usage callback.
type ProviderRuntime struct {
	onUsage func(tokens int)

	remoteMu      sync.RWMutex
	remoteBaseURL string
	remoteToken   string
	remoteEnabled bool

	poolMu sync.RWMutex
	pools  map[string][]string
}

// SetCredentialPool registers the ordered API key pool for providerID.
// Duplicate, blank, and whitespace-only keys are ignored.
func (r *ProviderRuntime) SetCredentialPool(providerID string, keys []string) {
	if r == nil {
		return
	}
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return
	}
	seen := make(map[string]struct{}, len(keys))
	cleaned := make([]string, 0, len(keys))
	for _, raw := range keys {
		k := strings.TrimSpace(raw)
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		cleaned = append(cleaned, k)
	}
	r.poolMu.Lock()
	if len(cleaned) == 0 {
		delete(r.pools, providerID)
	} else {
		if r.pools == nil {
			r.pools = make(map[string][]string)
		}
		r.pools[providerID] = cleaned
	}
	r.poolMu.Unlock()
}

// pooledKeys returns unique non-empty backup keys for providerID excluding primaryKey.
func (r *ProviderRuntime) pooledKeys(providerID, primaryKey string) []string {
	if r == nil {
		return nil
	}
	providerID = strings.TrimSpace(providerID)
	primaryKey = strings.TrimSpace(primaryKey)
	if providerID == "" {
		return nil
	}
	r.poolMu.RLock()
	pool := r.pools[providerID]
	var backups []string
	for _, k := range pool {
		if k == "" || k == primaryKey {
			continue
		}
		backups = append(backups, k)
	}
	r.poolMu.RUnlock()
	return backups
}

func isCredentialFailoverErr(err error) bool {
	apiErr, ok := errors.AsType[*llm.Error](err)
	if !ok || apiErr.Kind != llm.ErrHTTP {
		return false
	}
	switch apiErr.Status {
	case 401, 402, 403, 429:
		return true
	default:
		return false
	}
}

// SetRemoteCore updates the remote PC Core endpoint used for core-local/* models.
func (r *ProviderRuntime) SetRemoteCore(baseURL, token string, enabled bool) {
	if r == nil {
		return
	}
	r.remoteMu.Lock()
	r.remoteBaseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	r.remoteToken = strings.TrimSpace(token)
	r.remoteEnabled = enabled
	r.remoteMu.Unlock()
}

// RemoteCore returns the configured remote PC Core endpoint and enabled state.
func (r *ProviderRuntime) RemoteCore() (baseURL, token string, enabled bool) {
	if r == nil {
		return "", "", false
	}
	r.remoteMu.RLock()
	baseURL = r.remoteBaseURL
	token = r.remoteToken
	enabled = r.remoteEnabled
	r.remoteMu.RUnlock()
	return baseURL, token, enabled
}

// NewProviderRuntime creates a ProviderRuntime that forwards reported token
// usage to onUsage when non-nil.
func NewProviderRuntime(onUsage func(tokens int)) *ProviderRuntime {
	return &ProviderRuntime{onUsage: onUsage}
}

// NewClient constructs a protocol client for provider using apiKey and the
// runtime's token-usage callback. Requests targeting core-local/* models are
// transparently routed to the configured remote PC Core local-LLM endpoint.
func (r *ProviderRuntime) NewClient(provider models.ProviderSetting, apiKey string) llm.Client {
	var onUsage func(int)
	if r != nil {
		onUsage = r.onUsage
	}
	base := llm.NewClient(provider.BaseURLForDisplay(), apiKey, provider, onUsage)
	if r == nil {
		return base
	}
	return &coreLocalRoutingClient{
		base:     base,
		runtime:  r,
		provider: provider,
		apiKey:   apiKey,
		onUsage:  onUsage,
	}
}

type coreLocalRoutingClient struct {
	base            llm.Client
	runtime         *ProviderRuntime
	provider        models.ProviderSetting
	apiKey          string
	onUsage         func(int)
	newBackupClient func(apiKey string) llm.Client
}

func (c *coreLocalRoutingClient) backupClient(key string) llm.Client {
	if c.newBackupClient != nil {
		return c.newBackupClient(key)
	}
	return llm.NewClient(c.provider.BaseURLForDisplay(), key, c.provider, c.onUsage)
}

func (c *coreLocalRoutingClient) backupKeys(model string) []string {
	if strings.HasPrefix(strings.TrimSpace(model), pccore.CoreLocalModelPrefix) {
		return nil
	}
	return c.runtime.pooledKeys(c.provider.ID, c.apiKey)
}

func (c *coreLocalRoutingClient) resolve(model string) (llm.Client, string, error) {
	trimmed := strings.TrimSpace(model)
	if !strings.HasPrefix(trimmed, pccore.CoreLocalModelPrefix) {
		return c.base, model, nil
	}
	baseURL, token, enabled := c.runtime.RemoteCore()
	if !enabled || baseURL == "" {
		return nil, "", errors.New("未配置或未启用远端 PC Core")
	}
	wireChat := models.WireChatCompletions
	localProv := c.provider
	localProv.Kind = models.ProviderOpenAICompatible
	localProv.WireProtocol = &wireChat
	localURL := strings.TrimRight(baseURL, "/") + "/v1/local-llm/v1"
	localProv.BaseURL = localURL
	stripped := strings.TrimPrefix(trimmed, pccore.CoreLocalModelPrefix)
	return llm.NewClient(localURL, token, localProv, c.onUsage), stripped, nil
}

func (c *coreLocalRoutingClient) Stream(ctx context.Context, req llm.Request) <-chan llm.Event {
	rawModel := req.Model
	target, model, err := c.resolve(rawModel)
	if err != nil {
		ch := make(chan llm.Event, 1)
		ch <- llm.Event{Type: llm.EventError, Err: err}
		close(ch)
		return ch
	}
	req.Model = model
	backups := c.backupKeys(rawModel)
	if len(backups) == 0 {
		return target.Stream(ctx, req)
	}
	out := make(chan llm.Event, 8)
	go c.streamWithFailover(ctx, out, target, req, backups)
	return out
}

func (c *coreLocalRoutingClient) streamWithFailover(
	ctx context.Context,
	out chan<- llm.Event,
	target llm.Client,
	req llm.Request,
	backups []string,
) {
	defer close(out)
	client := target
	for attempt := 0; attempt <= len(backups); attempt++ {
		if !streamAttempt(ctx, out, client, req, attempt < len(backups)) {
			return
		}
		client = c.backupClient(backups[attempt])
	}
}

func streamAttempt(
	ctx context.Context,
	out chan<- llm.Event,
	client llm.Client,
	req llm.Request,
	allowRetry bool,
) bool {
	events := client.Stream(ctx, req)
	sawVisible := false
	for event := range events {
		if event.Type == llm.EventDelta || event.Type == llm.EventToolCalls {
			sawVisible = true
		}
		if event.Type == llm.EventError && !sawVisible && allowRetry && isCredentialFailoverErr(event.Err) {
			return true
		}
		select {
		case out <- event:
		case <-ctx.Done():
			return false
		}
	}
	return false
}

func (c *coreLocalRoutingClient) Complete(ctx context.Context, req llm.Request) (string, error) {
	rawModel := req.Model
	target, model, err := c.resolve(rawModel)
	if err != nil {
		return "", err
	}
	req.Model = model
	text, err := target.Complete(ctx, req)
	if strings.HasPrefix(strings.TrimSpace(rawModel), pccore.CoreLocalModelPrefix) {
		if err == nil || !recoverableLocalCompletionError(ctx, err) || !validLocalAttemptID(req.AttemptID) {
			return text, err
		}
		return c.recoverLocalCompletion(ctx, target, req, err)
	}
	if err == nil || !isCredentialFailoverErr(err) {
		return text, err
	}
	for _, k := range c.backupKeys(rawModel) {
		text, err = c.backupClient(k).Complete(ctx, req)
		if err == nil || !isCredentialFailoverErr(err) {
			return text, err
		}
	}
	return "", err
}

func recoverableLocalCompletionError(ctx context.Context, err error) bool {
	if err == nil || ctx.Err() != nil {
		return false
	}
	apiErr, ok := errors.AsType[*llm.Error](err)
	if !ok {
		return false
	}
	switch apiErr.Kind {
	case llm.ErrStream, llm.ErrTimeout:
		return true
	case llm.ErrHTTP:
		return apiErr.Status == http.StatusNotFound
	default:
		return false
	}
}

func validLocalAttemptID(id string) bool {
	if len(id) == 0 || len(id) > 160 {
		return false
	}
	for i := range len(id) {
		ch := id[i]
		ok := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') ||
			(ch >= '0' && ch <= '9') || ch == '_' || ch == '-'
		if !ok {
			return false
		}
	}
	return true
}

func (c *coreLocalRoutingClient) recoverLocalCompletion(
	ctx context.Context,
	target llm.Client,
	req llm.Request,
	originalErr error,
) (string, error) {
	baseURL, token, enabled := c.runtime.RemoteCore()
	if !enabled || baseURL == "" {
		return "", originalErr
	}
	pollClient := pccore.NewClient(baseURL, token, nil)
	text, err := pollClient.PollLocalCompletion(ctx, req.AttemptID, pccore.DefaultPollPolicy(), func(resendCtx context.Context) error {
		_, resendErr := target.Complete(resendCtx, req)
		return resendErr
	})
	if err != nil {
		return "", err
	}
	return text, nil
}

func (c *coreLocalRoutingClient) CompleteToolCall(ctx context.Context, req llm.Request) ([]models.LLMToolCall, error) {
	rawModel := req.Model
	target, model, err := c.resolve(rawModel)
	if err != nil {
		return nil, err
	}
	req.Model = model
	calls, err := target.CompleteToolCall(ctx, req)
	if err == nil || !isCredentialFailoverErr(err) {
		return calls, err
	}
	for _, k := range c.backupKeys(rawModel) {
		calls, err = c.backupClient(k).CompleteToolCall(ctx, req)
		if err == nil || !isCredentialFailoverErr(err) {
			return calls, err
		}
	}
	return nil, err
}

func (c *coreLocalRoutingClient) CompleteTurn(ctx context.Context, req llm.Request) (llm.TurnResult, error) {
	rawModel := req.Model
	target, model, err := c.resolve(rawModel)
	if err != nil {
		return llm.TurnResult{}, err
	}
	tc, ok := target.(llm.TurnClient)
	if !ok {
		return llm.TurnResult{}, errors.New("当前服务商不支持单轮工具调用")
	}
	req.Model = model
	res, err := tc.CompleteTurn(ctx, req)
	if err == nil || !isCredentialFailoverErr(err) {
		return res, err
	}
	for _, k := range c.backupKeys(rawModel) {
		btc, ok := c.backupClient(k).(llm.TurnClient)
		if !ok {
			continue
		}
		res, err = btc.CompleteTurn(ctx, req)
		if err == nil || !isCredentialFailoverErr(err) {
			return res, err
		}
	}
	return llm.TurnResult{}, err
}

func (c *coreLocalRoutingClient) ListModels(ctx context.Context) ([]string, error) {
	return c.base.ListModels(ctx)
}

func (c *coreLocalRoutingClient) TestConnection(ctx context.Context) error {
	return c.base.TestConnection(ctx)
}

// TestConnection sends a short probe request to provider and returns the
// round-trip duration and any connection error.
func (r *ProviderRuntime) TestConnection(ctx context.Context, provider models.ProviderSetting, apiKey string) (time.Duration, error) {
	started := time.Now()
	client := llm.NewClient(provider.BaseURLForDisplay(), apiKey, provider, nil)
	err := client.TestConnection(ctx)
	return time.Since(started), err
}

// ListModels queries the provider's model listing endpoint.
func (r *ProviderRuntime) ListModels(ctx context.Context, provider models.ProviderSetting, apiKey string) ([]string, error) {
	client := r.NewClient(provider, apiKey)
	return client.ListModels(ctx)
}

// ProbeReasoning queries per-model reasoning metadata when the provider client
// supports it. supported is false when the client does not expose reasoning caps.
func (r *ProviderRuntime) ProbeReasoning(ctx context.Context, provider models.ProviderSetting, apiKey string) (caps map[string]models.ReasoningCapability, supported bool, err error) {
	client := r.NewClient(provider, apiKey)
	if routed, ok := client.(*coreLocalRoutingClient); ok {
		client = routed.base
	}
	lister, ok := client.(reasoningLister)
	if !ok {
		return nil, false, nil
	}
	caps, err = lister.ModelReasoning(ctx)
	return caps, true, err
}

// RunWorldRefresh builds the non-streaming extraction request and executes
// incremental world refresh chunks against provider.
func (r *ProviderRuntime) RunWorldRefresh(
	ctx context.Context,
	provider models.ProviderSetting,
	apiKey string,
	model string,
	world *models.WorldBook,
	manuscript string,
	chunks []workflow.Chunk,
	totalRunes int,
	sourceHash string,
	instruction string,
	onProgress func(done, total int),
) workflow.WorldRefreshResult {
	client := r.NewClient(provider, apiKey)
	request := llm.NewRequest(model, nil)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(provider.MaxTokens, workflow.MinCompletionTokens)
	request.FailOnLength = true
	return workflow.RunWorldRefreshChunks(workflow.WorldRefreshJob{
		Ctx:                   ctx,
		Client:                client,
		Request:               request,
		World:                 world,
		Manuscript:            manuscript,
		Chunks:                chunks,
		TotalRunes:            totalRunes,
		SourceHash:            sourceHash,
		WorldBuildInstruction: instruction,
		OnProgress:            onProgress,
	})
}
