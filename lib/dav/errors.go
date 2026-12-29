package dav

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// What a server refuses a request for. A *StatusError is one of them by
// its status.
var (
	// ErrUnauthorized is a server that refuses the credentials, or that
	// wants some and got none.
	ErrUnauthorized = errors.New("the server refused the credentials")
	// ErrForbidden is a server that refuses the user what was asked.
	ErrForbidden = errors.New("the server does not allow it")
	// ErrNotFound is a resource the server does not have.
	ErrNotFound = errors.New("the server has no such resource")
	// ErrChanged is a resource that is not in the state a conditional
	// request asks for: another client changed it, or it exists already.
	ErrChanged = errors.New("the resource has changed on the server")
	// ErrSyncToken is a server that no longer knows the changes since a
	// sync token.
	ErrSyncToken = errors.New("the server no longer knows the sync token")
)

// ErrTooLarge is an answer longer than Limits allows.
var ErrTooLarge = errors.New("the server's answer is too large")

// StatusError is an HTTP status a request did not expect.
type StatusError struct {
	Method string
	URL    *url.URL
	Code   int
	// Condition is the precondition that failed, if the server names one.
	Condition xml.Name
	// Wait is how long the server asks to be left alone for, 0 when it
	// does not say.
	Wait time.Duration
	// Body is the beginning of what the server says about it.
	Body []byte
}

// Error implements error.
func (e *StatusError) Error() string {
	text := fmt.Sprintf("%s %s: the server answered %d %s", e.Method, e.URL.Redacted(), e.Code, http.StatusText(e.Code))
	if e.Condition.Local != "" {
		text += " (" + e.Condition.Local + ")"
	}
	return text
}

// RetryAfter is how long the server asks to be left alone for.
func (e *StatusError) RetryAfter() time.Duration { return e.Wait }

// Is tells which of the package's errors the status is.
func (e *StatusError) Is(target error) bool {
	if e.Condition == ConditionSyncToken {
		return target == ErrSyncToken
	}
	switch e.Code {
	case http.StatusUnauthorized:
		return target == ErrUnauthorized
	case http.StatusForbidden:
		return target == ErrForbidden
	case http.StatusNotFound, http.StatusGone:
		return target == ErrNotFound
	case http.StatusPreconditionFailed:
		return target == ErrChanged
	}
	return false
}

// OriginError is a server that sends the client on to another one, which
// the credentials are not given to: the user has to agree to sign in
// there first.
type OriginError struct {
	From, To *url.URL
}

// Error implements error.
func (e *OriginError) Error() string {
	return fmt.Sprintf("%s refers to %s, another server, which the credentials are not sent to", origin(e.From), origin(e.To))
}

// maxErrorBody bounds what is read of an answer that refuses a request.
const maxErrorBody = 64 << 10

// statusError is what resp refuses a request with. It reads and closes
// the body.
func statusError(resp *http.Response) error {
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	refused := Refusal(resp.Request.Method, resp.Request.URL, resp.StatusCode, resp.Header, body)
	if err != nil {
		return errors.Join(refused, err)
	}
	return refused
}

// Refusal is an answer of the status code, with a header and a body, that
// refuses the request method made of u.
func Refusal(method string, u *url.URL, code int, header http.Header, body []byte) *StatusError {
	e := &StatusError{Method: method, URL: u, Code: code, Wait: retryAfter(header), Body: body}
	if failed, err := Decode(bytes.NewReader(body), ElemError); err == nil {
		e.Condition = condition(failed)
	}
	return e
}

// retryAfter reads Retry-After, a date in it by the server's own clock.
func retryAfter(h http.Header) time.Duration {
	value := strings.TrimSpace(h.Get("Retry-After"))
	if seconds, err := strconv.ParseUint(value, 10, 31); err == nil {
		return time.Duration(seconds) * time.Second
	}
	until, err := http.ParseTime(value)
	if err != nil {
		return 0
	}
	now, err := http.ParseTime(h.Get("Date"))
	if err != nil {
		return 0
	}
	return max(0, until.Sub(now))
}
