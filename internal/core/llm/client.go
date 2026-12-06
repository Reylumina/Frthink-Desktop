package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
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

func newHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 15 * time.Minute,
		Transport: &http.Transport{
			MaxIdleConnsPerHost: 4,
			IdleConnTimeout:     90 * time.Second,
		},
	}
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

func doJSONRequest(client *http.Client, req *http.Request) ([]byte, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, normalizeError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &Error{Kind: ErrHTTP, Status: resp.StatusCode, Body: string(data)}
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
