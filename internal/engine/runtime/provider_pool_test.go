package runtime

import (
	"context"
	"errors"
	"slices"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

type stubPoolClient struct {
	completeFn func(context.Context, llm.Request) (string, error)
	streamFn   func(context.Context, llm.Request) <-chan llm.Event
}

func (s *stubPoolClient) Stream(ctx context.Context, req llm.Request) <-chan llm.Event {
	if s.streamFn != nil {
		return s.streamFn(ctx, req)
	}
	ch := make(chan llm.Event)
	close(ch)
	return ch
}

func (s *stubPoolClient) Complete(ctx context.Context, req llm.Request) (string, error) {
	if s.completeFn != nil {
		return s.completeFn(ctx, req)
	}
	return "", nil
}

func (s *stubPoolClient) CompleteToolCall(_ context.Context, _ llm.Request) ([]models.LLMToolCall, error) {
	return nil, nil
}

func (s *stubPoolClient) ListModels(_ context.Context) ([]string, error) { return nil, nil }
func (s *stubPoolClient) TestConnection(_ context.Context) error         { return nil }

func TestSetCredentialPoolDedupeAndExcludePrimary(t *testing.T) {
	rt := NewProviderRuntime(nil)
	rt.SetCredentialPool("prov-1", []string{" k1 ", "", "k2", "k1", "k3", "   "})

	got := rt.pooledKeys("prov-1", "k1")
	want := []string{"k2", "k3"}
	if !slices.Equal(got, want) {
		t.Fatalf("pooledKeys = %v, want %v", got, want)
	}
	if got := rt.pooledKeys("other", "k1"); len(got) != 0 {
		t.Fatalf("expected empty backup keys for unknown provider, got %v", got)
	}
}

func TestCredentialPoolFailoverComplete(t *testing.T) {
	rt := NewProviderRuntime(nil)
	rt.SetCredentialPool("prov-1", []string{"key-primary", "key-backup"})

	for _, status := range []int{429, 401} {
		var seenKeys []string
		client := &coreLocalRoutingClient{
			runtime:  rt,
			provider: models.ProviderSetting{ID: "prov-1", Model: "test-model"},
			apiKey:   "key-primary",
			base: &stubPoolClient{
				completeFn: func(_ context.Context, _ llm.Request) (string, error) {
					seenKeys = append(seenKeys, "key-primary")
					return "", &llm.Error{Kind: llm.ErrHTTP, Status: status, Body: "fail"}
				},
			},
			newBackupClient: func(apiKey string) llm.Client {
				return &stubPoolClient{
					completeFn: func(_ context.Context, _ llm.Request) (string, error) {
						seenKeys = append(seenKeys, apiKey)
						return "ok-from-" + apiKey, nil
					},
				}
			},
		}

		got, err := client.Complete(t.Context(), llm.NewRequest("test-model", nil))
		if err != nil {
			t.Fatalf("status %d: Complete() unexpected error = %v", status, err)
		}
		if got != "ok-from-key-backup" {
			t.Fatalf("status %d: got %q, want %q", status, got, "ok-from-key-backup")
		}
		if !slices.Equal(seenKeys, []string{"key-primary", "key-backup"}) {
			t.Fatalf("status %d: seenKeys = %v", status, seenKeys)
		}
	}

	// Non-failover HTTP error (400) must not try backup keys.
	backupCalled := false
	client400 := &coreLocalRoutingClient{
		runtime:  rt,
		provider: models.ProviderSetting{ID: "prov-1", Model: "test-model"},
		apiKey:   "key-primary",
		base: &stubPoolClient{
			completeFn: func(_ context.Context, _ llm.Request) (string, error) {
				return "", &llm.Error{Kind: llm.ErrHTTP, Status: 400, Body: "bad request"}
			},
		},
		newBackupClient: func(_ string) llm.Client {
			backupCalled = true
			return &stubPoolClient{}
		},
	}
	if _, err := client400.Complete(t.Context(), llm.NewRequest("test-model", nil)); err == nil {
		t.Fatal("expected 400 error to propagate")
	}
	if backupCalled {
		t.Fatal("backup client must not be called on 400 error")
	}
}

func TestCredentialPoolFailoverStream(t *testing.T) {
	rt := NewProviderRuntime(nil)
	rt.SetCredentialPool("prov-1", []string{"key-primary", "key-backup"})

	t.Run("fails over before first delta", func(t *testing.T) {
		client := &coreLocalRoutingClient{
			runtime:  rt,
			provider: models.ProviderSetting{ID: "prov-1", Model: "test-model"},
			apiKey:   "key-primary",
			base: &stubPoolClient{
				streamFn: func(_ context.Context, _ llm.Request) <-chan llm.Event {
					ch := make(chan llm.Event, 1)
					ch <- llm.Event{Type: llm.EventError, Err: &llm.Error{Kind: llm.ErrHTTP, Status: 429, Body: "rate limit"}}
					close(ch)
					return ch
				},
			},
			newBackupClient: func(apiKey string) llm.Client {
				return &stubPoolClient{
					streamFn: func(_ context.Context, _ llm.Request) <-chan llm.Event {
						ch := make(chan llm.Event, 2)
						ch <- llm.Event{Type: llm.EventDelta, Text: "from-" + apiKey}
						ch <- llm.Event{Type: llm.EventFinished}
						close(ch)
						return ch
					},
				}
			},
		}

		var gotText string
		var gotErr error
		for ev := range client.Stream(t.Context(), llm.NewRequest("test-model", nil)) {
			switch ev.Type {
			case llm.EventDelta:
				gotText += ev.Text
			case llm.EventError:
				gotErr = ev.Err
			}
		}
		if gotErr != nil {
			t.Fatalf("unexpected stream error: %v", gotErr)
		}
		if gotText != "from-key-backup" {
			t.Fatalf("gotText = %q, want %q", gotText, "from-key-backup")
		}
	})

	t.Run("does not fail over after visible delta", func(t *testing.T) {
		backupCalled := false
		client := &coreLocalRoutingClient{
			runtime:  rt,
			provider: models.ProviderSetting{ID: "prov-1", Model: "test-model"},
			apiKey:   "key-primary",
			base: &stubPoolClient{
				streamFn: func(_ context.Context, _ llm.Request) <-chan llm.Event {
					ch := make(chan llm.Event, 2)
					ch <- llm.Event{Type: llm.EventDelta, Text: "partial"}
					ch <- llm.Event{Type: llm.EventError, Err: &llm.Error{Kind: llm.ErrHTTP, Status: 429, Body: "mid-stream"}}
					close(ch)
					return ch
				},
			},
			newBackupClient: func(_ string) llm.Client {
				backupCalled = true
				return &stubPoolClient{}
			},
		}

		var gotText string
		var gotErr error
		for ev := range client.Stream(t.Context(), llm.NewRequest("test-model", nil)) {
			switch ev.Type {
			case llm.EventDelta:
				gotText += ev.Text
			case llm.EventError:
				gotErr = ev.Err
			}
		}
		if backupCalled {
			t.Fatal("backup client must not be called after EventDelta")
		}
		var apiErr *llm.Error
		if !errors.As(gotErr, &apiErr) || apiErr.Status != 429 || gotText != "partial" {
			t.Fatalf("gotText=%q gotErr=%v", gotText, gotErr)
		}
	})
}
