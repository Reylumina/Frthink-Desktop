package llm

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
)

// FailureCategory matches the Android v0.8.405 failure taxonomy.
type FailureCategory string

// The fine-grained failure categories reported by ClassifyFault.
const (
	FailureSave         FailureCategory = "SAVE"
	FailureContextLimit FailureCategory = "CONTEXT_LIMIT"
	FailureTimeout      FailureCategory = "TIMEOUT"
	FailureIncomplete   FailureCategory = "INCOMPLETE"
	FailureNetwork      FailureCategory = "NETWORK"
	FailureAuth         FailureCategory = "AUTH"
	FailureRateLimit    FailureCategory = "RATE_LIMIT"
	FailureBadRequest   FailureCategory = "BAD_REQUEST"
	FailureProvider     FailureCategory = "PROVIDER"
	FailureUnknown      FailureCategory = "UNKNOWN"
)

// RequestFault describes a classified LLM request failure with a concise
// Chinese summary and the unwrapped transport cause chain.
type RequestFault struct {
	Category        FailureCategory
	Summary         string
	Detail          string
	TransportDetail string
	HTTPStatus      int
	Retryable       bool
}

// FormatCauseChain walks errors.Unwrap, deduplicates consecutive identical
// messages, and joins the remaining entries with " → ".
func FormatCauseChain(err error) string {
	var parts []string
	last := ""
	for cur := err; cur != nil; cur = errors.Unwrap(cur) {
		msg := strings.TrimSpace(cur.Error())
		if msg == "" || msg == last {
			continue
		}
		parts = append(parts, msg)
		last = msg
	}
	return strings.Join(parts, " → ")
}

// ClassifyFault maps err onto the Android v0.8.405 failure taxonomy using a
// deterministic precedence order.
func ClassifyFault(err error) RequestFault {
	if err == nil {
		return RequestFault{
			Category: FailureUnknown,
			Summary:  "模型请求失败",
		}
	}

	detail := err.Error()
	lower := strings.ToLower(detail)
	transport := FormatCauseChain(err)

	apiErr, hasAPIErr := errors.AsType[*Error](err)
	httpStatus := 0
	searchLower := lower
	if hasAPIErr {
		if apiErr.Kind == ErrHTTP {
			httpStatus = apiErr.Status
		}
		if apiErr.Body != "" {
			searchLower += " " + strings.ToLower(apiErr.Body)
		}
		if apiErr.Detail != "" {
			searchLower += " " + strings.ToLower(apiErr.Detail)
		}
	}

	fault := RequestFault{
		Detail:          detail,
		TransportDetail: transport,
		HTTPStatus:      httpStatus,
	}

	// 1. Cancellation.
	if isCancelledFault(err, apiErr, hasAPIErr, lower) {
		fault.Category = FailureIncomplete
		fault.Summary = "请求被取消"
		return fault
	}

	// 2. Context limit.
	if isContextLimitFault(httpStatus, searchLower) {
		fault.Category = FailureContextLimit
		fault.Summary = "输入超过模型上下文限制"
		return fault
	}

	// 3. Timeout.
	if isTimeoutFault(err, apiErr, hasAPIErr, lower) {
		fault.Category = FailureTimeout
		fault.Summary = "等待超时"
		fault.Retryable = true
		return fault
	}

	// 4. HTTP status on *Error (ErrHTTP).
	if hasAPIErr && apiErr.Kind == ErrHTTP {
		return classifyHTTPFault(fault, apiErr.Status)
	}

	// 5. Network, transport, and stream-specific errors.
	if classified, ok := classifyTransportFault(err, apiErr, hasAPIErr, lower, fault); ok {
		return classified
	}

	// 6. Fallback.
	fault.Category = FailureUnknown
	fault.Summary = "模型请求失败"
	return fault
}

func isCancelledFault(err error, apiErr *Error, hasAPIErr bool, lower string) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}
	if hasAPIErr && apiErr.Kind == ErrCancelled {
		return true
	}
	return strings.Contains(lower, "canceled") || strings.Contains(lower, "cancelled")
}

func isContextLimitFault(httpStatus int, searchLower string) bool {
	if httpStatus == http.StatusRequestEntityTooLarge {
		return true
	}
	for _, needle := range []string{
		"maximum context length",
		"context_length_exceeded",
		"context length exceeded",
		"context window",
		"too many tokens",
	} {
		if strings.Contains(searchLower, needle) {
			return true
		}
	}
	return false
}

