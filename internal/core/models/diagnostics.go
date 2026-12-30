package models

// DiagnosticReportFormat is the schema identifier for exported task diagnostics.
const DiagnosticReportFormat = "frthink-task-diagnostics-v1"

// DiagnosticEvent records one structured runtime event for LLM generation,
// world refresh, distillation, or body sync, mirroring Android v0.8.227.
type DiagnosticEvent struct {
	Timestamp          int64  `json:"timestamp"`
	TaskRef            string `json:"taskRef"`
	Operation          string `json:"operation"`
	Stage              string `json:"stage"`
	Result             string `json:"result"`
	Failure            string `json:"failure,omitempty"`
	HTTPStatus         int    `json:"httpStatus,omitempty"`
	Completed          int    `json:"completed,omitempty"`
	Total              int    `json:"total,omitempty"`
	ElapsedMs          int64  `json:"elapsedMs"`
	Streaming          bool   `json:"streaming"`
	CompatibilityRetry bool   `json:"compatibilityRetry,omitempty"`
	OutputBudget       int    `json:"outputBudget,omitempty"`
	InputTokens        int    `json:"inputTokens,omitempty"`
	OutputTokens       int    `json:"outputTokens,omitempty"`
	ResponseChunks     int    `json:"responseChunks,omitempty"`
	VisibleChunks      int    `json:"visibleChunks,omitempty"`
	ReasoningChunks    int    `json:"reasoningChunks,omitempty"`
	UnrecognizedChunks int    `json:"unrecognizedChunks,omitempty"`
	Finish             string `json:"finish,omitempty"`
	RetryCount         int    `json:"retryCount,omitempty"`
	QueueMs            int64  `json:"queueMs,omitempty"`
	TaskState          string `json:"taskState,omitempty"`
	FailureCategory    string `json:"failureCategory,omitempty"`
	Capabilities       string `json:"capabilities,omitempty"`
	GatewayFailure     string `json:"gatewayFailure,omitempty"`
	TransportDetail    string `json:"transportDetail,omitempty"`
	RequestBytes       int    `json:"requestBytes,omitempty"`
	WritingBudget      string `json:"writingBudget,omitempty"`
}

// DiagnosticReport is the JSON payload exported as Frthink-Diagnostics-<stamp>.json.
type DiagnosticReport struct {
	Format      string            `json:"format"`
	AppVersion  string            `json:"appVersion"`
	Platform    string            `json:"platform"`
	GeneratedAt int64             `json:"generatedAt"`
	Events      []DiagnosticEvent `json:"events"`
}
