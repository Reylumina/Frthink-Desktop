package llm

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"
)

type stubNetError struct {
	msg     string
	timeout bool
}

func (e stubNetError) Error() string   { return e.msg }
func (e stubNetError) Timeout() bool   { return e.timeout }
func (e stubNetError) Temporary() bool { return e.timeout }

func TestFormatCauseChain(t *testing.T) {
	if got := FormatCauseChain(nil); got != "" {
		t.Fatalf("FormatCauseChain(nil) = %q, want empty", got)
	}

	root := errors.New("connection reset by peer")
	dup := fmt.Errorf("%w", root)
	mid := fmt.Errorf("read tcp: %w", dup)
	top := fmt.Errorf("stream failed: %w", mid)

	got := FormatCauseChain(top)
	want := "stream failed: read tcp: connection reset by peer → read tcp: connection reset by peer → connection reset by peer"
	if got != want {
		t.Fatalf("FormatCauseChain() = %q, want %q", got, want)
	}

	if strings.Count(got, " → ") != 2 {
		t.Fatalf("expected consecutive duplicate message to be deduplicated, got %q", got)
	}
}

func TestClassifyFault(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantCat   FailureCategory
		wantSum   string
		wantRetry bool
		wantHTTP  int
	}{
		{
			name:    "nil error",
			err:     nil,
			wantCat: FailureUnknown,
			wantSum: "模型请求失败",
		},
		{
			name:    "context canceled",
			err:     context.Canceled,
			wantCat: FailureIncomplete,
			wantSum: "请求被取消",
		},
		{
			name:    "llm ErrCancelled",
			err:     &Error{Kind: ErrCancelled},
			wantCat: FailureIncomplete,
			wantSum: "请求被取消",
		},
		{
			name:    "canceled string",
			err:     errors.New("operation cancelled by peer"),
			wantCat: FailureIncomplete,
			wantSum: "请求被取消",
		},
		{
			name:     "http 413 context limit",
			err:      &Error{Kind: ErrHTTP, Status: 413, Body: "payload too large"},
			wantCat:  FailureContextLimit,
			wantSum:  "输入超过模型上下文限制",
			wantHTTP: 413,
		},
		{
			name:     "body context_length_exceeded beyond 300 runes",
			err:      &Error{Kind: ErrHTTP, Status: 400, Body: strings.Repeat("x", 320) + " context_length_exceeded"},
			wantCat:  FailureContextLimit,
			wantSum:  "输入超过模型上下文限制",
			wantHTTP: 400,
		},
		{
			name:    "too many tokens message",
			err:     errors.New("prompt has too many tokens for this model"),
			wantCat: FailureContextLimit,
			wantSum: "输入超过模型上下文限制",
		},
		{
			name:      "deadline exceeded",
			err:       context.DeadlineExceeded,
			wantCat:   FailureTimeout,
			wantSum:   "等待超时",
			wantRetry: true,
		},
		{
			name:      "llm ErrTimeout",
			err:       &Error{Kind: ErrTimeout},
			wantCat:   FailureTimeout,
			wantSum:   "等待超时",
			wantRetry: true,
		},
		{
			name:      "net.Error timeout",
			err:       stubNetError{msg: "i/o stall", timeout: true},
			wantCat:   FailureTimeout,
			wantSum:   "等待超时",
			wantRetry: true,
		},
		{
			name:      "timeout string",
			err:       errors.New("upstream timed out"),
			wantCat:   FailureTimeout,
			wantSum:   "等待超时",
			wantRetry: true,
		},
		{
			name:     "http 401 auth",
			err:      &Error{Kind: ErrHTTP, Status: 401, Body: "unauthorized"},
			wantCat:  FailureAuth,
			wantSum:  "鉴权失败",
			wantHTTP: 401,
		},
		{
			name:     "http 403 auth",
			err:      &Error{Kind: ErrHTTP, Status: 403, Body: "forbidden"},
			wantCat:  FailureAuth,
			wantSum:  "鉴权失败",
			wantHTTP: 403,
		},
		{
			name:      "http 429 rate limit",
			err:       &Error{Kind: ErrHTTP, Status: 429, Body: "slow down"},
			wantCat:   FailureRateLimit,
			wantSum:   "请求频率受限",
			wantRetry: true,
			wantHTTP:  429,
		},
		{
			name:      "http 408 provider",
			err:       &Error{Kind: ErrHTTP, Status: 408, Body: "request timeout"},
			wantCat:   FailureProvider,
			wantSum:   "模型服务返回错误",
			wantRetry: true,
			wantHTTP:  408,
		},
		{
			name:      "http 425 provider",
			err:       &Error{Kind: ErrHTTP, Status: 425, Body: "too early"},
			wantCat:   FailureProvider,
			wantSum:   "模型服务返回错误",
			wantRetry: true,
			wantHTTP:  425,
		},
		{
			name:      "http 500 provider",
			err:       &Error{Kind: ErrHTTP, Status: 500, Body: "internal error"},
			wantCat:   FailureProvider,
			wantSum:   "模型服务返回错误",
			wantRetry: true,
			wantHTTP:  500,
		},
		{
			name:     "http 400 bad request",
			err:      &Error{Kind: ErrHTTP, Status: 400, Body: "invalid field"},
			wantCat:  FailureBadRequest,
			wantSum:  "请求参数被拒绝",
			wantHTTP: 400,
		},
		{
			name:      "dns error",
			err:       &net.DNSError{Err: "no such host", Name: "api.example.com"},
			wantCat:   FailureNetwork,
			wantSum:   "DNS 解析失败",
			wantRetry: true,
		},
		{
			name:    "x509 unknown authority",
			err:     x509.UnknownAuthorityError{},
			wantCat: FailureNetwork,
			wantSum: "TLS 握手、证书或加密连接异常",
		},
		{
			name:    "tls record header error",
			err:     tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"},
			wantCat: FailureNetwork,
			wantSum: "TLS 握手、证书或加密连接异常",
		},
		{
			name:    "certificate message",
			err:     errors.New("tls: failed to verify certificate"),
			wantCat: FailureNetwork,
			wantSum: "TLS 握手、证书或加密连接异常",
		},
		{
			name:      "io.EOF",
			err:       io.EOF,
			wantCat:   FailureIncomplete,
			wantSum:   "响应提前结束",
			wantRetry: true,
		},
		{
			name:      "io.ErrUnexpectedEOF",
			err:       io.ErrUnexpectedEOF,
			wantCat:   FailureIncomplete,
			wantSum:   "响应提前结束",
			wantRetry: true,
		},
		{
			name:      "unexpected end message",
			err:       errors.New("unexpected end of JSON input"),
			wantCat:   FailureIncomplete,
			wantSum:   "响应提前结束",
			wantRetry: true,
		},
		{
			name:      "ECONNRESET",
			err:       syscall.ECONNRESET,
			wantCat:   FailureNetwork,
			wantSum:   "连接被重置",
			wantRetry: true,
		},
		{
			name:      "wsarecv reset",
			err:       errors.New("wsarecv: An existing connection was forcibly reset by the remote host"),
			wantCat:   FailureNetwork,
			wantSum:   "连接被重置",
			wantRetry: true,
		},
		{
			name:      "EPIPE",
			err:       syscall.EPIPE,
			wantCat:   FailureNetwork,
			wantSum:   "写入时连接已关闭",
			wantRetry: true,
		},
		{
			name:      "broken pipe message",
			err:       errors.New("write: broken pipe"),
			wantCat:   FailureNetwork,
			wantSum:   "写入时连接已关闭",
			wantRetry: true,
		},
		{
			name:      "net.OpError dial",
			err:       &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("unreachable")},
			wantCat:   FailureNetwork,
			wantSum:   "建立连接失败",
			wantRetry: true,
		},
		{
			name:      "connection refused message",
			err:       errors.New("dial tcp 127.0.0.1:8080: connection refused"),
			wantCat:   FailureNetwork,
			wantSum:   "建立连接失败",
			wantRetry: true,
		},
		{
			name:      "llm ErrStream",
			err:       &Error{Kind: ErrStream, Detail: "server error event"},
			wantCat:   FailureIncomplete,
			wantSum:   "模型服务返回错误事件",
			wantRetry: true,
		},
		{
			name:    "llm ErrTruncated",
			err:     &Error{Kind: ErrTruncated, Detail: "length"},
			wantCat: FailureIncomplete,
			wantSum: "输出触及上限被截断",
		},
		{
			name:      "other net.Error",
			err:       stubNetError{msg: "read failed", timeout: false},
			wantCat:   FailureNetwork,
			wantSum:   "传输读写失败",
			wantRetry: true,
		},
		{
			name:    "unknown fallback",
			err:     errors.New("something unexpected"),
			wantCat: FailureUnknown,
			wantSum: "模型请求失败",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ClassifyFault(tc.err)
			if got.Category != tc.wantCat {
				t.Fatalf("Category = %q, want %q (err=%v)", got.Category, tc.wantCat, tc.err)
			}
			if got.Summary != tc.wantSum {
				t.Fatalf("Summary = %q, want %q", got.Summary, tc.wantSum)
			}
			if got.Retryable != tc.wantRetry {
				t.Fatalf("Retryable = %v, want %v", got.Retryable, tc.wantRetry)
			}
			if got.HTTPStatus != tc.wantHTTP {
				t.Fatalf("HTTPStatus = %d, want %d", got.HTTPStatus, tc.wantHTTP)
			}
			if tc.err != nil && got.TransportDetail == "" {
				t.Fatalf("TransportDetail must be populated for non-nil error")
			}
		})
	}
}

