package workflow

import (
	"context"
	"errors"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

func TestRunCorpusExtract(t *testing.T) {
	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.Model = "test-model"
	provider.MaxTokens = 512
	library := models.CorpusLibrary{ID: "lib-1", Name: "描写库"}

	req := BuildCorpusExtractRequest(provider, library, []string{"雨落在铁皮屋顶上。"})
	if req.Stream || req.MaxTokens != MinCompletionTokens || req.Temperature != 0.2 {
		t.Fatalf("unexpected request: stream=%v maxTokens=%d temp=%v", req.Stream, req.MaxTokens, req.Temperature)
	}

	okClient := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return `{"entries":[{"source":"C0","title":"雨夜","text":"雨落在铁皮屋顶上。","category":"景物","tags":["雨"]}]}`, nil
		},
	}
	res := RunCorpusExtract(context.Background(), okClient, provider, library, []string{"雨落在铁皮屋顶上。"}, "book-1")
	if res.Err != nil || res.Stage != "complete" || len(res.Entries) != 1 {
		t.Fatalf("ok result = %+v", res)
	}
	if res.Entries[0].Title != "雨夜" || res.Entries[0].Source != "book-1" {
		t.Fatalf("entry = %+v", res.Entries[0])
	}

	failClient := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return "", errors.New("timeout")
		},
	}
	res = RunCorpusExtract(context.Background(), failClient, provider, library, []string{"x"}, "book-1")
	if res.Err == nil || res.Stage != "complete" {
		t.Fatalf("complete error result = %+v", res)
	}

	badJSONClient := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return "not valid json", nil
		},
	}
	res = RunCorpusExtract(context.Background(), badJSONClient, provider, library, []string{"x"}, "book-1")
	if res.Err == nil || res.Stage != "parse" {
		t.Fatalf("parse error result = %+v", res)
	}
}
