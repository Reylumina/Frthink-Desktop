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
	systemParts, contents := buildGeminiConversation(request.Messages)
	level := effectiveThinkingLevel(request, c.provider.ClampThinkingLevel(c.provider.EffectiveThinkingLevel()))
	body := map[string]any{
		"contents":         contents,
		"generationConfig": geminiGenerationConfig(request, level),
	}
	if cachedContentName != "" {
		body["cachedContent"] = cachedContentName
		return json.Marshal(body)
	}
	applyGeminiSystemInstruction(body, systemParts)
	applyGeminiTools(body, request)
	return json.Marshal(body)
}

type geminiConversationBuilder struct {
	systemParts []string
	contents    []geminiContent
	toolNames   map[string]string
}

func buildGeminiConversation(messages []models.LLMMessage) ([]string, []geminiContent) {
	conv := geminiConversationBuilder{
		systemParts: make([]string, 0, 1),
		contents:    make([]geminiContent, 0, len(messages)),
		toolNames:   map[string]string{},
	}
	for _, message := range messages {
		conv.add(message)
	}
	if len(conv.contents) == 0 {
		conv.contents = append(conv.contents, geminiContent{Role: "user", Parts: []map[string]any{{"text": " "}}})
	}
	return conv.systemParts, conv.contents
}

func (c *geminiConversationBuilder) add(message models.LLMMessage) {
	switch message.Role {
	case "system":
		if strings.TrimSpace(message.Content) != "" {
			c.systemParts = append(c.systemParts, message.Content)
		}
	case "tool":
		c.appendPart("user", geminiToolResponse(c.toolNames[message.ToolCallID], message))
	case "assistant":
		c.addAssistant(message)
	default:
		if strings.TrimSpace(message.Content) != "" {
			c.appendPart("user", map[string]any{"text": message.Content})
		}
	}
}

func (c *geminiConversationBuilder) addAssistant(message models.LLMMessage) {
	if strings.TrimSpace(message.Content) != "" {
		c.appendPart("model", map[string]any{"text": message.Content})
	}
	for _, call := range message.ToolCalls {
		c.toolNames[call.ID] = call.FunctionName
		c.appendPart("model", map[string]any{
			"functionCall": map[string]any{"name": call.FunctionName, "args": decodeToolArguments(call.Arguments)},
		})
	}
}

func (c *geminiConversationBuilder) appendPart(role string, part map[string]any) {
	if last := len(c.contents) - 1; last >= 0 && c.contents[last].Role == role {
		c.contents[last].Parts = append(c.contents[last].Parts, part)
		return
	}
	c.contents = append(c.contents, geminiContent{Role: role, Parts: []map[string]any{part}})
}

func geminiToolResponse(name string, message models.LLMMessage) map[string]any {
	if name == "" {
		name = "tool"
	}
	return map[string]any{
		"functionResponse": map[string]any{
			"name":     name,
			"response": map[string]any{"result": message.Content},
		},
	}
}

func geminiGenerationConfig(request Request, level models.ThinkingLevel) map[string]any {
	generation := map[string]any{
		"temperature":     min(max(request.Temperature, 0), 2),
		"maxOutputTokens": max(1, request.MaxTokens),
	}
	if request.ToolChoiceName == "" && level != models.ThinkingOff {
		generation["thinkingConfig"] = map[string]any{
			"includeThoughts": true,
			"thinkingLevel":   strings.ToUpper(string(level)),
		}
	}
	return generation
}

func applyGeminiSystemInstruction(body map[string]any, systemParts []string) {
	if len(systemParts) == 0 {
		return
	}
	body["systemInstruction"] = map[string]any{
		"parts": []map[string]any{{"text": strings.Join(systemParts, "\n\n")}},
	}
}

func applyGeminiTools(body map[string]any, request Request) {
	declarations := geminiTools(request.Tools)
	if len(declarations) == 0 {
		return
	}
	body["tools"] = []map[string]any{{"functionDeclarations": declarations}}
	if request.ToolChoiceName == "" {
		return
	}
	body["toolConfig"] = map[string]any{
		"functionCallingConfig": map[string]any{
			"mode":                 "ANY",
			"allowedFunctionNames": []string{request.ToolChoiceName},
		},
	}
}

