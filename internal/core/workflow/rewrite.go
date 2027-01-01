package workflow

import (
	"context"
	"errors"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

const (
	// RewriteMaxTokens caps the completion budget for an inline rewrite.
	RewriteMaxTokens = 8192
	// RewriteBeforeRunes is the amount of preceding context sent with a rewrite.
	RewriteBeforeRunes = 500
	// RewriteAfterRunes is the amount of trailing context sent with a rewrite.
	RewriteAfterRunes = 300
)

// ErrIncompleteResponse is returned when a streamed rewrite closes without
// receiving the protocol's terminal EventFinished event.
var ErrIncompleteResponse = errors.New("改写响应未正常结束")

// RewriteInput holds the manuscript slice and style rules for an inline rewrite.
type RewriteInput struct {
	Selected      string
	Before        string
	After         string
	Instruction   string
	StyleTemplate string
	FlavorRules   string
}

// RewriteMessages builds the system and user messages for an inline rewrite.
func RewriteMessages(in RewriteInput) []models.LLMMessage {
	system := []string{
		"你是中文小说编辑。只改写【待改写片段】，严格保留未要求改动的人物事实、视角、时态和上下文衔接。只输出改写后的片段本身，不要重复上下文、不要解释、不要加引号、不要 Markdown、不要复述要求。",
	}
	style := strings.TrimSpace(in.StyleTemplate)
	if style != "" {
		system = append(system, "【仿写模板】\n"+style)
	}
	flavor := strings.TrimSpace(in.FlavorRules)
	if flavor != "" {
		system = append(system, "【文风与去 AI 规范】\n"+flavor)
	}

	sections := make([]string, 0, 4)
	if strings.TrimSpace(in.Before) != "" {
		sections = append(sections, "【上文衔接（仅供衔接，勿重复输出）】\n"+in.Before)
	}
	sections = append(sections, "【待改写片段】\n"+in.Selected)
	if strings.TrimSpace(in.After) != "" {
		sections = append(sections, "【下文衔接（仅供衔接，勿重复输出）】\n"+in.After)
	}
	instruction := strings.TrimSpace(in.Instruction)
	if instruction == "" {
		instruction = "保留原意和人物视角，让文字更自然、更有画面感。"
	}
	sections = append(sections, "【改写要求】\n"+instruction)
	return []models.LLMMessage{
		models.SystemMessage(strings.Join(system, "\n\n")),
		models.UserMessage(strings.Join(sections, "\n\n")),
	}
}

// BuildRewriteRequest builds the LLM request for an inline rewrite.
func BuildRewriteRequest(provider models.ProviderSetting, streamByDefault bool, in RewriteInput) llm.Request {
	request := llm.NewRequest(provider.ResolvedModel(), RewriteMessages(in))
	request.Stream = provider.Stream && streamByDefault
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 || request.MaxTokens > RewriteMaxTokens {
		request.MaxTokens = RewriteMaxTokens
	}
	if request.MaxTokens < 1024 {
		request.MaxTokens = 1024
	}
	request.FailOnLength = true
	return request
}

// RunRewrite executes either a non-streaming or streaming rewrite request.
// When streaming, each received delta is passed to onDelta if non-nil.
func RunRewrite(ctx context.Context, client llm.Client, req llm.Request, onDelta func(string)) (string, error) {
	if !req.Stream {
		return runCompleteRewrite(ctx, client, req)
	}
	return runStreamRewrite(ctx, client, req, onDelta)
}

func runCompleteRewrite(ctx context.Context, client llm.Client, req llm.Request) (string, error) {
	raw, err := client.Complete(ctx, req)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(raw), nil
}

func runStreamRewrite(ctx context.Context, client llm.Client, req llm.Request, onDelta func(string)) (string, error) {
	var result strings.Builder
	stream := client.Stream(ctx, req)
	for {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case event, ok := <-stream:
			if !ok {
				return "", streamClosedError(ctx)
			}
			finished, err := consumeRewriteStreamEvent(ctx, &result, onDelta, event)
			if err != nil {
				return "", err
			}
			if finished {
				return strings.TrimSpace(result.String()), nil
			}
		}
	}
}

func streamClosedError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return ErrIncompleteResponse
}

func consumeRewriteStreamEvent(ctx context.Context, result *strings.Builder, onDelta func(string), event llm.Event) (finished bool, err error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	switch event.Type {
	case llm.EventDelta:
		result.WriteString(event.Text)
		if onDelta != nil {
			onDelta(event.Text)
		}
	case llm.EventFinished:
		if err := ctx.Err(); err != nil {
			return false, err
		}
		return true, nil
	case llm.EventError:
		if event.Err != nil {
			return false, event.Err
		}
		return false, ErrIncompleteResponse
	default:
	}
	return false, nil
}