func isTimeoutFault(err error, apiErr *Error, hasAPIErr bool, lower string) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	if hasAPIErr && apiErr.Kind == ErrTimeout {
		return true
	}
	if netErr, ok := errors.AsType[net.Error](err); ok && netErr.Timeout() {
		return true
	}
	if hasAPIErr && apiErr.Kind == ErrHTTP {
		return false
	}
	return strings.Contains(lower, "timeout") || strings.Contains(lower, "timed out")
}

func classifyHTTPFault(fault RequestFault, status int) RequestFault {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		fault.Category = FailureAuth
		fault.Summary = "鉴权失败"
	case status == http.StatusTooManyRequests:
		fault.Category = FailureRateLimit
		fault.Summary = "请求频率受限"
		fault.Retryable = true
	case status == http.StatusRequestTimeout || status == http.StatusTooEarly || status >= http.StatusInternalServerError:
		fault.Category = FailureProvider
		fault.Summary = "模型服务返回错误"
		fault.Retryable = true
	case status >= 400 && status < 500:
		fault.Category = FailureBadRequest
		fault.Summary = "请求参数被拒绝"
	default:
		fault.Category = FailureUnknown
		fault.Summary = "模型请求失败"
	}
	return fault
}

func classifyTransportFault(err error, apiErr *Error, hasAPIErr bool, lower string, fault RequestFault) (RequestFault, bool) {
	if _, ok := errors.AsType[*net.DNSError](err); ok {
		fault.Category = FailureNetwork
		fault.Summary = "DNS 解析失败"
		fault.Retryable = true
		return fault, true
	}
	if isTLSFault(err, lower) {
		fault.Category = FailureNetwork
		fault.Summary = "TLS 握手、证书或加密连接异常"
		return fault, true
	}
	if isUnexpectedEOFFault(err, lower) {
		fault.Category = FailureIncomplete
		fault.Summary = "响应提前结束"
		fault.Retryable = true
		return fault, true
	}
	if isConnResetFault(err, lower) {
		fault.Category = FailureNetwork
		fault.Summary = "连接被重置"
		fault.Retryable = true
		return fault, true
	}
	if isBrokenPipeFault(err, lower) {
		fault.Category = FailureNetwork
		fault.Summary = "写入时连接已关闭"
		fault.Retryable = true
		return fault, true
	}
	if isDialRefusedFault(err, lower) {
		fault.Category = FailureNetwork
		fault.Summary = "建立连接失败"
		fault.Retryable = true
		return fault, true
	}
	if hasAPIErr {
		switch apiErr.Kind {
		case ErrStream:
			fault.Category = FailureIncomplete
			fault.Summary = "模型服务返回错误事件"
			fault.Retryable = true
			return fault, true
		case ErrTruncated:
			fault.Category = FailureIncomplete
			fault.Summary = "输出触及上限被截断"
			return fault, true
		default:
		}
	}
	if _, ok := errors.AsType[net.Error](err); ok {
		fault.Category = FailureNetwork
		fault.Summary = "传输读写失败"
		fault.Retryable = true
		return fault, true
	}
	return RequestFault{}, false
}

func isTLSFault(err error, lower string) bool {
	if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
		return true
	}
	if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.UnknownAuthorityError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.HostnameError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.CertificateInvalidError](err); ok {
		return true
	}
	if _, ok := errors.AsType[x509.SystemRootsError](err); ok {
		return true
	}
	return strings.Contains(lower, "tls:") ||
		strings.Contains(lower, "certificate") ||
		strings.Contains(lower, "handshake")
}

func isUnexpectedEOFFault(err error, lower string) bool {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	return strings.Contains(lower, "unexpected end") || strings.Contains(lower, "unexpected eof")
}

func isConnResetFault(err error, lower string) bool {
	if errors.Is(err, syscall.ECONNRESET) {
		return true
	}
	if strings.Contains(lower, "connection reset") {
		return true
	}
	return strings.Contains(lower, "wsarecv") && strings.Contains(lower, "reset")
}

func isBrokenPipeFault(err error, lower string) bool {
	return errors.Is(err, syscall.EPIPE) || strings.Contains(lower, "broken pipe")
}

func isDialRefusedFault(err error, lower string) bool {
	if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "dial" {
		return true
	}
	return strings.Contains(lower, "connection refused")
}
