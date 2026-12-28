package model

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/desktop/config"
)

func failing(t *testing.T, wire string, status int, headers map[string]string, body string) error {
	t.Helper()
	w := wires[wire]
	h := provider(t, w.cfg, w.model, func(*http.Request) (*http.Response, error) {
		resp := says(status, body)
		for k, v := range headers {
			resp.Header.Set(k, v)
		}
		return resp, nil
	})
	_, err := h.Stream(t.Context(), Request{}, Discard{})
	if err == nil {
		t.Fatalf("%d %q is no error", status, body)
	}
	return err
}

func TestWhatIsRetried(t *testing.T) {
	type headers = map[string]string
	for name, tc := range map[string]struct {
		err   error
		again bool
		after time.Duration
	}{
		"overloaded":                    {failing(t, "anthropic", 529, nil, `{"error":{"type":"overloaded_error","message":"Overloaded"}}`), true, 0},
		"a wait in seconds":             {failing(t, "anthropic", 429, headers{"Retry-After": "7"}, ``), true, 7 * time.Second},
		"a wait in milliseconds":        {failing(t, "responses", 429, headers{"Retry-After": "7", "retry-after-ms": "1500"}, ``), true, 1500 * time.Millisecond},
		"a wait past a minute":          {failing(t, "responses", 503, headers{"Retry-After": "3600"}, ``), true, 0},
		"told not to":                   {failing(t, "anthropic", 500, headers{"x-should-retry": "false"}, ``), false, 0},
		"told to":                       {failing(t, "anthropic", 400, headers{"x-should-retry": "true"}, ``), true, 0},
		"a bad request":                 {failing(t, "chat", 400, nil, `{"error":"no such field"}`), false, 0},
		"no credit":                     {failing(t, "responses", 429, nil, `{"error":{"code":"insufficient_quota","type":"insufficient_quota","message":"Pay"}}`), false, 0},
		"a spending limit":              {failing(t, "anthropic", 429, nil, `{"error":{"type":"rate_limit_error","details":{"error_code":"enforced_spend_limit_reached"}}}`), false, 0},
		"overloaded in the stream":      {failing(t, "anthropic", 200, nil, `data: {"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`), true, 0},
		"a bad request in the stream":   {failing(t, "anthropic", 200, nil, `data: {"type":"error","error":{"type":"invalid_request_error","message":"No"}}`), false, 0},
		"a gateway's error":             {failing(t, "chat", 200, nil, `data: {"error":{"code":502,"message":"upstream"}}`), true, 0},
		"a gateway's refusal":           {failing(t, "chat", 200, nil, `data: {"error":{"code":403,"message":"moderated"}}`), false, 0},
		"an answer that failed":         {failing(t, "responses", 200, nil, `data: {"type":"response.failed","response":{"error":{"code":"server_error","message":"Oops"}}}`), true, 0},
		"an error event":                {failing(t, "responses", 200, nil, `data: {"type":"error","code":"rate_limit_exceeded","message":"Slow down"}`), true, 0},
		"calls that broke their schema": {failing(t, "anthropic", 200, nil, "data: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"schema_enforcement_failed\"}}\n\ndata: {\"type\":\"message_stop\"}"), true, 0},
		"a local server out of memory":  {failing(t, "ollama", 200, nil, `{"error":"out of memory"}`), false, 0},
		"silence":                       {fmt.Errorf("ask: %w", context.DeadlineExceeded), true, 0},
		"a reset":                       {&url.Error{Op: "Post", Err: &net.OpError{Op: "read", Err: syscall.ECONNRESET}}, true, 0},
		"a body cut short":              {io.ErrUnexpectedEOF, true, 0},
		"a stream HTTP/2 closed":        {errors.New("http2: server sent GOAWAY and closed the connection"), true, 0},
		"taken back":                    {&url.Error{Op: "Post", Err: context.Canceled}, false, 0},
		"no key":                        {ErrKeyMissing, false, 0},
		"what is no JSON":               {failing(t, "ollama", 200, nil, "<html>"), false, 0},
	} {
		if after, again := Retryable(tc.err); again != tc.again || after != tc.after {
			t.Errorf("%s (%v): retried %v after %v, want %v after %v", name, tc.err, again, after, tc.again, tc.after)
		}
	}
}