func TestNormalizeErrorUnwrapAndClassifyFault(t *testing.T) {
	dnsErr := &net.DNSError{Err: "no such host", Name: "api.example.com"}
	wrapped := normalizeError(dnsErr)
	if wrapped == nil {
		t.Fatal("normalizeError returned nil")
	}
	if !errors.Is(wrapped, dnsErr) {
		t.Fatalf("errors.Is(wrapped, dnsErr) = false, want true")
	}
	fault := ClassifyFault(wrapped)
	if fault.Category != FailureNetwork {
		t.Fatalf("ClassifyFault category = %v, want %v (summary=%q)", fault.Category, FailureNetwork, fault.Summary)
	}
	if !strings.Contains(fault.Summary, "DNS 解析失败") {
		t.Fatalf("ClassifyFault summary = %q, want DNS 解析失败", fault.Summary)
	}
	if chain := FormatCauseChain(wrapped); !strings.Contains(chain, "no such host") {
		t.Fatalf("FormatCauseChain = %q, want underlying DNS error", chain)
	}
}

func TestReadCompletionBodyUnwrapAndClassifyFault(t *testing.T) {
	t.Run("unexpected EOF", func(t *testing.T) {
		_, err := readCompletionBody(iotest.ErrReader(io.ErrUnexpectedEOF))
		if err == nil {
			t.Fatal("expected error")
		}
		if !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("errors.Is(err, io.ErrUnexpectedEOF) = false; err=%v", err)
		}
		fault := ClassifyFault(err)
		if fault.Category != FailureIncomplete {
			t.Fatalf("Category = %q, want %q", fault.Category, FailureIncomplete)
		}
		if fault.Summary != "响应提前结束" {
			t.Fatalf("Summary = %q, want 响应提前结束", fault.Summary)
		}
	})

	t.Run("net.OpError", func(t *testing.T) {
		opErr := &net.OpError{Op: "read", Net: "tcp", Err: syscall.ECONNRESET}
		_, err := readCompletionBody(iotest.ErrReader(opErr))
		if err == nil {
			t.Fatal("expected error")
		}
		if !errors.Is(err, opErr) {
			t.Fatalf("errors.Is(err, opErr) = false; err=%v", err)
		}
		fault := ClassifyFault(err)
		if fault.Category != FailureNetwork {
			t.Fatalf("Category = %q, want %q", fault.Category, FailureNetwork)
		}
		if fault.Summary != "连接被重置" {
			t.Fatalf("Summary = %q, want 连接被重置", fault.Summary)
		}
	})
}
