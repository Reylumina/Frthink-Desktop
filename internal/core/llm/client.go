package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"frthink/internal/core/models"
)

// NewClient picks the protocol implementation for a provider.
func NewClient(baseURL, apiKey string, provider models.ProviderSetting, onUsage func(int)) Client {
	switch provider.Kind {
	case models.ProviderAnthropic:
		return NewAnthropic(baseURL, apiKey, provider, onUsage)
	case models.ProviderGemini:
		return NewGemini(baseURL, apiKey, provider, onUsage)
	case models.ProviderOpenAICompatible, models.ProviderDeepSeek:
		switch provider.EffectiveWireProtocol() {
		case models.WireResponses:
			return NewOpenAIResponses(baseURL, apiKey, provider, onUsage)
		case models.WireAnthropicMessages:
			return NewAnthropic(baseURL, apiKey, provider, onUsage)
		default:
			return NewOpenAI(baseURL, apiKey, provider, onUsage)
		}
	default:
		return NewOpenAI(baseURL, apiKey, provider, onUsage)
	}
}

// newHTTPRequest builds a GET (when body is nil) or JSON POST request without
// attaching a Content-Type header to bodyless GET requests.
func newHTTPRequest(ctx context.Context, endpoint string, body []byte, accept string) (*http.Request, error) {
	method := http.MethodGet
	var reader io.Reader
	if body != nil {
		method = http.MethodPost
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return nil, &Error{Kind: ErrBadURL, Detail: endpoint}
	}
	req.Header.Set("Accept", accept)
	if body != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	return req, nil
}

// contextError classifies the context's failure: a deadline is a timeout the
// author did not ask for, while a cancelled context is a stop.
func contextError(ctx context.Context) *Error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return &Error{Kind: ErrTimeout, Err: ctx.Err()}
	}
	return &Error{Kind: ErrCancelled, Err: ctx.Err()}
}

func newHTTPClient() *http.Client {
	return &http.Client{Transport: sharedTransport}
}

// sharedTransport keeps connections alive across provider clients. The app
// builds one client per request, so a per-client Transport would open a new
// connection every turn and lose keep-alive reuse.
var sharedTransport = &http.Transport{
	Proxy:                 http.ProxyFromEnvironment,
	DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
	MaxIdleConns:          16,
	MaxIdleConnsPerHost:   8,
	IdleConnTimeout:       90 * time.Second,
	ResponseHeaderTimeout: 2 * time.Minute,
}

// nonStreamingTimeout bounds a request that reads the whole body. A stream
// has no total timeout: a long chapter may take far longer than any fixed
// limit, and the author stops it through the request context.
const nonStreamingTimeout = 10 * time.Minute

func noopCancel() {
}

// withNonStreamingTimeout applies the completion ceiling only when the caller
// did not already provide a tighter deadline.
func withNonStreamingTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= nonStreamingTimeout {
		return ctx, noopCancel
	}
	return context.WithTimeout(ctx, nonStreamingTimeout)
}

func validateEndpoint(raw string) (string, error) {
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", &Error{Kind: ErrBadURL, Detail: raw}
	}
	return raw, nil
}

// maxCompletionBodyBytes caps a non-streaming completion reply. It is far above
// any real answer but stops a wrong endpoint from filling memory.
const maxCompletionBodyBytes = 32 << 20

// Error responses are bounded before redaction so a verbose endpoint cannot
// fill memory or leak credentials through Error.Body.
const (
	maxErrorBodyReadBytes = 64 << 10
	maxErrorBodyBytes     = 4 << 10
	errorBodyHeadBytes    = 3 << 10
	errorBodyTailBytes    = maxErrorBodyBytes - errorBodyHeadBytes - 3
)

