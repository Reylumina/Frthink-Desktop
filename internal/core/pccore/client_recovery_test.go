package pccore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type stubRoundTripper func(*http.Request) (*http.Response, error)

func (f stubRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func stubJSONResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func TestClientDoJSONRetriesReadErrorOnce(t *testing.T) {
	attempts := 0
	client := &Client{baseURL: "http://core", http: &http.Client{Transport: stubRoundTripper(func(*http.Request) (*http.Response, error) {
		attempts++
		if attempts == 1 {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(errReader{err: errors.New("connection reset")}),
			}, nil
		}
		return stubJSONResponse(http.StatusOK, `{"id":"job-1"}`), nil
	})}}
	var out struct {
		ID string `json:"id"`
	}
	status, err := client.doJSON(t.Context(), http.MethodGet, "/x", nil, &out, true, nil)
	if err != nil || status != http.StatusOK || out.ID != "job-1" || attempts != 2 {
		t.Fatalf("doJSON = status %d, out %+v, err %v, attempts %d", status, out, err, attempts)
	}
}

func TestClientDoJSONReadErrorKeepsStatus(t *testing.T) {
	attempts := 0
	client := &Client{baseURL: "http://core", http: &http.Client{Transport: stubRoundTripper(func(*http.Request) (*http.Response, error) {
		attempts++
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(errReader{err: errors.New("connection reset")}),
		}, nil
	})}}
	status, err := client.doJSON(t.Context(), http.MethodGet, "/x", nil, nil, false, nil)
	if err == nil || status != http.StatusOK || attempts != 1 {
		t.Fatalf("doJSON = status %d, err %v, attempts %d", status, err, attempts)
	}
}

func TestClientDoJSONClassifiesHTTPErrorWithoutRetry(t *testing.T) {
	attempts := 0
	client := &Client{baseURL: "http://core", http: &http.Client{Transport: stubRoundTripper(func(*http.Request) (*http.Response, error) {
		attempts++
		return stubJSONResponse(http.StatusTeapot, ""), nil
	})}}
	status, err := client.doJSON(t.Context(), http.MethodGet, "/x", nil, nil, true, func(int) string {
		return "classified teapot"
	})
	if err == nil || err.Error() != "classified teapot" || status != http.StatusTeapot || attempts != 1 {
		t.Fatalf("doJSON = status %d, err %v, attempts %d", status, err, attempts)
	}
}

func TestClientPollLocalCompletionRecovers(t *testing.T) {
	attempts := 0
	client := &Client{baseURL: "http://core", http: &http.Client{Transport: stubRoundTripper(func(*http.Request) (*http.Response, error) {
		attempts++
		if attempts <= 3 {
			return stubJSONResponse(http.StatusNotFound, ""), nil
		}
		return stubJSONResponse(http.StatusOK, `{"status":"completed","response":{"choices":[{"message":{"content":"done"}}]}}`), nil
	})}}
	resends := 0
	text, err := client.PollLocalCompletion(t.Context(), "attempt-1", PollPolicy{
		InitialPollDelay:       time.Millisecond,
		MaxPollDelay:           2 * time.Millisecond,
		MaxConsecutiveNotFound: 3,
		MaxResendCount:         1,
	}, func(context.Context) error {
		resends++
		return nil
	})
	if err != nil || text != "done" || resends != 1 || attempts != 4 {
		t.Fatalf("PollLocalCompletion = %q, err %v, resends %d, attempts %d", text, err, resends, attempts)
	}
}
