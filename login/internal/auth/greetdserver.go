package auth

import (
	"fmt"
	"io"

	"github.com/stubbedev/lys/login/internal/fprint"
)

// GreetdRequest is one request a greeter sends over the greetd
// protocol, as the server side reads it.
type GreetdRequest struct {
	Type     string   `json:"type"`
	Username string   `json:"username"`
	Response *string  `json:"response"`
	Cmd      []string `json:"cmd"`
	Env      []string `json:"env"`
}

// The request types.
const (
	GreetdCreateSession = "create_session"
	GreetdPostResponse  = "post_auth_message_response"
	GreetdStartSession  = "start_session"
	GreetdCancelSession = "cancel_session"
)

// ReadGreetdRequest reads one request from a greeter; an unknown type
// is an error.
func ReadGreetdRequest(r io.Reader) (GreetdRequest, error) {
	var req GreetdRequest
	if err := readGreetdFrame(r, &req); err != nil {
		return GreetdRequest{}, err
	}
	switch req.Type {
	case GreetdCreateSession, GreetdPostResponse, GreetdStartSession, GreetdCancelSession:
		return req, nil
	}
	return GreetdRequest{}, fmt.Errorf("greetd: unknown request type %q", req.Type)
}

// WriteGreetdSuccess answers a request with success.
func WriteGreetdSuccess(w io.Writer) error {
	return writeGreetdFrame(w, greetdSuccess{Type: "success"})
}

// WriteGreetdAuthFailure answers with the error of a failed
// authentication.
func WriteGreetdAuthFailure(w io.Writer, description string) error {
	return writeGreetdError(w, greetdAuthError, description)
}

// WriteGreetdError answers with an error other than a failed
// authentication.
func WriteGreetdError(w io.Writer, description string) error {
	return writeGreetdError(w, greetdOtherError, description)
}

func writeGreetdError(w io.Writer, errorType, description string) error {
	return writeGreetdFrame(w, greetdError{Type: "error", ErrorType: errorType, Description: description})
}

// WriteGreetdPrompt sends a PAM prompt for the greeter to show and
// answer.
func WriteGreetdPrompt(w io.Writer, p Prompt) error {
	if int(p.Kind) >= len(greetdAuthMessageTypes) {
		return fmt.Errorf("greetd: no auth_message_type for prompt kind %d", p.Kind)
	}
	return writeGreetdFrame(w, greetdAuthMessage{Type: "auth_message", AuthMessageType: greetdAuthMessageTypes[p.Kind], AuthMessage: p.Text})
}

func WriteGreetdFingerprint(w io.Writer, r fprint.Result) error {
	if err := checkFingerprintStatus(r); err != nil {
		return err
	}
	return writeGreetdFrame(w, greetdFingerprintStatus{Type: greetdFingerprint, Fingerprint: r})
}

// The responses, each with exactly its variant's fields.
type (
	greetdSuccess struct {
		Type string `json:"type"`
	}
	greetdError struct {
		Type        string `json:"type"`
		ErrorType   string `json:"error_type"`
		Description string `json:"description"`
	}
	greetdAuthMessage struct {
		Type            string `json:"type"`
		AuthMessageType string `json:"auth_message_type"`
		AuthMessage     string `json:"auth_message"`
	}
	greetdFingerprintStatus struct {
		Type        string        `json:"type"`
		Fingerprint fprint.Result `json:"fingerprint"`
	}
)
