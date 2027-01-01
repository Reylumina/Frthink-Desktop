package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/distill"
	"frthink/internal/core/enhance"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/pccore"
	"frthink/internal/core/roleplay"
	"frthink/internal/engine/workspace"
)

func TestBaselineEstimateFacade(t *testing.T) {
	detail := UsageDetailFromLLM(llm.UsageDetail{
		PromptTokens: 10, CompletionTokens: 20, CacheReadTokens: 3, CacheWriteTokens: 4, Reported: true,
	})
	if detail != (UsageDetail{PromptTokens: 10, CompletionTokens: 20, CacheReadTokens: 3, CacheWriteTokens: 4, Reported: true}) {
		t.Fatalf("UsageDetailFromLLM = %+v", detail)
	}

	weights := []struct {
		r    rune
		want float64
	}{
		{'a', 0.28}, {' ', 0.2}, {'中', 1.0}, {'é', 0.6},
	}
	for _, tc := range weights {
		if got := RuneWeight(tc.r); got != tc.want {
			t.Errorf("RuneWeight(%q) = %v, want %v", tc.r, got, tc.want)
		}
	}
	if got := EstimateText(""); got != 6 {
		t.Fatalf("EstimateText(empty) = %d, want 6", got)
	}
	if got := EstimateText("abc"); got != 8 {
		t.Fatalf("EstimateText(abc) = %d, want 8", got)
	}
	if got := EstimateMessages(nil); got != 0 {
		t.Fatalf("EstimateMessages(nil) = %d", got)
	}
	if got := EstimateMessages([]models.LLMMessage{{Content: "hello"}}); got != 8 {
		t.Fatalf("EstimateMessages = %d, want 8", got)
	}

	budget, err := MakeBudget(models.AppSettings{}, "gpt-4", 0)
	if err != nil {
		t.Fatalf("MakeBudget error = %v", err)
	}
	want := Budget{ContextWindow: 128_000, InputBudget: 125_952, EffectiveInputBudget: 125_952, ReservedOutput: 1024}
	if budget != want {
		t.Fatalf("MakeBudget = %+v, want %+v", budget, want)
	}
	if _, err := MakeBudget(models.AppSettings{}, "gpt-4", 2048); !errors.Is(err, llm.ErrBudgetTooSmall) {
		t.Fatalf("small window error = %v, want ErrBudgetTooSmall", err)
	}
}

func TestBaselineFaultPolicyAndStatus(t *testing.T) {
	checkFaultClassification(t)
	checkRetryDelayFormatting(t)
	checkStreamPolicyRetry(t)
	checkPolicyErrorClassification(t)
	checkIsCancelledCases(t)
	checkEmptyResponseAndHTTPStatus(t)
}

func checkFaultClassification(t *testing.T) {
	t.Helper()
	nilFault := ClassifyFault(nil)
	if nilFault.Category != "UNKNOWN" || nilFault.Summary == "" || nilFault.Retryable || nilFault.HTTPStatus != 0 {
		t.Fatalf("ClassifyFault(nil) = %+v", nilFault)
	}
	rateFault := ClassifyFault(&llm.Error{Kind: llm.ErrHTTP, Status: 429, Body: "slow"})
	if rateFault.Category != "RATE_LIMIT" || !rateFault.Retryable || rateFault.HTTPStatus != 429 {
		t.Fatalf("ClassifyFault(429) = %+v", rateFault)
	}
	authFault := ClassifyFault(&llm.Error{Kind: llm.ErrHTTP, Status: 401})
	if authFault.Category != "AUTH" || authFault.Retryable || authFault.HTTPStatus != 401 {
		t.Fatalf("ClassifyFault(401) = %+v", authFault)
	}
	if got := FormatCauseChain(nil); got != "" {
		t.Fatalf("FormatCauseChain(nil) = %q", got)
	}
	if got := FormatCauseChain(fmt.Errorf("outer: %w", errors.New("inner"))); got != "outer: inner → inner" {
		t.Fatalf("FormatCauseChain = %q", got)
	}
}

