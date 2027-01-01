package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"
)

// completeFromTurn runs one non-streaming turn and returns its prose, or the
// provider's empty-reply diagnostic when the turn has nothing to show.
// toolOnlyDetail names the tool-call-only diagnostic when a provider has one;
// an empty emptyFallback falls back to the clipped raw body.
func completeFromTurn(ctx context.Context, c TurnClient, req Request, toolOnlyDetail, emptyFallback string) (string, error) {
	turn, err := c.CompleteTurn(ctx, req)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(turn.Text) != "" {
		return turn.Text, nil
	}
	if all := strings.TrimSpace(turn.Reasoning); all != "" {
		return "", &Error{Kind: ErrEmptyResponse, Detail: fmt.Sprintf("仅返回思考内容（%d 字），正文为空。", utf8.RuneCountInString(all))}
	}
	if toolOnlyDetail != "" && len(turn.Calls) > 0 {
		return "", &Error{Kind: ErrEmptyResponse, Detail: toolOnlyDetail}
	}
	if emptyFallback == "" {
		emptyFallback = clip(turn.raw)
	}
	return "", &Error{Kind: ErrEmptyResponse, Detail: emptyFallback}
}

// normalizeToolArgs trims raw tool arguments and turns an absent or null value
// into an empty JSON object so consumers always receive parseable arguments.
func normalizeToolArgs(raw string) string {
	args := strings.TrimSpace(raw)
	if args == "" || args == "null" {
		return "{}"
	}
	return args
}

// decodeToolArguments parses raw tool-call arguments into a JSON value,
// falling back to an empty object when the payload is blank or invalid.
func decodeToolArguments(raw string) any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	var args any = map[string]any{}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return map[string]any{}
	}
	return args
}

// doCompletionJSON sends one non-streaming request, reads the response body and
// decodes it into T. checkError turns a provider-level error payload into a
// stream error. The raw body is returned alongside the decoded value so an empty
// reply can be explained with what the server actually sent.
func doCompletionJSON[T any](client *http.Client, req *http.Request, checkError func(*T) error) (*T, string, error) {
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", normalizeError(err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := readHTTPError(req.Context(), resp)
		_ = resp.Body.Close()
		return nil, apiErr.Body, apiErr
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := readCompletionBody(resp.Body)
	if err != nil {
		return nil, "", err
	}
	raw := string(data)
	var decoded T
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, raw, &Error{Kind: ErrDecoding, Detail: err.Error(), Err: err}
	}
	if err := checkError(&decoded); err != nil {
		return nil, raw, err
	}
	return &decoded, raw, nil
}
