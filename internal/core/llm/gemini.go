package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"frthink/internal/core/models"
)

// Gemini speaks the native Generative Language API.
type Gemini struct {
	baseURL    string
	apiKey     string
	provider   models.ProviderSetting
	onUsage    func(int)
	httpClient *http.Client
}

// NewGemini builds a native Gemini client.
func NewGemini(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) *Gemini {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = provider.BaseURLForDisplay()
	}
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if strings.HasSuffix(strings.ToLower(base), "/v1beta") {
		base = strings.TrimRight(base[:len(base)-len("/v1beta")], "/")
	}
	return &Gemini{
		baseURL:    base,
		apiKey:     apiKey,
		provider:   provider,
		onUsage:    onUsage,
		httpClient: newHTTPClient(),
	}
}

func (c *Gemini) endpoint(subpath string) (string, error) {
	return validateEndpoint(c.baseURL + "/v1beta" + subpath)
}

func (c *Gemini) makeRequest(ctx context.Context, subpath string, body []byte, accept, attemptID string) (*http.Request, error) {
	endpoint, err := c.endpoint(subpath)
	if err != nil {
		return nil, err
	}
	req, err := newHTTPRequest(ctx, endpoint, body, accept)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.apiKey) != "" {
		req.Header.Set("x-goog-api-key", c.apiKey)
	}
	if strings.TrimSpace(attemptID) != "" {
		req.Header.Set("Idempotency-Key", attemptID)
	}
	return req, nil
}

const (
	geminiExplicitCacheMinTokens = 4096
	geminiCacheFailureTTL        = 5 * time.Minute
	geminiCacheMaxEntries        = 128
	geminiCacheRemoteTTL         = "900s"
)

var geminiCacheTTL = 15 * time.Minute

var geminiCacheRegistry = struct {
	mu       sync.Mutex
	items    map[string]string
	itemKeys []string
	expiries map[string]time.Time
	failures map[string]time.Time
}{
	items:    make(map[string]string),
	expiries: make(map[string]time.Time),
	failures: make(map[string]time.Time),
}

// geminiSupportsExplicitCache reports whether the model offers cachedContents.
// Gemini 4 has no explicit caches; implicit caching still reports
// cachedContentTokenCount, so skipping the create call loses nothing.
func geminiSupportsExplicitCache(model string) bool {
	return !strings.Contains(strings.ToLower(model), "gemini-4")
}

func (c *Gemini) requestBody(request Request, cachedContentName string) ([]byte, error) {
	systemParts := make([]string, 0, 1)
	contents := make([]geminiContent, 0, len(request.Messages))
	toolNames := map[string]string{}
	appendPart := func(role string, part map[string]any) {
		if len(contents) > 0 && contents[len(contents)-1].Role == role {
			contents[len(contents)-1].Parts = append(contents[len(contents)-1].Parts, part)
			return
		}
		contents = append(contents, geminiContent{Role: role, Parts: []map[string]any{part}})
	}
	for _, message := range request.Messages {
		switch message.Role {
		case "system":
			if strings.TrimSpace(message.Content) != "" {
				systemParts = append(systemParts, message.Content)
			}
		case "tool":
			name := toolNames[message.ToolCallID]
			if name == "" {
				name = "tool"
			}
			appendPart("user", map[string]any{
				"functionResponse": map[string]any{
					"name":     name,
					"response": map[string]any{"result": message.Content},
				},
			})
		case "assistant":
			if strings.TrimSpace(message.Content) != "" {
				appendPart("model", map[string]any{"text": message.Content})
			}
			for _, call := range message.ToolCalls {
				toolNames[call.ID] = call.FunctionName
				var args any = map[string]any{}
				if strings.TrimSpace(call.Arguments) != "" {
					if err := json.Unmarshal([]byte(call.Arguments), &args); err != nil {
						args = map[string]any{}
					}
				}
				appendPart("model", map[string]any{
					"functionCall": map[string]any{"name": call.FunctionName, "args": args},
				})
			}
		default:
			if strings.TrimSpace(message.Content) == "" {
				continue
			}
			appendPart("user", map[string]any{"text": message.Content})
		}
	}
	if len(contents) == 0 {
		contents = append(contents, geminiContent{Role: "user", Parts: []map[string]any{{"text": " "}}})
	}

	generation := map[string]any{
		"temperature":     min(max(request.Temperature, 0), 2),
		"maxOutputTokens": max(1, request.MaxTokens),
	}
	forcesTool := request.ToolChoiceName != ""
	level := effectiveThinkingLevel(request, c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()))
	if !forcesTool && level != models.ThinkingOff {
		generation["thinkingConfig"] = map[string]any{
			"includeThoughts": true,
			"thinkingLevel":   strings.ToUpper(string(level)),
		}
	}
	body := map[string]any{
		"contents":         contents,
		"generationConfig": generation,
	}
	if cachedContentName != "" {
		body["cachedContent"] = cachedContentName
	} else {
		if len(systemParts) > 0 {
			body["systemInstruction"] = map[string]any{
				"parts": []map[string]any{{"text": strings.Join(systemParts, "\n\n")}},
			}
		}
		if declarations := geminiTools(request.Tools); len(declarations) > 0 {
			body["tools"] = []map[string]any{{"functionDeclarations": declarations}}
			if request.ToolChoiceName != "" {
				body["toolConfig"] = map[string]any{
					"functionCallingConfig": map[string]any{
						"mode":                 "ANY",
						"allowedFunctionNames": []string{request.ToolChoiceName},
					},
				}
			}
		}
	}
	return json.Marshal(body)
}

