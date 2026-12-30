package llm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

type resilienceBackend struct {
	name       string
	model      string
	newClient  func(url string) Client
	deltaEvent func(text string) string
}

type streamFailureScenario struct {
	name          string
	timeout       bool
	wantClass     StreamFailureClass
	wantReason    string
	wantErrorKind ErrorKind
}

func resilienceBackends() []resilienceBackend {
	return []resilienceBackend{
		{
			name:  "openai-responses",
			model: "gpt-5",
			newClient: func(url string) Client {
				provider := models.ProviderSetting{
					Kind:         models.ProviderOpenAICompatible,
					Model:        "gpt-5",
					WireProtocol: new(models.WireResponses),
				}
				return NewOpenAIResponses(url, "key", provider, nil)
			},
			deltaEvent: func(text string) string {
				return fmt.Sprintf(`{"type":"response.output_text.delta","delta":%q}`, text)
			},
		},
		{
			name:  "anthropic",
			model: "claude-test",
			newClient: func(url string) Client {
				provider := models.NewProviderSetting(models.ProviderAnthropic)
				provider.Model = "claude-test"
				return NewAnthropic(url, "key", provider, nil)
			},
			deltaEvent: func(text string) string {
				return fmt.Sprintf(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":%q}}`, text)
			},
		},
		{
			name:  "gemini",
			model: "gemini-test",
			newClient: func(url string) Client {
				provider := models.NewProviderSetting(models.ProviderGemini)
				provider.Model = "gemini-test"
				return NewGemini(url, "key", provider, nil)
			},
			deltaEvent: func(text string) string {
				return fmt.Sprintf(`{"candidates":[{"content":{"role":"model","parts":[{"text":%q}]}}]}`, text)
			},
		},
	}
}

func collectStreamResult(ctx context.Context, t *testing.T, client Client, req Request) (string, *Event) {
	t.Helper()
	var text strings.Builder
	var failure *Event
	for event := range client.Stream(ctx, req) {
		switch event.Type {
		case EventDelta:
			text.WriteString(event.Text)
		case EventError:
			copied := event
			failure = &copied
		}
	}
	return text.String(), failure
}

func assertStreamFailure(t *testing.T, text string, failure *Event, partial string, scenario streamFailureScenario) {
	t.Helper()
	if !strings.Contains(text, partial) {
		t.Fatalf("delta text = %q, want partial %q", text, partial)
	}
	if failure == nil {
		t.Fatal("stream ended without an error event")
	}
	if !strings.Contains(failure.Text, partial) {
		t.Fatalf("error event lost partial output: %q", failure.Text)
	}
	if failure.FailureClass != scenario.wantClass {
		t.Fatalf("failure class = %q, want %q (err=%v)", failure.FailureClass, scenario.wantClass, failure.Err)
	}
	if failure.Reason != scenario.wantReason {
		t.Fatalf("failure reason = %q, want %q", failure.Reason, scenario.wantReason)
	}
	apiErr, ok := errors.AsType[*Error](failure.Err)
	if !ok {
		t.Fatalf("error = %T %v, want *Error", failure.Err, failure.Err)
	}
	if apiErr.Kind != scenario.wantErrorKind {
		t.Fatalf("error kind = %q, want %q (err=%v)", apiErr.Kind, scenario.wantErrorKind, apiErr)
	}
}

func TestStreamPartialOutputRetentionOnInterruptionAndTimeout(t *testing.T) {
	const partial = "前半段已经生成"
	scenarios := []streamFailureScenario{
		{
			name:          "interrupted",
			wantClass:     StreamFailureTransient,
			wantReason:    "interrupted",
			wantErrorKind: ErrStream,
		},
		{
			name:          "timeout",
			timeout:       true,
			wantClass:     StreamFailureTimeout,
			wantReason:    "timeout",
			wantErrorKind: ErrTimeout,
		},
	}

	for _, backend := range resilienceBackends() {
		for _, scenario := range scenarios {
			t.Run(backend.name+"/"+scenario.name, func(t *testing.T) {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", "text/event-stream")
					if !scenario.timeout {
						// Advertise more bytes than sent so closing mid-stream yields an unexpected EOF.
						w.Header().Set("Content-Length", "100000")
					}
					w.WriteHeader(http.StatusOK)
					writeSSE(w, backend.deltaEvent(partial))
					if scenario.timeout {
						<-r.Context().Done()
					}
				}))
				defer server.Close()

				ctx := context.Background()
				if scenario.timeout {
					var cancel context.CancelFunc
					ctx, cancel = context.WithTimeout(ctx, 80*time.Millisecond)
					defer cancel()
				}
				request := NewRequest(backend.model, []models.LLMMessage{models.UserMessage("hi")})
				text, failure := collectStreamResult(ctx, t, backend.newClient(server.URL), request)
				assertStreamFailure(t, text, failure, partial, scenario)
			})
		}
	}
}

func TestClassifyStreamErrorAndRetryPolicy(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want StreamFailureClass
	}{
		{"context canceled", context.Canceled, StreamFailureCanceled},
		{"classified cancel", &Error{Kind: ErrCancelled}, StreamFailureCanceled},
		{"deadline exceeded", context.DeadlineExceeded, StreamFailureTimeout},
		{"classified timeout", &Error{Kind: ErrTimeout}, StreamFailureTimeout},
		{"http 500", &Error{Kind: ErrHTTP, Status: 500}, StreamFailureTransient},
		{"http 429", &Error{Kind: ErrHTTP, Status: 429}, StreamFailureTransient},
		{"http 400", &Error{Kind: ErrHTTP, Status: 400}, StreamFailureFatal},
		{"stream interruption", &Error{Kind: ErrStream, Detail: "broken pipe"}, StreamFailureTransient},
		{"decoding", &Error{Kind: ErrDecoding}, StreamFailureFatal},
		{"truncated", &Error{Kind: ErrTruncated}, StreamFailureFatal},
		{"empty response", &Error{Kind: ErrEmptyResponse}, StreamFailureFatal},
		{"unexpected eof", io.ErrUnexpectedEOF, StreamFailureTransient},
		{"generic error", errors.New("boom"), StreamFailureFatal},
		{"nil", nil, StreamFailureFatal},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ClassifyStreamError(tc.err); got != tc.want {
				t.Fatalf("ClassifyStreamError(%v) = %q, want %q", tc.err, got, tc.want)
			}
		})
	}

	policy := StreamRetryPolicy{MaxAttempts: 2}
	if !policy.ShouldRetry(0, &Error{Kind: ErrStream}) {
		t.Fatal("transient stream error should be retryable on the first attempt")
	}
	if !policy.ShouldRetry(0, context.DeadlineExceeded) {
		t.Fatal("timeout should be retryable on the first attempt")
	}
	if policy.ShouldRetry(1, &Error{Kind: ErrStream}) {
		t.Fatal("last attempt must not be retried")
	}
	if policy.ShouldRetry(0, context.Canceled) {
		t.Fatal("cancellation must not be retried")
	}
	if policy.ShouldRetry(0, &Error{Kind: ErrHTTP, Status: 400}) {
		t.Fatal("fatal HTTP 400 must not be retried")
	}
}