func checkRetryDelayFormatting(t *testing.T) {
	t.Helper()
	delays := []struct {
		d    time.Duration
		want string
	}{
		{0, ""},
		{-time.Second, ""},
		{250 * time.Millisecond, "250ms"},
		{256 * time.Millisecond, "260ms"},
		{999 * time.Millisecond, "1s"},
		{1260 * time.Millisecond, "1.3s"},
	}
	for _, tc := range delays {
		if got := FormatRetryDelay(tc.d); got != tc.want {
			t.Errorf("FormatRetryDelay(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func checkStreamPolicyRetry(t *testing.T) {
	t.Helper()
	if got := DefaultStreamRetryPolicy().MaxAttempts; got != 6 {
		t.Fatalf("DefaultStreamRetryPolicy.MaxAttempts = %d, want 6", got)
	}
	policy := StreamPolicy{MaxAttempts: 3}
	if policy.ShouldRetry(0, nil) || policy.ShouldRetry(0, errors.New("fatal")) {
		t.Fatalf("ShouldRetry accepted nil or fatal error")
	}
	if !policy.ShouldRetry(0, io.EOF) || !policy.ShouldRetry(1, io.EOF) || policy.ShouldRetry(2, io.EOF) {
		t.Fatalf("ShouldRetry bounds mismatch")
	}
	zeroPolicy := StreamPolicy{}
	if !zeroPolicy.ShouldRetry(0, io.EOF) || zeroPolicy.ShouldRetry(1, io.EOF) {
		t.Fatalf("zero MaxAttempts did not default to two attempts")
	}
}

func checkPolicyErrorClassification(t *testing.T) {
	t.Helper()
	policy := StreamPolicy{MaxAttempts: 3}
	classCases := []struct {
		err  error
		want string
	}{
		{nil, ""},
		{io.EOF, "transient"},
		{context.Canceled, "canceled"},
		{context.DeadlineExceeded, "timeout"},
		{errors.New("fatal"), "fatal"},
	}
	for _, tc := range classCases {
		if got := policy.ClassifyError(tc.err); got != tc.want {
			t.Errorf("ClassifyError(%v) = %q, want %q", tc.err, got, tc.want)
		}
	}
}

func checkIsCancelledCases(t *testing.T) {
	t.Helper()
	cancelCases := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{context.Canceled, true},
		{&llm.Error{Kind: llm.ErrCancelled}, true},
		{&llm.Error{Kind: llm.ErrTimeout}, false},
	}
	for _, tc := range cancelCases {
		if got := IsCancelled(tc.err); got != tc.want {
			t.Errorf("IsCancelled(%v) = %v, want %v", tc.err, got, tc.want)
		}
	}
}

func checkEmptyResponseAndHTTPStatus(t *testing.T) {
	t.Helper()
	emptyErr := EmptyResponseError()
	if emptyErr == nil || emptyErr.Error() != "模型返回了空响应，请检查模型兼容性或切换流式模式。" {
		t.Fatalf("EmptyResponseError = %v", emptyErr)
	}
	statusCases := []struct {
		name string
		err  error
		want int
	}{
		{"nil", nil, 0},
		{"class llm error", &llm.Error{Kind: llm.ErrHTTP, Status: 418}, 418},
		{"empty response", emptyErr, 0},
		{"plain", errors.New("x"), 0},
	}
	for _, tc := range statusCases {
		if got := HTTPStatus(tc.err); got != tc.want {
			t.Errorf("HTTPStatus(%s) = %d, want %d", tc.name, got, tc.want)
		}
	}
}

func TestBaselineDiagnostics(t *testing.T) {
	checkCompleteDiagnostic(t)
	checkErrorDiagnostic(t)
	checkTruncatedFinishCases(t)
}

func checkCompleteDiagnostic(t *testing.T) {
	t.Helper()
	stats := ChatDiagnosticStats{
		ElapsedMs: 12, InputTokens: 3, OutputTokens: 4,
		VisibleChunks: 5, ReasoningChunks: 6, RetryCount: 1,
	}
	complete := BuildChatCompleteDiagnostic("task-1", 1000, stats)
	if !baselineCompleteDiagnosticOK(complete) {
		t.Fatalf("complete diagnostic = %+v", complete)
	}
	lengthStats := stats
	lengthStats.FinishReason = "length"
	if got := BuildChatCompleteDiagnostic("task-2", 0, lengthStats).Finish; got != "length" {
		t.Fatalf("finish reason = %q, want length", got)
	}
}

func baselineCompleteDiagnosticOK(d models.DiagnosticEvent) bool {
	return d.TaskRef == "task-1" && d.TaskState == "completed" && d.Operation == "chat_stream" &&
		d.Stage == "complete" && d.Result == "ok" && d.Streaming && d.OutputBudget == 1000 &&
		baselineCompleteMetricsOK(d)
}

func baselineCompleteMetricsOK(d models.DiagnosticEvent) bool {
	return d.ElapsedMs == 12 && d.InputTokens == 3 && d.OutputTokens == 4 &&
		d.ResponseChunks == 11 && d.VisibleChunks == 5 && d.ReasoningChunks == 6 &&
		d.RetryCount == 1 && d.Finish == "stop"
}

func checkErrorDiagnostic(t *testing.T) {
	t.Helper()
	stats := ChatDiagnosticStats{
		ElapsedMs: 12, InputTokens: 3, OutputTokens: 4,
		VisibleChunks: 5, ReasoningChunks: 6, RetryCount: 1,
	}
	httpErr := &llm.Error{Kind: llm.ErrHTTP, Status: 503, Body: "x"}
	failed := BuildChatErrorDiagnostic("task-3", httpErr, stats)
	if !baselineFailedDiagnosticOK(failed) {
		t.Fatalf("error diagnostic = %+v", failed)
	}
	nilFailed := BuildChatErrorDiagnostic("task-4", nil, ChatDiagnosticStats{})
	if nilFailed.Failure != "" || nilFailed.FailureCategory != "UNKNOWN" || nilFailed.HTTPStatus != 0 || nilFailed.TransportDetail != "" {
		t.Fatalf("nil error diagnostic = %+v", nilFailed)
	}

	raw, err := json.Marshal(failed)
	if err != nil {
		t.Fatalf("marshal diagnostic: %v", err)
	}
	var decoded models.DiagnosticEvent
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal diagnostic: %v", err)
	}
	if decoded.TaskRef != failed.TaskRef || decoded.FailureCategory != failed.FailureCategory || decoded.HTTPStatus != failed.HTTPStatus {
		t.Fatalf("decoded diagnostic = %+v, want %+v", decoded, failed)
	}
}

func baselineFailedDiagnosticOK(d models.DiagnosticEvent) bool {
	return d.TaskRef == "task-3" && d.TaskState == "failed" && d.Stage == "error" && d.Result == "error" &&
		d.Operation == "chat_stream" && d.Streaming && d.ResponseChunks == 11 &&
		d.HTTPStatus == 503 && d.FailureCategory == "PROVIDER" && d.Failure != "" && d.TransportDetail != ""
}

func checkTruncatedFinishCases(t *testing.T) {
	t.Helper()
	truncated := []struct {
		reason string
		want   bool
	}{
		{"length", true},
		{" LENGTH ", true},
		{"max_tokens", true},
		{"max_output_tokens", true},
		{"max_tokens_reached", true},
		{"stop", false},
		{"", false},
		{"end_turn", false},
	}
	for _, tc := range truncated {
		if got := TruncatedFinish(tc.reason); got != tc.want {
			t.Errorf("TruncatedFinish(%q) = %v, want %v", tc.reason, got, tc.want)
		}
	}
}

func TestBaselineChatMessages(t *testing.T) {
	checkMessageIndex(t)
	checkInterruptedMarkers(t)
	checkPrepareSend(t)
	checkPrepareRegenerate(t)
	checkDeleteMessage(t)
	checkSelectVariant(t)
	checkWithdrawAndRestore(t)
	checkKeepOnlySelectedVariant(t)
	checkDeleteSelectedVariant(t)
	checkClearConversation(t)
	checkDropEmptyAssistantVariant(t)
	t.Run("body append receipts", checkBodyAppendReceipts)
	checkAppendUnique(t)
}

func checkMessageIndex(t *testing.T) {
	t.Helper()
	if got := MessageIndex(nil, "x"); got != -1 {
		t.Fatalf("MessageIndex(nil) = %d", got)
	}
	if got := MessageIndex(&models.ProjectPayload{}, "x"); got != -1 {
		t.Fatalf("MessageIndex(empty) = %d", got)
	}
	dupPayload := &models.ProjectPayload{Messages: []models.ChatMessage{{ID: "dup"}, {ID: "x"}, {ID: "dup"}}}
	if got := MessageIndex(dupPayload, "dup"); got != 2 {
		t.Fatalf("MessageIndex duplicate = %d, want last index 2", got)
	}
}

func checkInterruptedMarkers(t *testing.T) {
	t.Helper()
	if IsMessageInterrupted(nil, "x") || IsMessageInterrupted(&models.ProjectPayload{}, "x") {
		t.Fatalf("empty payload reported interrupted")
	}
	MarkMessageInterrupted(nil, "x")
	ClearMessageInterrupted(nil, "x")
	interrupted := &models.ProjectPayload{}
	MarkMessageInterrupted(interrupted, "a")
	MarkMessageInterrupted(interrupted, "a")
	MarkMessageInterrupted(interrupted, "b")
	if !IsMessageInterrupted(interrupted, "a") || !IsMessageInterrupted(interrupted, "b") || len(interrupted.InterruptedMessageIDs) != 2 {
		t.Fatalf("interrupted markers = %v", interrupted.InterruptedMessageIDs)
	}
	ClearMessageInterrupted(interrupted, "a")
	if IsMessageInterrupted(interrupted, "a") || !IsMessageInterrupted(interrupted, "b") {
		t.Fatalf("clear marker left = %v", interrupted.InterruptedMessageIDs)
	}
	ClearMessageInterrupted(interrupted, "b")
	if len(interrupted.InterruptedMessageIDs) != 0 {
		t.Fatalf("clear all markers = %v", interrupted.InterruptedMessageIDs)
	}
}

func checkPrepareSend(t *testing.T) {
	t.Helper()
	sendPayload := &models.ProjectPayload{}
	assistantID, historyLen := PrepareSend(sendPayload, "hello")
	if len(sendPayload.Messages) != 2 || historyLen != 1 || assistantID != sendPayload.Messages[1].ID {
		t.Fatalf("PrepareSend = id %q len %d history %d messages %+v", assistantID, len(sendPayload.Messages), historyLen, sendPayload.Messages)
	}
	if sendPayload.Messages[0].Role != models.RoleUser || sendPayload.Messages[0].Content() != "hello" {
		t.Fatalf("user message = %+v", sendPayload.Messages[0])
	}
	if sendPayload.Messages[1].Role != models.RoleAssistant || sendPayload.Messages[1].Content() != "" {
		t.Fatalf("assistant message = %+v", sendPayload.Messages[1])
	}
}

func checkPrepareRegenerate(t *testing.T) {
	t.Helper()
	regenerate := &models.ProjectPayload{
		Messages: []models.ChatMessage{
			models.NewChatMessage(models.RoleUser, "u"),
			models.NewChatMessage(models.RoleAssistant, "a"),
		},
		InterruptedMessageIDs: []string{"will-clear"},
	}
	regenerate.Messages[1].ID = "will-clear"
	if index, ok := PrepareRegenerate(nil, "x"); index != -1 || ok {
		t.Fatalf("PrepareRegenerate(nil) = %d, %v", index, ok)
	}
	if _, ok := PrepareRegenerate(regenerate, "missing"); ok {
		t.Fatalf("PrepareRegenerate missing succeeded")
	}
	if _, ok := PrepareRegenerate(regenerate, regenerate.Messages[0].ID); ok {
		t.Fatalf("PrepareRegenerate user message succeeded")
	}
	index, ok := PrepareRegenerate(regenerate, "will-clear")
	if !ok || index != 1 || len(regenerate.Messages[1].Variants) != 2 || regenerate.Messages[1].SelectedVariant != 1 {
		t.Fatalf("PrepareRegenerate valid = index %d ok %v message %+v", index, ok, regenerate.Messages[1])
	}
	if len(regenerate.InterruptedMessageIDs) != 0 {
		t.Fatalf("PrepareRegenerate did not clear interrupted marker: %v", regenerate.InterruptedMessageIDs)
	}
}

func checkDeleteMessage(t *testing.T) {
	t.Helper()
	deletePayload := &models.ProjectPayload{Messages: []models.ChatMessage{{ID: "a"}, {ID: "b"}}}
	if DeleteMessage(deletePayload, "missing") {
		t.Fatalf("DeleteMessage missing returned true")
	}
	if !DeleteMessage(deletePayload, "a") || len(deletePayload.Messages) != 1 || deletePayload.Messages[0].ID != "b" {
		t.Fatalf("DeleteMessage = %+v", deletePayload.Messages)
	}
	if len(deletePayload.DeletedChatMessageIDs) != 1 || deletePayload.DeletedChatMessageIDs[0] != "a" {
		t.Fatalf("deleted ids = %v", deletePayload.DeletedChatMessageIDs)
	}
	if !DeleteMessage(deletePayload, "b") || len(deletePayload.DeletedChatMessageIDs) != 2 {
		t.Fatalf("DeleteMessage second = %v", deletePayload.DeletedChatMessageIDs)
	}
	if DeleteMessage(deletePayload, "a") {
		t.Fatalf("DeleteMessage already deleted returned true")
	}
}

func checkSelectVariant(t *testing.T) {
	t.Helper()
	variantPayload := &models.ProjectPayload{Messages: []models.ChatMessage{
		{ID: "single", Variants: []string{"only"}},
		{ID: "many", Variants: []string{"v0", "v1", "v2"}, SelectedVariant: 0},
	}}
	if SelectVariant(variantPayload, "missing", 1) || SelectVariant(variantPayload, "single", 1) {
		t.Fatalf("SelectVariant succeeded on invalid message")
	}
	selectCases := []struct {
		delta int
		want  int
	}{
		{1, 1},
		{1, 2},
		{1, 0},
		{-1, 2},
		{5, 1},
	}
	for _, tc := range selectCases {
		if !SelectVariant(variantPayload, "many", tc.delta) {
			t.Fatalf("SelectVariant failed")
		}
		if got := variantPayload.Messages[1].SelectedVariant; got != tc.want {
			t.Fatalf("SelectVariant delta %d -> %d, want %d", tc.delta, got, tc.want)
		}
	}
}

func checkWithdrawAndRestore(t *testing.T) {
	t.Helper()
	withdrawPayload := &models.ProjectPayload{Messages: []models.ChatMessage{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	if removed, index := WithdrawFrom(withdrawPayload, "missing"); removed != nil || index != 0 {
		t.Fatalf("WithdrawFrom missing = %v, %d", removed, index)
	}
	removed, index := WithdrawFrom(withdrawPayload, "b")
	if index != 1 || len(removed) != 2 || len(withdrawPayload.Messages) != 1 {
		t.Fatalf("WithdrawFrom = removed %d index %d left %d", len(removed), index, len(withdrawPayload.Messages))
	}
	RestoreMessages(withdrawPayload, removed, index)
	if len(withdrawPayload.Messages) != 3 || withdrawPayload.Messages[1].ID != "b" {
		t.Fatalf("RestoreMessages = %+v", withdrawPayload.Messages)
	}
	RestoreMessages(nil, removed, 0)
	RestoreMessages(withdrawPayload, nil, 0)
	if len(withdrawPayload.Messages) != 3 {
		t.Fatalf("RestoreMessages nil/empty changed payload")
	}
	RestoreMessages(withdrawPayload, []models.ChatMessage{{ID: "tail"}}, 99)
	if len(withdrawPayload.Messages) != 4 || withdrawPayload.Messages[3].ID != "tail" {
		t.Fatalf("RestoreMessages out-of-range index = %+v", withdrawPayload.Messages)
	}
	RestoreMessages(withdrawPayload, []models.ChatMessage{{ID: "head"}}, -1)
	if len(withdrawPayload.Messages) != 5 || withdrawPayload.Messages[4].ID != "head" {
		t.Fatalf("RestoreMessages negative index = %+v", withdrawPayload.Messages)
	}
}

func checkKeepOnlySelectedVariant(t *testing.T) {
	t.Helper()
	keepPayload := &models.ProjectPayload{Messages: []models.ChatMessage{
		{ID: "single", Variants: []string{"v0"}},
		{ID: "many", Variants: []string{"v0", "v1", "v2"}, VariantReasonings: []string{"r0", "r1", "r2"}, SelectedVariant: 1},
		{ID: "empty-reasoning", Variants: []string{"v0", "v1"}, VariantReasonings: []string{"r0", ""}, SelectedVariant: 1},
		{ID: "out-of-range", Variants: []string{"v0", "v1"}, SelectedVariant: 9},
	}}
	if KeepOnlySelectedVariant(keepPayload, "missing") || KeepOnlySelectedVariant(keepPayload, "single") {
		t.Fatalf("KeepOnlySelectedVariant succeeded on invalid message")
	}
	if !KeepOnlySelectedVariant(keepPayload, "many") {
		t.Fatalf("KeepOnlySelectedVariant many failed")
	}
	if !reflect.DeepEqual(keepPayload.Messages[1].Variants, []string{"v1"}) ||
		!reflect.DeepEqual(keepPayload.Messages[1].VariantReasonings, []string{"r1"}) ||
		keepPayload.Messages[1].SelectedVariant != 0 {
		t.Fatalf("kept variant = %+v", keepPayload.Messages[1])
	}
	if !KeepOnlySelectedVariant(keepPayload, "empty-reasoning") {
		t.Fatalf("KeepOnlySelectedVariant empty reasoning failed")
	}
	if keepPayload.Messages[2].VariantReasonings != nil {
		t.Fatalf("empty reasoning should be nil: %v", keepPayload.Messages[2].VariantReasonings)
	}
	if !KeepOnlySelectedVariant(keepPayload, "out-of-range") ||
		!reflect.DeepEqual(keepPayload.Messages[3].Variants, []string{"v0"}) ||
		keepPayload.Messages[3].SelectedVariant != 0 {
		t.Fatalf("out-of-range kept variant = %+v", keepPayload.Messages[3])
	}
}

func checkDeleteSelectedVariant(t *testing.T) {
	t.Helper()
	deleteVariant := &models.ProjectPayload{Messages: []models.ChatMessage{
		{ID: "single", Variants: []string{"only"}},
		{ID: "zero", Variants: nil},
		{ID: "many", Variants: []string{"v0", "v1", "v2"}, VariantReasonings: []string{"r0", "r1", "r2"}, SelectedVariant: 1},
	}}
	checkDeleteSelectedVariantRemoveMessages(t, deleteVariant)
	checkDeleteSelectedVariantMany(t, deleteVariant)
}

func checkDeleteSelectedVariantRemoveMessages(t *testing.T, deleteVariant *models.ProjectPayload) {
	if deleted, changed := DeleteSelectedVariant(deleteVariant, "missing"); deleted || changed {
		t.Fatalf("DeleteSelectedVariant missing = %v, %v", deleted, changed)
	}
	if deleted, changed := DeleteSelectedVariant(deleteVariant, "single"); !deleted || !changed || len(deleteVariant.Messages) != 2 {
		t.Fatalf("DeleteSelectedVariant single = %v, %v len=%d", deleted, changed, len(deleteVariant.Messages))
	}
	if deleted, changed := DeleteSelectedVariant(deleteVariant, "zero"); !deleted || !changed || len(deleteVariant.Messages) != 1 {
		t.Fatalf("DeleteSelectedVariant zero = %v, %v len=%d", deleted, changed, len(deleteVariant.Messages))
	}
}

func checkDeleteSelectedVariantMany(t *testing.T, deleteVariant *models.ProjectPayload) {
	if deleted, changed := DeleteSelectedVariant(deleteVariant, "many"); deleted || !changed {
		t.Fatalf("DeleteSelectedVariant many = %v, %v", deleted, changed)
	}
	many := deleteVariant.Messages[0]
	if !reflect.DeepEqual(many.Variants, []string{"v0", "v2"}) ||
		!reflect.DeepEqual(many.VariantReasonings, []string{"r0", "r2"}) ||
		many.SelectedVariant != 1 {
		t.Fatalf("DeleteSelectedVariant many = %+v", many)
	}
	if deleted, changed := DeleteSelectedVariant(deleteVariant, "many"); deleted || !changed {
		t.Fatalf("DeleteSelectedVariant many second = %v, %v", deleted, changed)
	}
	if got := deleteVariant.Messages[0].SelectedVariant; got != 0 {
		t.Fatalf("SelectedVariant after removing last = %d, want 0", got)
	}
}

func checkClearConversation(t *testing.T) {
	t.Helper()
	clearPayload := &models.ProjectPayload{Messages: []models.ChatMessage{{ID: "a"}}}
	if ClearConversation(nil) || ClearConversation(&models.ProjectPayload{}) {
		t.Fatalf("ClearConversation empty returned true")
	}
	if !ClearConversation(clearPayload) || len(clearPayload.Messages) != 0 {
		t.Fatalf("ClearConversation = %+v", clearPayload.Messages)
	}
}

func checkDropEmptyAssistantVariant(t *testing.T) {
	t.Helper()
	dropPayload := &models.ProjectPayload{Messages: []models.ChatMessage{
		{ID: "no-variants"},
		{ID: "filled", Variants: []string{"text"}},
		{ID: "multi", Variants: []string{"old", ""}, VariantReasonings: []string{"rold", "rnew"}, SelectedVariant: 1},
		{ID: "only-empty", Variants: []string{"  "}, SelectedVariant: 0},
	}}
	if DropEmptyAssistantVariant(dropPayload, "missing") {
		t.Fatalf("DropEmptyAssistantVariant missing returned true")
	}
	if DropEmptyAssistantVariant(dropPayload, "filled") {
		t.Fatalf("DropEmptyAssistantVariant filled returned true")
	}
	if !DropEmptyAssistantVariant(dropPayload, "no-variants") {
		t.Fatalf("DropEmptyAssistantVariant no-variants returned false")
	}
	if !DropEmptyAssistantVariant(dropPayload, "multi") {
		t.Fatalf("DropEmptyAssistantVariant multi returned false")
	}
	if !DropEmptyAssistantVariant(dropPayload, "only-empty") {
		t.Fatalf("DropEmptyAssistantVariant only-empty returned false")
	}
	if len(dropPayload.Messages) != 2 || dropPayload.Messages[0].ID != "filled" || dropPayload.Messages[1].ID != "multi" ||
		!reflect.DeepEqual(dropPayload.Messages[1].Variants, []string{"old"}) ||
		!reflect.DeepEqual(dropPayload.Messages[1].VariantReasonings, []string{"rold"}) ||
		dropPayload.Messages[1].SelectedVariant != 0 {
		t.Fatalf("DropEmptyAssistantVariant result = %+v", dropPayload.Messages)
	}
}

func checkBodyAppendReceipts(t *testing.T) {
	payload, first, offset := checkBodyAppendRecord(t)
	checkBodyAppendUndo(t, payload, first, offset)
	checkBodyAppendRedo(t)
}

func checkBodyAppendRecord(t *testing.T) (*models.ProjectPayload, models.BodyAppendReceipt, int) {
	offset := 10
	payload := &models.ProjectPayload{SceneBoundaryOffset: &offset}
	first := RecordBodyAppendReceipt(payload, 5, "abc")
	if offset != 13 || first.Location != 5 || first.Text != "abc" || first.ID == "" ||
		payload.LastBodyAppendUndo == nil || payload.LastBodyAppendUndo.ID != first.ID ||
		payload.LastBodyAppendRedo != nil || len(payload.BodyAppendReceipts) != 1 {
		t.Fatalf("RecordBodyAppendReceipt first = %+v offset=%d", first, offset)
	}
	second := RecordBodyAppendReceipt(payload, 20, "z")
	if offset != 13 || len(payload.BodyAppendReceipts) != 2 || payload.LastBodyAppendUndo.ID != second.ID {
		t.Fatalf("RecordBodyAppendReceipt second = %+v offset=%d", second, offset)
	}
	return payload, first, offset
}

func checkBodyAppendUndo(t *testing.T, payload *models.ProjectPayload, first models.BodyAppendReceipt, offset int) {
	secondID := payload.BodyAppendReceipts[1].ID
	UndoBodyAppendReceipt(payload, &first)
	if *payload.SceneBoundaryOffset != 10 || payload.LastBodyAppendUndo != nil || payload.LastBodyAppendRedo != &first ||
		len(payload.BodyAppendReceipts) != 1 || payload.BodyAppendReceipts[0].ID != secondID {
		t.Fatalf("UndoBodyAppendReceipt = offset=%d receipts=%+v", offset, payload.BodyAppendReceipts)
	}
	UndoBodyAppendReceipt(payload, nil)
	UndoBodyAppendReceipt(nil, &first)

	floorOffset := 2
	floorPayload := &models.ProjectPayload{SceneBoundaryOffset: &floorOffset}
	missing := models.BodyAppendReceipt{ID: "missing", Location: 0, Text: "abcdef"}
	UndoBodyAppendReceipt(floorPayload, &missing)
	if *floorPayload.SceneBoundaryOffset != 0 || len(floorPayload.BodyAppendReceipts) != 0 {
		t.Fatalf("UndoBodyAppendReceipt floor offset=%d receipts=%+v", floorOffset, floorPayload.BodyAppendReceipts)
	}
}

func checkBodyAppendRedo(t *testing.T) {
	redoOffset := 10
	redoReceipt := models.BodyAppendReceipt{ID: "r1", Location: 5, Text: "abc"}
	redoPayload := &models.ProjectPayload{
		SceneBoundaryOffset: &redoOffset,
		BodyAppendReceipts:  []models.BodyAppendReceipt{redoReceipt},
		LastBodyAppendRedo:  &redoReceipt,
	}
	RedoBodyAppendReceipt(redoPayload, &redoReceipt)
	if redoOffset != 13 || len(redoPayload.BodyAppendReceipts) != 1 ||
		redoPayload.LastBodyAppendUndo != &redoReceipt || redoPayload.LastBodyAppendRedo != nil {
		t.Fatalf("RedoBodyAppendReceipt = offset=%d receipts=%+v", redoOffset, redoPayload.BodyAppendReceipts)
	}
	RedoBodyAppendReceipt(redoPayload, nil)
	RedoBodyAppendReceipt(nil, &redoReceipt)
}

func checkAppendUnique(t *testing.T) {
	t.Helper()
	uniqueCases := []struct {
		name  string
		base  []int
		extra []int
		want  []int
	}{
		{"nil base", nil, []int{1, 2, 2, 3}, []int{1, 2, 3}},
		{"existing skipped", []int{1, 2}, []int{2, 3}, []int{1, 2, 3}},
		{"no extras", []int{1}, nil, []int{1}},
	}
	for _, tc := range uniqueCases {
		if got := AppendUnique(tc.base, tc.extra...); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("AppendUnique(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := AppendUnique([]string{}, "a", "a"); !reflect.DeepEqual(got, []string{"a"}) {
		t.Errorf("AppendUnique strings = %v", got)
	}
}

func TestBaselineRequestSnapshots(t *testing.T) {
	checkNilRequestSnapshots(t)
	checkRequestSnapshotCountTrim(t)
	checkRequestSnapshotTokenBudget(t)
	checkRecordRequestSnapshot(t)
	checkDeleteAndClearRequestSnapshots(t)
}

func checkNilRequestSnapshots(t *testing.T) {
	t.Helper()
	RecordRequestSnapshot(nil, models.RequestSnapshot{ID: "x"})
	TrimRequestSnapshots(nil)
	if DeleteRequestSnapshots(nil, []string{"x"}) || ClearRequestSnapshots(nil) {
		t.Fatalf("nil payload snapshot helpers returned true")
	}
}

func checkRequestSnapshotCountTrim(t *testing.T) {
	t.Helper()
	snapshots := make([]models.RequestSnapshot, 31)
	for i := range snapshots {
		snapshots[i] = models.RequestSnapshot{ID: fmt.Sprintf("s%d", i), EstimatedInputTokens: 1}
	}
	payload := &models.ProjectPayload{RequestSnapshots: snapshots}
	TrimRequestSnapshots(payload)
	if len(payload.RequestSnapshots) != SnapshotLimit || payload.RequestSnapshots[0].ID != "s1" ||
		payload.RequestSnapshots[len(payload.RequestSnapshots)-1].ID != "s30" {
		t.Fatalf("count trim = len %d first %q", len(payload.RequestSnapshots), payload.RequestSnapshots[0].ID)
	}
}

func checkRequestSnapshotTokenBudget(t *testing.T) {
	t.Helper()
	budgetPayload := &models.ProjectPayload{RequestSnapshots: []models.RequestSnapshot{
		{ID: "big", EstimatedInputTokens: 150_000},
		{ID: "a", EstimatedInputTokens: 40_000},
		{ID: "b", EstimatedInputTokens: 40_000},
	}}
	TrimRequestSnapshots(budgetPayload)
	if len(budgetPayload.RequestSnapshots) != 2 || budgetPayload.RequestSnapshots[0].ID != "a" || budgetPayload.RequestSnapshots[1].ID != "b" {
		t.Fatalf("token trim = %+v", budgetPayload.RequestSnapshots)
	}
	singlePayload := &models.ProjectPayload{RequestSnapshots: []models.RequestSnapshot{{ID: "huge", EstimatedInputTokens: 500_000}}}
	TrimRequestSnapshots(singlePayload)
	if len(singlePayload.RequestSnapshots) != 1 {
		t.Fatalf("single huge snapshot was dropped")
	}
}

func checkRecordRequestSnapshot(t *testing.T) {
	t.Helper()
	recordPayload := &models.ProjectPayload{}
	RecordRequestSnapshot(recordPayload, models.RequestSnapshot{ID: "first", EstimatedInputTokens: 1})
	if len(recordPayload.RequestSnapshots) != 1 || recordPayload.RequestSnapshots[0].ID != "first" {
		t.Fatalf("record snapshot = %+v", recordPayload.RequestSnapshots)
	}
}

func checkDeleteAndClearRequestSnapshots(t *testing.T) {
	t.Helper()
	deletePayload := &models.ProjectPayload{RequestSnapshots: []models.RequestSnapshot{{ID: "a"}, {ID: "b"}, {ID: "c"}}}
	if DeleteRequestSnapshots(deletePayload, nil) || DeleteRequestSnapshots(deletePayload, []string{"a"}) == false {
		t.Fatalf("DeleteRequestSnapshots basic behavior unexpected")
	}
	if !reflect.DeepEqual(deletePayload.RequestSnapshots, []models.RequestSnapshot{{ID: "b"}, {ID: "c"}}) {
		t.Fatalf("DeleteRequestSnapshots = %+v", deletePayload.RequestSnapshots)
	}
	if DeleteRequestSnapshots(deletePayload, []string{"missing"}) {
		t.Fatalf("DeleteRequestSnapshots missing id returned true")
	}
	emptyPayload := &models.ProjectPayload{}
	if DeleteRequestSnapshots(emptyPayload, []string{"a"}) || ClearRequestSnapshots(emptyPayload) {
		t.Fatalf("empty snapshots returned true")
	}
	if !ClearRequestSnapshots(deletePayload) || len(deletePayload.RequestSnapshots) != 0 {
		t.Fatalf("ClearRequestSnapshots = %+v", deletePayload.RequestSnapshots)
	}
}

type baselineCheckpoint struct {
	Step int    `json:"step"`
	Name string `json:"name"`
}

func TestBaselineCheckpointStores(t *testing.T) {
	dir := t.TempDir()
	state := baselineCheckpoint{Step: 2, Name: "draft"}
	checkCheckpointStoreRoundTrip(t, dir, state)
	checkCheckpointStoreErrors(t, dir, state)
	t.Run("quick distill store memory", func(t *testing.T) {
		checkQuickDistillNil(t)
		checkQuickDistillMemoryStore(t)
	})
	t.Run("quick distill store disk", checkQuickDistillDiskStore)
}

func checkCheckpointStoreRoundTrip(t *testing.T, dir string, state baselineCheckpoint) {
	t.Helper()
	checkpoints := NewCheckpointStore[baselineCheckpoint](dir)
	if got, ok, err := checkpoints.Load("missing"); ok || err != nil || got != (baselineCheckpoint{}) {
		t.Fatalf("Load missing = %+v, %v, %v", got, ok, err)
	}
	if err := checkpoints.Save("a/b", state); err != nil {
		t.Fatalf("Save error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a_b.json")); err != nil {
		t.Fatalf("sanitized checkpoint file missing: %v", err)
	}
	if got, ok, err := checkpoints.Load("a/b"); err != nil || !ok || got != state {
		t.Fatalf("Load = %+v, %v, %v", got, ok, err)
	}
	if err := checkpoints.Save("", baselineCheckpoint{Name: "default"}); err != nil {
		t.Fatalf("Save default error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "default.json")); err != nil {
		t.Fatalf("default checkpoint file missing: %v", err)
	}
	if err := checkpoints.Delete("missing"); err != nil {
		t.Fatalf("Delete missing error = %v", err)
	}
	if err := checkpoints.Delete("a/b"); err != nil {
		t.Fatalf("Delete existing error = %v", err)
	}
	if _, ok, err := checkpoints.Load("a/b"); ok || err != nil {
		t.Fatalf("Load after delete = %v, %v", ok, err)
	}
}

func checkCheckpointStoreErrors(t *testing.T, dir string, state baselineCheckpoint) {
	t.Helper()
	checkpoints := NewCheckpointStore[baselineCheckpoint](dir)
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, _, err := checkpoints.Load("bad"); err == nil {
		t.Fatalf("Load corrupt JSON returned nil error")
	}
	fileAsDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(fileAsDir, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := NewCheckpointStore[baselineCheckpoint](fileAsDir).Save("x", state); err == nil {
		t.Fatalf("Save into file path returned nil error")
	}
}

func checkQuickDistillNil(t *testing.T) {
	t.Helper()
	var nilStore *QuickDistillStore
	if err := nilStore.Save(distill.QuickCheckpoint{TaskID: "x"}); err != nil {
		t.Fatalf("nil Save error = %v", err)
	}
	if got, ok, err := nilStore.Load("x"); ok || err != nil || !reflect.DeepEqual(got, distill.QuickCheckpoint{}) {
		t.Fatalf("nil Load = %+v, %v, %v", got, ok, err)
	}
	if nilStore.HasQuickDistill("x") {
		t.Fatalf("nil HasQuickDistill = true")
	}
	if err := nilStore.DeleteQuickDistill("x"); err != nil {
		t.Fatalf("nil Delete error = %v", err)
	}
}

func checkQuickDistillMemoryStore(t *testing.T) {
	store := NewQuickDistillStore("   ")
	if store.dir != "" {
		t.Fatalf("trimmed dir = %q, want empty", store.dir)
	}
	cp := distill.QuickCheckpoint{TaskID: "task-1", Stage: 2, Status: "running", UpdatedAt: 99}
	if err := store.Save(cp); err != nil {
		t.Fatalf("memory Save error = %v", err)
	}
	if !store.HasQuickDistill("task-1") {
		t.Fatalf("memory HasQuickDistill = false")
	}
	got, ok, err := store.Load("task-1")
	if err != nil || !ok || got.TaskID != "task-1" || got.Stage != 2 || got.Status != "running" || got.UpdatedAt != 99 {
		t.Fatalf("memory Load = %+v, %v, %v", got, ok, err)
	}
	if _, ok, err := store.Load("missing"); ok || err != nil {
		t.Fatalf("memory Load missing = %v, %v", ok, err)
	}
	if err := store.DeleteQuickDistill("task-1"); err != nil || store.HasQuickDistill("task-1") {
		t.Fatalf("memory Delete = %v, has=%v", err, store.HasQuickDistill("task-1"))
	}
	if err := store.DeleteQuickDistill("task-1"); err != nil {
		t.Fatalf("memory Delete missing = %v", err)
	}
}

func checkQuickDistillDiskStore(t *testing.T) {
	dir := t.TempDir()
	store := NewQuickDistillStore(dir)
	cp := distill.QuickCheckpoint{TaskID: "a/b c", Stage: 1, Status: "paused"}
	if err := store.Save(cp); err != nil {
		t.Fatalf("disk Save error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "a_b_c.json")); err != nil {
		t.Fatalf("sanitized quick distill file missing: %v", err)
	}
	if !store.HasQuickDistill("a/b c") {
		t.Fatalf("disk HasQuickDistill = false")
	}
	got, ok, err := store.Load("a/b c")
	if !baselineDiskQuickCheckpointOK(got, ok, err) {
		t.Fatalf("disk Load = %+v, %v, %v", got, ok, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{bad"), 0o600); err != nil {
		t.Fatalf("write corrupt: %v", err)
	}
	if _, _, err := store.Load("broken"); err == nil {
		t.Fatalf("disk Load corrupt returned nil error")
	}
	if err := store.DeleteQuickDistill("a/b c"); err != nil || store.HasQuickDistill("a/b c") {
		t.Fatalf("disk Delete = %v, has=%v", err, store.HasQuickDistill("a/b c"))
	}
	if err := store.DeleteQuickDistill("missing"); err != nil {
		t.Fatalf("disk Delete missing = %v", err)
	}
	fileAsDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(fileAsDir, []byte("x"), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := NewQuickDistillStore(fileAsDir).Save(cp); err == nil {
		t.Fatalf("disk Save into file path returned nil error")
	}
}

func baselineDiskQuickCheckpointOK(got distill.QuickCheckpoint, ok bool, err error) bool {
	return err == nil && ok && got.TaskID == "a/b c" && got.Stage == 1 && got.Status == "paused"
}

func TestBaselinePruneHistory(t *testing.T) {
	msg := func(content, reasoning string) models.LLMMessage {
		return models.LLMMessage{Content: content, ReasoningContent: reasoning}
	}
	cases := []struct {
		name        string
		messages    []models.LLMMessage
		budget      int
		wantLen     int
		wantDropped int
		wantTokens  int
	}{
		{"nil messages", nil, 100, 0, 0, 0},
		{"empty messages", []models.LLMMessage{}, 100, 0, 0, 0},
		{"zero budget keeps last", []models.LLMMessage{msg("a", ""), msg("b", ""), msg("c", "")}, 0, 1, 2, 7},
		{"negative budget keeps last", []models.LLMMessage{msg("a", ""), msg("b", "")}, -5, 1, 1, 7},
		{"single message always kept", []models.LLMMessage{msg("a", "")}, 1, 1, 0, 7},
		{"two messages fit", []models.LLMMessage{msg("a", ""), msg("b", "")}, 34, 2, 0, 14},
		{"budget trims first", []models.LLMMessage{msg("a", ""), msg("b", "")}, 30, 1, 1, 7},
		{"reasoning counts toward cost", []models.LLMMessage{msg("a", "a"), msg("b", "")}, 34, 1, 1, 7},
		{"reasoning fits with enough budget", []models.LLMMessage{msg("a", "a"), msg("b", "")}, 35, 2, 0, 14},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			kept, dropped, tokens := PruneHistory(tc.messages, tc.budget)
			if len(kept) != tc.wantLen || dropped != tc.wantDropped || tokens != tc.wantTokens {
				t.Fatalf("PruneHistory = len %d dropped %d tokens %d, want len %d dropped %d tokens %d",
					len(kept), dropped, tokens, tc.wantLen, tc.wantDropped, tc.wantTokens)
			}
			if tc.wantLen > 0 && len(kept) > 0 && kept[len(kept)-1].Content != tc.messages[len(tc.messages)-1].Content {
				t.Fatalf("kept slice does not end with newest message: %+v", kept)
			}
		})
	}
}

func TestBaselineSelectBodyRange(t *testing.T) {
	cases := []struct {
		name      string
		in        PromptInputs
		wantBody  string
		wantKind  string
		wantCount int
		wantStart int
		wantEnd   int
		wantHash  string
		wantSet   bool
		wantErr   bool
	}{
		{
			name: "zero inputs", in: PromptInputs{},
			wantBody: "", wantKind: "full", wantSet: true,
		},
		{
			name: "send whole", in: PromptInputs{BodyText: "abcdef", BodyPromptSendWhole: true},
			wantBody: "abcdef", wantKind: "full", wantSet: true,
		},
		{
			name: "tail slice", in: PromptInputs{BodyText: "0123456789", BodyPromptTailCodePoints: 4},
			wantBody: "6789", wantKind: "tail", wantCount: 4, wantSet: true,
		},
		{
			name: "tail larger than text", in: PromptInputs{BodyText: "abc", BodyPromptTailCodePoints: 100},
			wantBody: "abc", wantKind: "full", wantSet: true,
		},
		{
			name: "explicit range",
			in: PromptInputs{
				BodyText:                 "abcdef",
				BodyPromptStartCodePoint: new(1),
				BodyPromptEndCodePoint:   new(4),
			},
			wantBody: "bcd", wantKind: "range", wantCount: 3, wantStart: 1, wantEnd: 4, wantSet: true,
		},
		{
			name: "range end clamped",
			in: PromptInputs{
				BodyText:                 "abc",
				BodyPromptStartCodePoint: new(1),
				BodyPromptEndCodePoint:   new(10),
			},
			wantBody: "bc", wantKind: "range", wantCount: 2, wantStart: 1, wantEnd: 3, wantSet: true,
		},
		{
			name: "range start at end",
			in: PromptInputs{
				BodyText:                 "abc",
				BodyPromptStartCodePoint: new(3),
				BodyPromptEndCodePoint:   new(5),
			},
			wantBody: "", wantKind: "range", wantStart: 3, wantEnd: 3, wantSet: true,
		},
		{
			name: "range start past end",
			in: PromptInputs{
				BodyText:                 "abc",
				BodyPromptStartCodePoint: new(5),
				BodyPromptEndCodePoint:   new(8),
			},
			wantBody: "", wantKind: "range", wantStart: 5, wantEnd: 5, wantSet: true,
		},
		{
			name: "invalid range falls back to tail",
			in: PromptInputs{
				BodyText:                 "abcdef",
				BodyPromptStartCodePoint: new(2),
				BodyPromptEndCodePoint:   new(2),
			},
			wantBody: "abcdef", wantKind: "full", wantSet: true,
		},
		{
			name: "negative range falls back to tail",
			in: PromptInputs{
				BodyText:                 "abcdef",
				BodyPromptStartCodePoint: new(-1),
				BodyPromptEndCodePoint:   new(2),
			},
			wantBody: "abcdef", wantKind: "full", wantSet: true,
		},
		{
			name: "continuation anchor",
			in: PromptInputs{
				BodyText: "abcdef", BodyPromptSendWhole: true,
				ContinuationAnchor: new(3),
			},
			wantBody: "abc", wantKind: "anchor", wantCount: 3,
			wantHash: workspace.AnchorPrefixHash("abc"), wantSet: true,
		},
		{
			name: "zero anchor keeps existing hash unset",
			in: PromptInputs{
				BodyText: "abcdef", BodyPromptSendWhole: true,
				ContinuationAnchor: new(0), ExistingAnchorHash: "keep",
			},
			wantBody: "abcdef", wantKind: "full", wantHash: "keep", wantSet: false,
		},
		{
			name: "anchor beyond end uses whole prefix",
			in: PromptInputs{
				BodyText: "abcdef", BodyPromptSendWhole: true,
				ContinuationAnchor: new(99),
			},
			wantBody: "abcdef", wantKind: "anchor", wantCount: 6,
			wantHash: workspace.AnchorPrefixHash("abcdef"), wantSet: true,
		},
		{
			name: "no anchor clears existing hash",
			in: PromptInputs{
				BodyText: "abc", BodyPromptSendWhole: true, ExistingAnchorHash: "stale",
			},
			wantBody: "abc", wantKind: "full", wantHash: "", wantSet: true,
		},
		{
			name: "window without source service errors",
			in: PromptInputs{
				BodyText: "tail", BodyPromptSendWhole: true,
				Window: &workspace.BodyWindow{StartPage: 1, StartUTF16: 10},
			},
			wantBody: "tail", wantKind: "full", wantSet: true, wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, bodyRange, hash, set, err := SelectBodyRange(tc.in)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("SelectBodyRange returned nil error")
				}
			} else if err != nil {
				t.Fatalf("SelectBodyRange error = %v", err)
			}
			if body != tc.wantBody || bodyRange.Kind != tc.wantKind || bodyRange.Count != tc.wantCount ||
				bodyRange.Start != tc.wantStart || bodyRange.End != tc.wantEnd ||
				hash != tc.wantHash || set != tc.wantSet {
				t.Fatalf("SelectBodyRange = body %q range %+v hash %q set %v, want body %q kind %s count %d start %d end %d hash %q set %v",
					body, bodyRange, hash, set, tc.wantBody, tc.wantKind, tc.wantCount, tc.wantStart, tc.wantEnd, tc.wantHash, tc.wantSet)
			}
		})
	}
}

func TestBaselineRoleplayHelpers(t *testing.T) {
	checkStripRoleplayJSONFence(t)
	checkParseMomentsResponse(t)
	checkIndexCharactersByID(t)
	checkIsNarrativeAction(t)
	checkRoleplayLocations(t)
}

func checkStripRoleplayJSONFence(t *testing.T) {
	t.Helper()
	fences := []struct {
		in   string
		want string
	}{
		{"", ""},
		{`  {"a":1}  `, `{"a":1}`},
		{"```json\n{\"a\":1}\n```", `{"a":1}`},
		{"```\n[1,2]\n```", `[1,2]`},
		{`prefix {"a":1} suffix`, `{"a":1}`},
		{`prefix [1,2] suffix {"a":3}`, `[1,2]`},
		{`no json here`, `no json here`},
		{`{"a":1`, `{"a":1`},
		{"```json\n```", ""},
	}
	for _, tc := range fences {
		if got := stripRoleplayJSONFence(tc.in); got != tc.want {
			t.Errorf("stripRoleplayJSONFence(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func checkParseMomentsResponse(t *testing.T) {
	t.Helper()
	if posts, err := parseMomentsResponse(""); err == nil || posts != nil {
		t.Fatalf("parseMomentsResponse(empty) = %v, %v", posts, err)
	}
	if _, err := parseMomentsResponse("{bad"); err == nil {
		t.Fatalf("parseMomentsResponse invalid returned nil error")
	}
	empty, err := parseMomentsResponse("```json\n[]\n```")
	if err != nil || len(empty) != 0 {
		t.Fatalf("parseMomentsResponse empty array = %v, %v", empty, err)
	}
	emptyObject, err := parseMomentsResponse("{}")
	if err != nil || len(emptyObject) != 0 {
		t.Fatalf("parseMomentsResponse empty object = %v, %v", emptyObject, err)
	}
	arrayPosts, err := parseMomentsResponse("```json\n[{\"id\":\"m1\",\"authorName\":\"A\",\"text\":\"hi\"}]\n```")
	if !baselineMomentArrayOK(arrayPosts, err) {
		t.Fatalf("parseMomentsResponse array = %+v, %v", arrayPosts, err)
	}
	objectPosts, err := parseMomentsResponse(`{"posts":[{"id":"m2","authorName":"B","text":"yo"}]}`)
	if !baselineMomentObjectOK(objectPosts, err) {
		t.Fatalf("parseMomentsResponse object = %+v, %v", objectPosts, err)
	}
}

func baselineMomentArrayOK(posts []roleplay.MomentPost, err error) bool {
	return err == nil && len(posts) == 1 && posts[0].ID == "m1" &&
		posts[0].AuthorName == "A" && posts[0].Text == "hi"
}

func baselineMomentObjectOK(posts []roleplay.MomentPost, err error) bool {
	return err == nil && len(posts) == 1 && posts[0].ID == "m2" && posts[0].Text == "yo"
}

func checkIndexCharactersByID(t *testing.T) {
	t.Helper()
	if indexed := indexCharactersByID(nil); indexed == nil || len(indexed) != 0 {
		t.Fatalf("indexCharactersByID(nil) = %v", indexed)
	}
	indexed := indexCharactersByID([]models.CharacterCard{
		{ID: "c1", Name: "First"},
		{ID: "c1", Name: "Second"},
		{ID: "", Name: "NoID"},
	})
	if len(indexed) != 2 || indexed["c1"].Name != "Second" || indexed[""].Name != "NoID" {
		t.Fatalf("indexCharactersByID = %+v", indexed)
	}
}

func checkIsNarrativeAction(t *testing.T) {
	t.Helper()
	actions := []struct {
		action roleplay.ActionType
		want   bool
	}{
		{roleplay.ActionStart, true},
		{roleplay.ActionPlay, true},
		{roleplay.ActionSpeak, true},
		{roleplay.ActionGroupChat, true},
		{roleplay.ActionObserve, true},
		{roleplay.ActionAction, true},
		{roleplay.ActionMove, false},
		{roleplay.ActionTime, false},
		{roleplay.ActionMessage, false},
		{roleplay.ActionType(""), false},
	}
	for _, tc := range actions {
		if got := isNarrativeAction(tc.action); got != tc.want {
			t.Errorf("isNarrativeAction(%q) = %v, want %v", tc.action, got, tc.want)
		}
	}
}

func checkRoleplayLocations(t *testing.T) {
	t.Helper()
	locations := []roleplay.Location{
		{ID: "hall", Name: " 大厅 "},
		{ID: "empty-name", Name: "   "},
	}
	if hasRoleplayLocation(nil, "hall") {
		t.Fatalf("hasRoleplayLocation(nil) = true")
	}
	if !hasRoleplayLocation(locations, "hall") || hasRoleplayLocation(locations, "missing") {
		t.Fatalf("hasRoleplayLocation lookup mismatch")
	}
	locationNames := []struct {
		id   string
		want string
	}{
		{"hall", "大厅"},
		{"empty-name", "empty-name"},
		{"missing", "missing"},
	}
	for _, tc := range locationNames {
		if got := roleplayLocationName(locations, tc.id); got != tc.want {
			t.Errorf("roleplayLocationName(%q) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestBaselineResolveRoleModel(t *testing.T) {
	settingsWithPrimary := models.AppSettings{PrimaryModel: " custom-primary ", WritingModel: "writer"}
	provider := models.ProviderSetting{Kind: models.ProviderDeepSeek, Model: " deepseek-x "}
	cases := []struct {
		name     string
		settings models.AppSettings
		provider models.ProviderSetting
		role     models.ModelRole
		want     string
	}{
		{"explicit role model wins", settingsWithPrimary, provider, models.ModelRolePrimary, "custom-primary"},
		{"writing model fallback", models.AppSettings{WritingModel: " writer "}, provider, models.ModelRolePrimary, "writer"},
		{"provider model fallback", models.AppSettings{}, provider, models.ModelRoleTranslation, "deepseek-x"},
		{"catalog fallback", models.AppSettings{}, models.ProviderSetting{Kind: models.ProviderDeepSeek}, models.ModelRolePrimary, "deepseek-flash"},
		{"zero fallback", models.AppSettings{}, models.ProviderSetting{}, models.ModelRolePrimary, ""},
		{"translation explicit", models.AppSettings{TranslationModel: " trans "}, provider, models.ModelRoleTranslation, "trans"},
		{"summary includes primary", models.AppSettings{PrimaryModel: "primary"}, provider, models.ModelRoleSummary, "primary"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveRoleModel(tc.settings, tc.provider, tc.role); got != tc.want {
				t.Fatalf("ResolveRoleModel = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestBaselineRemoteRequestBuilders(t *testing.T) {
	t.Run("translation request normalization", checkRemoteTranslationRequest)
	t.Run("translation request empty glossary", checkRemoteTranslationRequestEmptyGlossary)
	t.Run("enhanced request zero input", checkRemoteEnhancedRequestZero)
	t.Run("enhanced request mapping", checkRemoteEnhancedRequestMapping)
	t.Run("convertEnhancedSteps", checkConvertEnhancedSteps)
}

func checkRemoteTranslationRequest(t *testing.T) {
	sourceHash := models.ContentHash("source")
	req := BuildRemoteTranslationRequest(
		"  ", "p1", "zh", "source", " m1 ", -3, []string{"c1", "c2"},
		[]models.TranslationGlossaryEntry{
			{Source: " a ", Target: " A "},
			{Source: "b", Target: "B", Enabled: new(false)},
			{Source: "a", Target: "dup"},
			{Source: "", Target: "X"},
			{Source: "long", Target: strings.Repeat("x", 65)},
		},
	)
	if req.ClientID != models.ManagedTranslationClientID("local", "p1", "zh", sourceHash, "m1", 0) {
		t.Fatalf("ClientID = %q", req.ClientID)
	}
	if req.ProjectID != models.ManagedTranslationProjectID("local", "p1") ||
		req.Target != "zh" || req.SourceHash != sourceHash || req.Model != "m1" ||
		req.StartIndex != 0 || !reflect.DeepEqual(req.Chunks, []string{"c1", "c2"}) {
		t.Fatalf("translation request = %+v", req)
	}
	if !reflect.DeepEqual(req.TranslationTerms, map[string]string{"a": "A"}) {
		t.Fatalf("translation terms = %+v", req.TranslationTerms)
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatalf("marshal request: %v", err)
	}
	var decoded pccore.TranslationTaskRequest
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("unmarshal request: %v", err)
	}
	if !reflect.DeepEqual(decoded, req) {
		t.Fatalf("decoded request = %+v, want %+v", decoded, req)
	}
}

func checkRemoteTranslationRequestEmptyGlossary(t *testing.T) {
	sourceHash := models.ContentHash("src")
	req := BuildRemoteTranslationRequest("me", "p1", "zh", "src", " model ", -1, nil, nil)
	if req.ClientID != models.ManagedTranslationClientID("me", "p1", "zh", sourceHash, "model", 0) ||
		req.ProjectID != models.ManagedTranslationProjectID("me", "p1") ||
		req.SourceHash != sourceHash || req.Model != "model" || req.StartIndex != 0 ||
		req.Chunks != nil || req.TranslationTerms != nil {
		t.Fatalf("translation request = %+v", req)
	}
}

func checkRemoteEnhancedRequestZero(t *testing.T) {
	req := BuildRemoteEnhancedRequest("  ", enhance.Input{}, "", "")
	if !strings.HasPrefix(req.ClientRequestID, "enh-") || len(req.ClientRequestID) <= len("enh-") {
		t.Fatalf("ClientRequestID = %q", req.ClientRequestID)
	}
	if req.ProjectID != "" || req.Mode != string(enhance.ModeFaithful) || req.WritingModel != "" ||
		req.ReviewModel != "" || req.BookWorldbooks != nil || req.GlobalSkills != nil ||
		req.StyleSkill != nil || req.CorpusReferences != nil || req.MentionedNPCs != nil {
		t.Fatalf("zero enhanced request = %+v", req)
	}
	again := BuildRemoteEnhancedRequest("p", enhance.Input{}, "", "")
	if again.ClientRequestID == req.ClientRequestID {
		t.Fatalf("ClientRequestID was not unique")
	}
}

func checkRemoteEnhancedRequestMapping(t *testing.T) {
	in := enhance.Input{
		Mode:            enhance.ModeCreative,
		UserPrompt:      "up",
		RecentContext:   "rc",
		GlobalPersona:   "gp",
		WorldSummary:    " ws ",
		Relationships:   "rel",
		CurrentState:    "cs",
		Characters:      []models.CharacterCard{{Name: " Alice "}, {Name: "   "}, {Name: "Bob"}},
		MentionText:     "@x",
		PlotSummary:     "ps",
		StyleTemplate:   "st",
		StyleSkillBlock: " ss ",
		GlobalSkill:     " gs ",
		CorpusNotes:     " cn ",
		AIFlavorRules:   []string{"r1"},
		ForbiddenWords:  []string{"w1"},
		AIReviewEnabled: true,
		MaxOutputTokens: 123,
		WritingModel:    " fallback ",
	}
	req := BuildRemoteEnhancedRequest(" p1 ", in, " w ", " r ")
	if !baselineEnhancedRequestCoreOK(req) || !baselineEnhancedRequestModelsOK(req) {
		t.Fatalf("mapped request = %+v", req)
	}
	if !baselineEnhancedRulesOK(req) {
		t.Fatalf("rules = %v words = %v", req.AIFlavorRules, req.ForbiddenWords)
	}
	if !reflect.DeepEqual(req.MentionedNPCs, []string{"Alice", "Bob"}) {
		t.Fatalf("MentionedNPCs = %v", req.MentionedNPCs)
	}
	if !baselineEnhancedWorldbooksOK(req) {
		t.Fatalf("BookWorldbooks = %+v", req.BookWorldbooks)
	}
	if !baselineEnhancedSkillsOK(req) {
		t.Fatalf("skills = %v corpus = %v style = %+v", req.GlobalSkills, req.CorpusReferences, req.StyleSkill)
	}
	in.AIFlavorRules[0] = "mutated"
	in.ForbiddenWords[0] = "mutated"
	if !baselineEnhancedSlicesIndependentOK(req) {
		t.Fatalf("request slices alias input slices")
	}

	fallback := BuildRemoteEnhancedRequest("p", enhance.Input{
		Mode: enhance.Mode("unknown"), WritingModel: " fallback ", AIFlavorRules: nil,
	}, "  ", " r ")
	if !baselineEnhancedFallbackOK(fallback) {
		t.Fatalf("fallback request = %+v", fallback)
	}
}

func baselineEnhancedRequestCoreOK(req pccore.EnhancedJobRequest) bool {
	return req.ProjectID == "p1" && req.UserPrompt == "up" && req.RecentContext == "rc" &&
		req.GlobalPersona == "gp" && req.Relationships == "rel" && req.CurrentState == "cs" &&
		req.MaxOutputTokens == 123
}

func baselineEnhancedRequestModelsOK(req pccore.EnhancedJobRequest) bool {
	return req.AIReviewEnabled && req.PlotSummary == "ps" && req.ImitationTemplate == "st" &&
		req.WritingModel == "w" && req.ReviewModel == "r" &&
		req.Mode == string(enhance.ModeCreative) && req.MentionText == "@x"
}

func baselineEnhancedRulesOK(req pccore.EnhancedJobRequest) bool {
	return reflect.DeepEqual(req.AIFlavorRules, []string{"r1"}) && reflect.DeepEqual(req.ForbiddenWords, []string{"w1"})
}

func baselineEnhancedWorldbooksOK(req pccore.EnhancedJobRequest) bool {
	return len(req.BookWorldbooks) == 1 && req.BookWorldbooks[0].Title == "世界观" && req.BookWorldbooks[0].Content == "ws"
}

func baselineEnhancedSkillsOK(req pccore.EnhancedJobRequest) bool {
	return reflect.DeepEqual(req.GlobalSkills, [][]string{{"gs"}}) &&
		reflect.DeepEqual(req.CorpusReferences, [][]string{{"cn"}}) &&
		req.StyleSkill != nil && req.StyleSkill.SkillPrompt == "ss"
}

func baselineEnhancedSlicesIndependentOK(req pccore.EnhancedJobRequest) bool {
	return req.AIFlavorRules[0] == "r1" && req.ForbiddenWords[0] == "w1"
}

func baselineEnhancedFallbackOK(req pccore.EnhancedJobRequest) bool {
	return req.WritingModel == "fallback" && req.ReviewModel == "r" && req.Mode == string(enhance.ModeFaithful)
}

func checkConvertEnhancedSteps(t *testing.T) {
	if got := convertEnhancedSteps(nil); got != nil {
		t.Fatalf("convertEnhancedSteps(nil) = %+v", got)
	}
	got := convertEnhancedSteps([]pccore.EnhancedStep{
		{ID: "draft", Label: "L", Status: "done"},
		{ID: "plan", Label: "P", Status: "RUNNING"},
		{ID: "vote", Label: "V", Status: "skipped"},
		{ID: "x", Label: "X", Status: "other"},
	})
	want := []enhance.Step{
		{ID: "draft", Label: "L", Status: enhance.StepDone},
		{ID: "plan", Label: "P", Status: enhance.StepRunning},
		{ID: "vote", Label: "V", Status: enhance.StepSkipped},
		{ID: "x", Label: "X", Status: enhance.StepPending},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("convertEnhancedSteps = %+v, want %+v", got, want)
	}
}
