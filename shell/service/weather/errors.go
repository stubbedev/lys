package weather

import (
	"errors"
	"fmt"
)

// ErrorKind is what the UI shows for a
// failed fetch, without implementation details.
type ErrorKind int

// Error kinds.
const (
	ErrOther ErrorKind = iota
	ErrAPIKeyMissing
	ErrKeyVariableUnset
	ErrKeyRefused
	ErrQuotaUsed
	ErrNetwork
	ErrRateLimited
)

// Error is one failed fetch.
type Error struct {
	Kind ErrorKind
	// Provider names the failing endpoint ("open-meteo").
	Provider string
	// Variable is the environment variable of ErrKeyVariableUnset.
	Variable string
	// Status is the HTTP status of a non-2xx reply, 0 otherwise.
	Status int
	msg    string
	cause  error
}

func (e *Error) Error() string {
	if e.cause != nil {
		return e.msg + ": " + e.cause.Error()
	}
	return e.msg
}

func (e *Error) Unwrap() error { return e.cause }

// Retryable reports whether a fetch is retried: transport failures, server
// errors, and rate limits are retried; parse and key errors
// are not, nor is a quota that is used up for days.
func (e *Error) Retryable() bool {
	switch e.Kind {
	case ErrNetwork, ErrRateLimited:
		return true
	case ErrOther:
		return e.Status >= 500
	}
	return false
}

func httpError(provider string, cause error) *Error {
	return &Error{Kind: ErrNetwork, Provider: provider, msg: "HTTP request to " + provider + " failed", cause: cause}
}

func statusError(provider string, status int) *Error {
	return &Error{Kind: ErrOther, Provider: provider, Status: status, msg: fmt.Sprintf("%s returned HTTP %d", provider, status)}
}

func parseError(provider, reason string) *Error {
	return &Error{Kind: ErrOther, Provider: provider, msg: "cannot parse " + provider + " response: " + reason}
}

func rateLimited(provider string) *Error {
	return &Error{Kind: ErrRateLimited, Provider: provider, msg: provider + " rate limit exceeded"}
}

func apiKeyMissing(provider string) *Error {
	return &Error{Kind: ErrAPIKeyMissing, Provider: provider, msg: provider + " requires an API key in config"}
}

func keyRefused(provider string, status int) *Error {
	return &Error{Kind: ErrKeyRefused, Provider: provider, Status: status, msg: fmt.Sprintf("%s refused the API key with HTTP %d", provider, status)}
}

func quotaUsed(provider string) *Error {
	return &Error{Kind: ErrQuotaUsed, Provider: provider, msg: "the API key has no calls left at " + provider}
}

func keyVariableUnset(provider, variable string) *Error {
	return &Error{Kind: ErrKeyVariableUnset, Provider: provider, Variable: variable, msg: "the environment variable of the " + provider + " API key is not set"}
}

// kindOf is the UI category of any error.
func kindOf(err error) ErrorKind {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Kind
	}
	return ErrOther
}