var errorBodyRedactors = []struct {
	re *regexp.Regexp
	to string
}{
	{regexp.MustCompile(`(?i)\bBearer\s+\S+`), "Bearer [REDACTED]"},
	{regexp.MustCompile(`\bsk-[A-Za-z0-9._~+/=-]{3,}`), "[REDACTED]"},
	{regexp.MustCompile(`(?i)("(?:(?:x-)?api[_-]?key|access_?token|refresh_?token|client_?secret|token|secret)"\s*:\s*)"(?:[^"\\]|\\.)*"`), `${1}"[REDACTED]"`},
	{regexp.MustCompile(`(?i)(\b(?:(?:x-)?api[_-]?key|access_?token|refresh_?token|client_?secret|token|secret)\s*=\s*)[^&\s"'#]+`), `${1}[REDACTED]`},
	{regexp.MustCompile(`(?i)([?&](?:key|token)=)[^&\s"'#]+`), `${1}[REDACTED]`},
	{regexp.MustCompile(`(?i)((?:authorization|x-api-key|x-goog-api-key)\s*:\s*(?:bearer\s+)?)[^\s"',;}]+`), `${1}[REDACTED]`},
}

// readErrorBody is the single reader for non-2xx responses: bounded, closed,
// redacted, UTF-8 safe, and preserving context cancellation/timeout priority.
func readErrorBody(ctx context.Context, resp *http.Response) (string, *Error) {
	if resp == nil || resp.Body == nil {
		return "", nil
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyReadBytes))
	if err != nil && ctx != nil && ctx.Err() != nil {
		return "", contextError(ctx)
	}
	if err != nil && errors.Is(err, context.DeadlineExceeded) {
		return "", &Error{Kind: ErrTimeout, Err: err}
	}
	if err != nil && errors.Is(err, context.Canceled) {
		return "", &Error{Kind: ErrCancelled, Err: err}
	}
	return boundErrorText(redactPatterns(string(data))), nil
}

// readHTTPError classifies a non-2xx response as an HTTP error with a safe body.
func readHTTPError(ctx context.Context, resp *http.Response) *Error {
	body, err := readErrorBody(ctx, resp)
	if err != nil {
		return err
	}
	return &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: body}
}

// sanitizeErrorText applies the same redaction and size bound to provider error
// messages that arrive inside an HTTP 200 payload.
func sanitizeErrorText(text string) string {
	return boundErrorText(redactPatterns(text))
}

func redactPatterns(text string) string {
	text = strings.ToValidUTF8(text, "\uFFFD")
	for _, redactor := range errorBodyRedactors {
		text = redactor.re.ReplaceAllString(text, redactor.to)
	}
	return text
}

func boundErrorText(text string) string {
	if len(text) <= maxErrorBodyBytes {
		return text
	}
	return strings.ToValidUTF8(text[:errorBodyHeadBytes], "") + "…" + strings.ToValidUTF8(text[len(text)-errorBodyTailBytes:], "")
}

// readCompletionBody reads a non-streaming completion and reports a read or
// size failure instead of passing a short body off as a complete reply.
func readCompletionBody(body io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(body, maxCompletionBodyBytes+1))
	if err != nil {
		return nil, &Error{Kind: ErrStream, Detail: "读取响应失败：" + err.Error(), Err: err}
	}
	if len(data) > maxCompletionBodyBytes {
		return nil, &Error{Kind: ErrStream, Detail: "响应超过 32 MiB"}
	}
	return data, nil
}

func doJSONRequest(client *http.Client, req *http.Request) ([]byte, error) {
	ctx, cancel := withNonStreamingTimeout(req.Context())
	defer cancel()
	req = req.WithContext(ctx)
	resp, err := client.Do(req)
	if err != nil {
		return nil, normalizeError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, readHTTPError(req.Context(), resp)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, normalizeError(err)
	}
	return data, nil
}

func dedupeSortedStrings(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, s := range items {
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	slices.Sort(out)
	return out
}

func fetchOpenAIModelList(client *http.Client, req *http.Request) ([]string, error) {
	data, err := doJSONRequest(client, req)
	if err != nil {
		return nil, err
	}
	var decoded struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, &Error{Kind: ErrDecoding, Detail: "模型列表结构不符合预期"}
	}
	ids := make([]string, 0, len(decoded.Data))
	for _, item := range decoded.Data {
		ids = append(ids, item.ID)
	}
	return dedupeSortedStrings(ids), nil
}