func (c *Gemini) resolveExplicitCacheName(ctx context.Context, request Request) (cacheKey, cacheName string) {
	if strings.TrimSpace(request.ToolChoiceName) != "" || !geminiSupportsExplicitCache(request.Model) {
		return "", ""
	}
	systemParts := make([]string, 0, 1)
	for _, msg := range request.Messages {
		if msg.Role == "system" && strings.TrimSpace(msg.Content) != "" {
			systemParts = append(systemParts, msg.Content)
		}
	}
	systemText := strings.Join(systemParts, "\n\n")
	if systemText == "" {
		return "", ""
	}
	declarations := geminiTools(request.Tools)
	toolsJSON := ""
	if len(declarations) > 0 {
		if data, err := json.Marshal(declarations); err == nil {
			toolsJSON = string(data)
		}
	}
	estimated := Estimate(systemText)
	if toolsJSON != "" {
		estimated += Estimate(toolsJSON)
	}
	if estimated < geminiExplicitCacheMinTokens {
		return "", ""
	}
	digest := sha256.New()
	_, _ = io.WriteString(digest, c.provider.ID)
	_, _ = io.WriteString(digest, "|")
	_, _ = io.WriteString(digest, c.baseURL)
	_, _ = io.WriteString(digest, "|")
	_, _ = io.WriteString(digest, request.Model)
	_, _ = io.WriteString(digest, "|")
	_, _ = io.WriteString(digest, systemText)
	_, _ = io.WriteString(digest, "|")
	_, _ = io.WriteString(digest, toolsJSON)
	var sum [sha256.Size]byte
	digest.Sum(sum[:0])
	key := hex.EncodeToString(sum[:])

	now := time.Now()
	geminiCacheRegistry.mu.Lock()
	pruneGeminiCachesLocked(now)
	existing := geminiCacheRegistry.items[key]
	if existing != "" {
		if _, tracked := geminiCacheRegistry.expiries[key]; !tracked {
			geminiCacheRegistry.expiries[key] = now.Add(geminiCacheTTL)
		}
	}
	retryAt := geminiCacheRegistry.failures[key]
	geminiCacheRegistry.mu.Unlock()
	if existing != "" {
		return key, existing
	}
	if time.Now().Before(retryAt) {
		return "", ""
	}

	createBody := map[string]any{
		"model": "models/" + request.Model,
		"ttl":   geminiCacheRemoteTTL,
		"systemInstruction": map[string]any{
			"parts": []map[string]any{{"text": systemText}},
		},
	}
	if len(declarations) > 0 {
		createBody["tools"] = []map[string]any{{"functionDeclarations": declarations}}
	}
	payload, err := json.Marshal(createBody)
	if err != nil {
		return "", ""
	}
	createCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	httpReq, err := c.makeRequest(createCtx, "/cachedContents", payload, "application/json", "")
	if err != nil {
		return "", ""
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if createCtx.Err() == nil && !errors.Is(err, context.Canceled) {
			recordGeminiCacheFailure(key)
		}
		return "", ""
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		recordGeminiCacheFailure(key)
		return "", ""
	}
	var created struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &created) != nil {
		return "", ""
	}
	name := strings.TrimSpace(created.Name)
	if name == "" {
		return "", ""
	}
	now = time.Now()
	geminiCacheRegistry.mu.Lock()
	pruneGeminiCachesLocked(now)
	if existing := geminiCacheRegistry.items[key]; existing != "" {
		geminiCacheRegistry.mu.Unlock()
		return key, existing
	}
	if len(geminiCacheRegistry.itemKeys) >= geminiCacheMaxEntries {
		evict := geminiCacheRegistry.itemKeys[0]
		geminiCacheRegistry.itemKeys = slices.Delete(geminiCacheRegistry.itemKeys, 0, 1)
		delete(geminiCacheRegistry.items, evict)
		delete(geminiCacheRegistry.expiries, evict)
	}
	geminiCacheRegistry.items[key] = name
	geminiCacheRegistry.expiries[key] = now.Add(geminiCacheTTL)
	geminiCacheRegistry.itemKeys = append(geminiCacheRegistry.itemKeys, key)
	geminiCacheRegistry.mu.Unlock()
	return key, name
}

func pruneGeminiCachesLocked(now time.Time) {
	for key, expiry := range geminiCacheRegistry.expiries {
		if !now.Before(expiry) {
			delete(geminiCacheRegistry.items, key)
			delete(geminiCacheRegistry.expiries, key)
		}
	}
	geminiCacheRegistry.itemKeys = slices.DeleteFunc(geminiCacheRegistry.itemKeys, func(key string) bool {
		if _, ok := geminiCacheRegistry.items[key]; !ok {
			return true
		}
		expiry, tracked := geminiCacheRegistry.expiries[key]
		return tracked && !now.Before(expiry)
	})
}

