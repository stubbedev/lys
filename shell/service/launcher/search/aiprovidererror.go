package search

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// aiProviderSaidMax bounds what is shown of a provider's error.
const aiProviderSaidMax = 512

var (
	errAIAnswerTooLong = errors.New("the answer reached the length the provider allows")
	errAIDeclined      = errors.New("the provider declined to answer")
)

// aiEndings are the reasons a provider gives for ending an answer that is not
// whole.
var aiEndings = map[string]error{
	"max_tokens":                    errAIAnswerTooLong,
	"model_context_window_exceeded": errAIAnswerTooLong,
	"length":                        errAIAnswerTooLong,
	"refusal":                       errAIDeclined,
	"content_filter":                errAIDeclined,
}

// aiProviderError is an error a provider answered with.
type aiProviderError struct {
	// status is the answer's HTTP status, 0 for an error in the stream of one
	// that began well.
	status int
	// said is the message in the error, "" for an answer without one.
	said string
	// body is the whole of the answer, for the log.
	body string
}

func (e *aiProviderError) Error() string {
	switch {
	case e.status == 0:
		return e.said
	case e.body == "":
		return fmt.Sprintf("%d: %s", e.status, http.StatusText(e.status))
	}
	return fmt.Sprintf("%d: %s", e.status, e.body)
}

// refusedWith is the error of an answer of status with body.
func refusedWith(status int, body []byte) *aiProviderError {
	return &aiProviderError{status: status, said: saidIn(body), body: strings.TrimSpace(string(body))}
}

// saidIn is the message of the error in body, which the providers write as
// {"error":{"message":"…"}} or {"error":"…"}.
func saidIn(body []byte) string {
	var answer struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &answer) != nil {
		return ""
	}
	var said string
	if json.Unmarshal(answer.Error, &said) == nil {
		return said
	}
	var detail struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(answer.Error, &detail) != nil {
		return ""
	}
	return detail.Message
}

// shown is what a chat says of e.
func (e *aiProviderError) shown() string {
	var why []string
	if e.status == http.StatusUnauthorized {
		why = append(why, shelllocale.T("launcher-ai-key-refused"))
	}
	if said := strings.Join(strings.Fields(e.said), " "); said != "" {
		why = append(why, boundedText(said, aiProviderSaidMax))
	}
	if len(why) == 0 {
		return shelllocale.T("launcher-ai-request-failed")
	}
	return aiFailedBecause(strings.Join(why, ": "))
}
