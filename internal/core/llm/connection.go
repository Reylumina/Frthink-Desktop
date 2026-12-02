package llm

import (
	"context"

	"frthink/internal/core/models"
)

// probeConnection sends one short, non-streaming request so a saved provider can
// be checked before the author relies on it. The probe asks for a small number of
// tokens and turns thinking off: the point is the round trip and the error, not
// the answer.
func probeConnection(ctx context.Context, client Client, model string) error {
	probe := NewRequest(model, []models.LLMMessage{models.UserMessage("ping")})
	probe.Stream = false
	probe.MaxTokens = 64
	probe.Thinking = boolPointer(false)
	_, err := client.Complete(ctx, probe)
	return err
}