func invalidateGeminiCache(key string) {
	if key == "" {
		return
	}
	geminiCacheRegistry.mu.Lock()
	delete(geminiCacheRegistry.items, key)
	delete(geminiCacheRegistry.expiries, key)
	geminiCacheRegistry.itemKeys = slices.DeleteFunc(geminiCacheRegistry.itemKeys, func(item string) bool {
		return item == key
	})
	geminiCacheRegistry.mu.Unlock()
}

// recordGeminiCacheFailure stops a model or key that rejected cachedContents
// from paying the same failed round trip on every request for a while.
func recordGeminiCacheFailure(key string) {
	now := time.Now()
	geminiCacheRegistry.mu.Lock()
	for k, expiry := range geminiCacheRegistry.failures {
		if !now.Before(expiry) {
			delete(geminiCacheRegistry.failures, k)
		}
	}
	if _, exists := geminiCacheRegistry.failures[key]; !exists && len(geminiCacheRegistry.failures) >= geminiCacheMaxEntries {
		var oldestKey string
		var oldestTime time.Time
		for k, expiry := range geminiCacheRegistry.failures {
			if oldestKey == "" || expiry.Before(oldestTime) {
				oldestKey, oldestTime = k, expiry
			}
		}
		if oldestKey != "" {
			delete(geminiCacheRegistry.failures, oldestKey)
		}
	}
	geminiCacheRegistry.failures[key] = now.Add(geminiCacheFailureTTL)
	geminiCacheRegistry.mu.Unlock()
}

func geminiTools(tools []models.LLMToolDefinition) []map[string]any {
	out := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		var params any
		if err := json.Unmarshal([]byte(tool.ParametersJSON), &params); err != nil {
			continue
		}
		out = append(out, map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
			"parameters":  sanitizeGeminiSchema(params),
		})
	}
	return out
}

// sanitizeGeminiSchema drops JSON Schema keywords the Gemini Schema message
// does not accept. additionalProperties is the one the prompt library uses;
// leaving it in makes protobuf JSON reject the whole function declaration.
func sanitizeGeminiSchema(value any) any {
	switch node := value.(type) {
	case map[string]any:
		delete(node, "additionalProperties")
		delete(node, "$schema")
		for key, child := range node {
			node[key] = sanitizeGeminiSchema(child)
		}
	case []any:
		for i, child := range node {
			node[i] = sanitizeGeminiSchema(child)
		}
	}
	return value
}

// Stream sends a streaming generateContent request.
func (c *Gemini) Stream(ctx context.Context, req Request) <-chan Event {
	events := make(chan Event, 32)
	go func() {
		defer close(events)
		c.runStream(ctx, req, events)
	}()
	return events
}

func (c *Gemini) runStream(ctx context.Context, request Request, events chan<- Event) {
	req := request
	req.Stream = true
	cacheKey, cacheName := c.resolveExplicitCacheName(ctx, req)
	body, err := c.requestBody(req, cacheName)
	if err != nil {
		sendStreamError(ctx, events, streamErrorEvent(normalizeError(err), "", ""))
		return
	}
	resp, err := c.openStream(ctx, req.Model, body, req.AttemptID)
	if err != nil && cacheName != "" {
		if apiErr, ok := errors.AsType[*Error](err); ok && apiErr.Kind == ErrHTTP && (apiErr.Status == 400 || apiErr.Status == 403 || apiErr.Status == 404) {
			invalidateGeminiCache(cacheKey)
			if fallbackBody, bodyErr := c.requestBody(req, ""); bodyErr == nil {
				resp, err = c.openStream(ctx, req.Model, fallbackBody, req.AttemptID)
			}
		}
	}
	if err != nil {
		sendStreamError(ctx, events, streamErrorEvent(err, "", ""))
		return
	}
	defer func() { _ = resp.Close() }()

	state := newGeminiStream(req, events, c.onUsage)
	state.ctx = ctx
	stopped := false
	err = scanSSE(ctx, resp, nil, func(payload string) bool {
		if !state.consume(payload) {
			stopped = true
			return false
		}
		return true
	})
	if err != nil {
		sendStreamError(ctx, events, state.partialError(err))
		return
	}
	if stopped {
		if state.terminalErr != nil {
			sendStreamError(ctx, events, state.partialError(state.terminalErr))
		}
		return
	}
	state.finish()
}

// openStream performs the streaming request and hands back the body, so the
// reading loop carries no HTTP bookkeeping.
func (c *Gemini) openStream(ctx context.Context, model string, body []byte, attemptID string) (io.ReadCloser, error) {
	path := "/models/" + url.PathEscape(model) + ":streamGenerateContent?alt=sse"
	httpReq, err := c.makeRequest(ctx, path, body, "text/event-stream", attemptID)
	if err != nil {
		return nil, normalizeError(err)
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, normalizeError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		return nil, &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
	}
	return resp.Body, nil
}