func TestARequestTooLargeIsToldApart(t *testing.T) {
	for body, want := range map[string]bool{
		`{"error":{"type":"invalid_request_error","message":"prompt is too long: 210000 tokens > 200000 maximum"}}`:     true,
		`{"error":{"code":"context_length_exceeded","message":"Your input exceeds the context window of this model."}}`: true,
		`{"error":{"message":"This model's maximum context length is 8192 tokens. Please reduce the length."}}`:         true,
		`{"error":"the request exceeds the available context size, try increasing it"}`:                                 true,
		`{"error":{"message":"Input token count (99) exceeds the maximum"}}`:                                            true,
		`<html>maximum context length</html>`:                                                                            true,
		`{"error":{"message":"messages.1.content: field required"}}`:                                                     false,
		`{"error":{"message":"max_tokens: 64000 > 32000, which is the maximum allowed number of output tokens for it"}}`: false,
	} {
		if err := failing(t, "chat", 400, nil, body); TooLarge(err) != want {
			t.Errorf("%s: too large %v, want %v", body, !want, want)
		}
	}
	if !TooLarge(failing(t, "anthropic", 413, nil, ``)) || TooLarge(failing(t, "anthropic", 429, nil, `{"error":{"message":"too many tokens per minute"}}`)) || TooLarge(ErrTruncated) {
		t.Error("the status is not heeded")
	}
}

func TestAnErrorSaysWhoRefusedAndWhy(t *testing.T) {
	for want, err := range map[string]error{
		`anthropic: 401: {"error":{"message":"bad key"}}`: failing(t, "anthropic", 401, nil, `{"error":{"message":"bad key"}}`),
		"ollama: 404: Not Found":                          failing(t, "ollama", 404, nil, ""),
		"ollama: no such model":                           failing(t, "ollama", 200, nil, `{"error":"no such model"}`),
	} {
		if err.Error() != want {
			t.Errorf("says %q, want %q", err, want)
		}
	}
}

func TestRetryWaitsLongerEachTimeAndGivesUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var waits []time.Duration
		tries := 0
		err := Retry(t.Context(), 3, func() error { tries++; return ErrTruncated }, func(r agentsapi.Retry) {
			if r.Attempt != tries || r.Most != 3 || r.Reason != ErrTruncated.Error() {
				t.Errorf("told %+v after %d tries", r, tries)
			}
			waits = append(waits, time.Until(r.At))
		})
		if !errors.Is(err, ErrTruncated) || tries != 4 || time.Since(start) != 35*time.Second {
			t.Errorf("%d tries in %v ended with %v", tries, time.Since(start), err)
		}
		if len(waits) != 3 || waits[0] != 5*time.Second || waits[1] != 10*time.Second || waits[2] != 20*time.Second {
			t.Errorf("waits %v", waits)
		}
	})
}

func TestRetryStopsForSuccessForWhatStaysAndForCancel(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		told := 0
		tell := func(agentsapi.Retry) { told++ }
		tries := 0
		if err := Retry(t.Context(), 3, func() error {
			if tries++; tries < 2 {
				return ErrTruncated
			}
			return nil
		}, tell); err != nil || tries != 2 || told != 1 {
			t.Errorf("%d tries, told %d times: %v", tries, told, err)
		}
		if err := Retry(t.Context(), 3, func() error { return ErrKeyMissing }, tell); !errors.Is(err, ErrKeyMissing) || told != 1 {
			t.Errorf("what stays was tried again: %v", err)
		}
		ctx, stop := context.WithCancel(t.Context())
		start := time.Now()
		if err := Retry(ctx, 3, func() error { return ErrTruncated }, func(agentsapi.Retry) { time.AfterFunc(time.Second, stop) }); !errors.Is(err, context.Canceled) || time.Since(start) != time.Second {
			t.Errorf("a cancelled wait ended after %v with %v", time.Since(start), err)
		}
	})
}

// slowServer answers with lines, each after pause.
type slowServer struct {
	pause time.Duration
	lines []string
}

func (s slowServer) RoundTrip(req *http.Request) (*http.Response, error) {
	r, w := io.Pipe()
	go func() {
		for _, line := range s.lines {
			select {
			case <-req.Context().Done():
				w.CloseWithError(req.Context().Err())
				return
			case <-time.After(s.pause):
				_, _ = io.WriteString(w, line)
			}
		}
		_ = w.Close()
	}()
	return &http.Response{StatusCode: http.StatusOK, Body: r}, nil
}

func TestOnlySilenceTimesARequestOut(t *testing.T) {
	words := append(strings.SplitAfter(strings.Repeat("{\"message\":{\"content\":\"a\"}}\n", 10), "\n")[:10], "{\"done\":true}\n")
	for name, c := range map[string]struct {
		pause time.Duration
		want  error
	}{
		"an answer longer than the timeout": {40 * time.Second, nil},
		"a silent provider":                 {61 * time.Second, context.DeadlineExceeded},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h, err := New(config.LauncherAIProvider{Type: config.ProviderOllama}, "m", Options{Transport: slowServer{pause: c.pause, lines: words}})
				if err != nil {
					t.Fatal(err)
				}
				got, err := h.Stream(t.Context(), Request{}, Discard{})
				if !errors.Is(err, c.want) || c.want == nil && (agentsapi.Message{Parts: got.Parts}).Text() != strings.Repeat("a", 10) {
					t.Errorf("answers %+v, %v; want the error %v", got.Parts, err, c.want)
				}
			})
		})
	}
}