func (c *Gemini) resolveExplicitCacheName(ctx context.Context, request Request) (cacheKey, cacheName string) {
	if strings.TrimSpace(request.ToolChoiceName) != "" || !geminiSupportsExplicitCache(request.Model) {
		return "", ""
	}
	systemText := geminiSystemText(request.Messages)
	if systemText == "" {
		return "", ""
	}
	declarations := geminiTools(request.Tools)
	toolsJSON := geminiToolsJSON(declarations)
	if Estimate(systemText)+Estimate(toolsJSON) < geminiExplicitCacheMinTokens {
		return "", ""
	}
	key := c.explicitCacheKey(request.Model, systemText, toolsJSON)
	existing, retryAt := lookupGeminiCache(key)
	if existing != "" {
		return key, existing
	}
	if time.Now().Before(retryAt) {
		return "", ""
	}
	name, ok := c.createGeminiCache(ctx, key, request.Model, systemText, declarations)
	if !ok {
		return "", ""
	}
	stored := storeGeminiCache(key, name)
	if stored == "" {
		return "", ""
	}
	return key, stored
}

func geminiSystemText(messages []models.LLMMessage) string {
	systemParts := make([]string, 0, 1)
	for _, msg := range messages {
		if msg.Role == "system" && strings.TrimSpace(msg.Content) != "" {
			systemParts = append(systemParts, msg.Content)
		}
	}
	return strings.Join(systemParts, "\n\n")
}

func geminiToolsJSON(declarations []map[string]any) string {
	if len(declarations) == 0 {
		return ""
	}
	data, err := json.Marshal(declarations)
	if err != nil {
		return ""
	}
	return string(data)
}

func (c *Gemini) explicitCacheKey(model, systemText, toolsJSON string) string {
	var digest strings.Builder
	digest.WriteString(c.provider.ID)
	digest.WriteString("|")
	digest.WriteString(c.baseURL)
	digest.WriteString("|")
	digest.WriteString(model)
	digest.WriteString("|")
	digest.WriteString(systemText)
	digest.WriteString("|")
	digest.WriteString(toolsJSON)
	sum := sha256.Sum256([]byte(digest.String()))
	return hex.EncodeToString(sum[:])
}

func lookupGeminiCache(key string) (existing string, retryAt time.Time) {
	now := time.Now()
	geminiCacheRegistry.mu.Lock()
	defer geminiCacheRegistry.mu.Unlock()
	pruneGeminiCachesLocked(now)
	existing = geminiCacheRegistry.items[key]
	if existing != "" {
		if _, tracked := geminiCacheRegistry.expiries[key]; !tracked {
			geminiCacheRegistry.expiries[key] = now.Add(geminiCacheTTL)
		}
	}
	return existing, geminiCacheRegistry.failures[key]
}

func (c *Gemini) createGeminiCache(ctx context.Context, key, model, systemText string, declarations []map[string]any) (string, bool) {
	payload, err := json.Marshal(geminiCacheCreateBody(model, systemText, declarations))
	if err != nil {
		return "", false
	}
	createCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	httpReq, err := c.makeRequest(createCtx, "/cachedContents", payload, "application/json", "")
	if err != nil {
		return "", false
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		if createCtx.Err() == nil && !errors.Is(err, context.Canceled) {
			recordGeminiCacheFailure(key)
		}
		return "", false
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_ = readHTTPError(createCtx, resp)
		_ = resp.Body.Close()
		recordGeminiCacheFailure(key)
		return "", false
	}
	data, _ := readCompletionBody(resp.Body)
	_ = resp.Body.Close()
	name := parseGeminiCacheName(data)
	if name == "" {
		return "", false
	}
	return name, true
}

func geminiCacheCreateBody(model, systemText string, declarations []map[string]any) map[string]any {
	createBody := map[string]any{
		"model": "models/" + model,
		"ttl":   geminiCacheRemoteTTL,
		"systemInstruction": map[string]any{
			"parts": []map[string]any{{"text": systemText}},
		},
	}
	if len(declarations) > 0 {
		createBody["tools"] = []map[string]any{{"functionDeclarations": declarations}}
	}
	return createBody
}

func parseGeminiCacheName(data []byte) string {
	var created struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(data, &created) != nil {
		return ""
	}
	return strings.TrimSpace(created.Name)
}

func storeGeminiCache(key, name string) string {
	now := time.Now()
	geminiCacheRegistry.mu.Lock()
	defer geminiCacheRegistry.mu.Unlock()
	pruneGeminiCachesLocked(now)
	if existing := geminiCacheRegistry.items[key]; existing != "" {
		return existing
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
	return name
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

	reader := newGeminiStream(ctx, req, events, c.onUsage)
	err = NewSSEDecoder(resp).Decode(ctx, func(event SSEEvent) bool {
		if event.Done {
			reader.state.markDone()
			return true
		}
		return reader.consume(event.Data)
	})
	if err != nil {
		reader.state.fail(err)
	}
	reader.finish()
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
		apiErr := readHTTPError(ctx, resp)
		_ = resp.Body.Close()
		return nil, apiErr
	}
	return resp.Body, nil
}
