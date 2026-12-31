package model

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/lib/retryafter"
)

var (
	// ErrTruncated is a stream that ended before its answer did.
	ErrTruncated = errors.New("the provider's answer broke off")
	// ErrKeyMissing is a provider whose API key cannot be read.
	ErrKeyMissing = errors.New("the AI provider's API key is unavailable")
)

// Error is an error a provider answered with.
type Error struct {
	// Provider is the kind of provider.
	Provider string
	// Status is the answer's HTTP status, 0 for an error in the stream of
	// one that began well.
	Status int
	// Kind is the provider's own name for the error, "" for none.
	Kind string
	// Said is the message in the error, "" for an answer without one.
	Said string
	// Body is the whole of the answer. It can quote the conversation, so a log
	// has the error as Loggable makes it.
	Body string
	// again is whether and when the provider wants to be asked again.
	again advice
}

// advice is what a provider said of asking again.
type advice struct {
	// should is nil when it said nothing.
	should *bool
	after  time.Duration
}

func (e *Error) Error() string {
	var why string
	switch {
	case e.Status == 0:
		why = e.Said
	case e.Body == "":
		why = fmt.Sprintf("%d: %s", e.Status, http.StatusText(e.Status))
	default:
		why = fmt.Sprintf("%d: %s", e.Status, e.Body)
	}
	return e.Provider + ": " + why
}

// said is the error in an answer or an event, which the providers write as
// {"error":{"message":"…"}} or {"error":"…"}.
type said struct {
	message, kind string
	// status is the HTTP status a gateway put in the event, 0 for none.
	status int
}

func (s *said) UnmarshalJSON(data []byte) error {
	if json.Unmarshal(data, &s.message) == nil {
		return nil
	}
	var detail struct {
		Message string          `json:"message"`
		Type    string          `json:"type"`
		Code    json.RawMessage `json:"code"`
		// Status is the name of the error where Google's code is a number.
		Status  json.RawMessage `json:"status"`
		Details struct {
			Code string `json:"error_code"`
		} `json:"details"`
	}
	if err := json.Unmarshal(data, &detail); err != nil {
		return err
	}
	s.message, s.kind = detail.Message, detail.Type
	var code string
	switch {
	case detail.Details.Code != "":
		s.kind = detail.Details.Code
	case json.Unmarshal(detail.Code, &code) == nil && code != "":
		s.kind = code
	default:
		_ = json.Unmarshal(detail.Code, &s.status)
		if s.kind == "" {
			_ = json.Unmarshal(detail.Status, &s.kind)
		}
	}
	return nil
}

func refusal(provider string, resp *http.Response, body []byte) *Error {
	e := &Error{Provider: provider, Status: resp.StatusCode, Body: strings.TrimSpace(string(body)), again: adviceIn(resp.Header)}
	var answer struct {
		Error said `json:"error"`
	}
	if json.Unmarshal(body, &answer) == nil {
		e.Said, e.Kind = answer.Error.message, answer.Error.kind
	}
	if e.Said == "" && e.Kind == "" {
		e.Said, e.Kind = bareError(resp.Header, body)
	}
	return e
}

// bareError is an error that is the whole answer, as AWS and Mistral write it.
// AWS names its kind in a header, after the "#" of a namespace and before a ":"
// and what follows it, if it has them.
func bareError(h http.Header, body []byte) (message, kind string) {
	var bare struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	}
	if json.Unmarshal(body, &bare) != nil {
		bare.Message, bare.Type = "", ""
	}
	named, _, _ := strings.Cut(h.Get("X-Amzn-Errortype"), ":")
	named = named[strings.LastIndexByte(named, '#')+1:]
	return bare.Message, cmp.Or(named, bare.Type)
}

// inStream is the error of an event in a stream; Stream says whose it is.
func (s said) inStream() *Error {
	e := &Error{Kind: s.kind, Said: s.message}
	if s.status > 0 && retryableStatus(s.status) {
		e.again.should = new(true)
	}
	return e
}

func adviceIn(h http.Header) advice {
	var a advice
	if should, err := strconv.ParseBool(h.Get("x-should-retry")); err == nil {
		a.should = &should
	}
	if ms, err := strconv.ParseInt(h.Get("retry-after-ms"), 10, 64); err == nil {
		a.after = time.Duration(ms) * time.Millisecond
	} else {
		a.after = retryafter.In(h)
	}
	if a.after < 0 || a.after > maxRetryAfter {
		a.after = 0
	}
	return a
}

func retryableStatus(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusConflict, http.StatusTooManyRequests:
		return true
	}
	return status >= 500
}

// spentKinds are errors that look like too many requests and stay until
// someone pays.
var spentKinds = []string{"enforced_spend_limit_reached", "insufficient_quota", "billing_error", "quota_exceeded", "payment_required"}

// passingKinds are what the errors in a stream that pass are named with.
var passingKinds = []string{
	"overloaded", "rate_limit", "api_error", "server_error", "timeout", "unavailable", schemaFailed,
	"too_many_requests", "deadline_exceeded", "malformed_", "unexpected_tool_call", "throttling", "serviceUnavailable", "internalServer", "modelStreamError",
}

// Retryable reports an error after which the same request may succeed, and
// how long the provider wants to be left alone, 0 for no word of it.
func Retryable(err error) (after time.Duration, ok bool) {
	if e, is := errors.AsType[*Error](err); is {
		switch {
		case slices.Contains(spentKinds, e.Kind):
			return 0, false
		case e.again.should != nil:
			return e.again.after, *e.again.should
		case e.Status > 0:
			return e.again.after, retryableStatus(e.Status)
		}
		return 0, slices.ContainsFunc(passingKinds, func(k string) bool { return strings.Contains(e.Kind, k) })
	}
	if errors.Is(err, context.Canceled) {
		return 0, false
	}
	if errors.Is(err, ErrTruncated) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) ||
		errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.EPIPE) {
		return 0, true
	}
	if _, is := errors.AsType[net.Error](err); is {
		return 0, true
	}
	return 0, strings.Contains(err.Error(), "http2:")
}

// tooLarge is how the providers and the servers people run say that a
// request holds more than the model takes.
var tooLarge = regexp.MustCompile(`(?i)prompt is too long|context[ _-]?(length|window|size|limit)|maximum context|too many (input )?tokens|input (is|length|token count).{0,40}(too long|exceed)|exceeds? the (model|available|limit).{0,40}(context|tokens)|request_too_large|reduce the length`)

// TooLarge reports a provider that refused a request for its size.
func TooLarge(err error) bool {
	e, ok := errors.AsType[*Error](err)
	if !ok {
		return false
	}
	switch e.Status {
	case http.StatusRequestEntityTooLarge:
		return true
	case 0, http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusInternalServerError:
		return tooLarge.MatchString(e.Kind) || tooLarge.MatchString(e.Said) || e.Said == "" && tooLarge.MatchString(e.Body)
	}
	return false
}

// Coded is err with the code that says what the user can do about it.
func Coded(err error) *agentsapi.Error {
	code := agentsapi.CodeInternal
	if refused, ok := errors.AsType[*Error](err); ok {
		if code = agentsapi.CodeModel; refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden {
			code = agentsapi.CodeSignIn
		}
	}
	switch _, again := Retryable(err); {
	case errors.Is(err, ErrKeyMissing):
		code = agentsapi.CodeSignIn
	case TooLarge(err):
		code = agentsapi.CodeTooLarge
	case again:
		code = agentsapi.CodeModel
	}
	if known, ok := errors.AsType[*agentsapi.Error](err); ok {
		code = known.Code
	}
	return agentsapi.Errorf(code, "%v", err)
}
