package search

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/stubbedev/lys/agents/model"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
)

// aiProviderSaidMax bounds what is shown of a provider's error.
const aiProviderSaidMax = 512

var (
	errAIAnswerTooLong = errors.New("the answer reached the length the provider allows")
	errAIDeclined      = errors.New("the provider declined to answer")
)

// saidShown is what a provider said, on one line and not too long.
func saidShown(said string) string {
	return boundedText(strings.Join(strings.Fields(said), " "), aiProviderSaidMax)
}

// backendError is a chat backend that failed.
type backendError struct {
	what string
	// quoted is from what the backend wrote, which can be of the
	// conversation.
	quoted string
	// reported is a backend that said itself that it failed.
	reported bool
}

func (e *backendError) Error() string { return e.loggable().Error() + ": " + e.quoted }

func (e *backendError) Unwrap() error { return errAIBackendFailed }

func (e *backendError) loggable() error { return fmt.Errorf("%w: %s", errAIBackendFailed, e.what) }

// shown is what a chat says of e.
func (e *backendError) shown() string {
	text := aiRequestFailed("launcher-ai-backend-failed")
	if said := saidShown(e.quoted); e.reported && said != "" {
		text += ": " + said
	}
	return text
}

// loggableAI is err as a log may hold it, without what a provider or a
// backend wrote.
func loggableAI(err error) error {
	if failed, ok := errors.AsType[*backendError](err); ok {
		return failed.loggable()
	}
	return model.Loggable(err)
}

// failedTurn is the message of a turn that failed with err. The open chat
// shows what the provider said; a saved one names the error.
func failedTurn(err error) AIChatMessage {
	m := AIChatMessage{Role: "error", Content: aiErrorText(err)}
	if refused, ok := errors.AsType[*model.Error](err); ok && refused.Said != "" {
		m.private, m.Content = m.Content, refusalShown(&model.Error{Status: refused.Status, Said: loggableAI(refused).Error()})
	}
	if failed, ok := errors.AsType[*backendError](err); ok && failed.reported {
		m.private, m.Content = m.Content, (&backendError{}).shown()
	}
	return m
}

// refusalShown is what a chat says of e.
func refusalShown(e *model.Error) string {
	var why []string
	if e.Status == http.StatusUnauthorized {
		why = append(why, shelllocale.T("launcher-ai-key-refused"))
	}
	if said := saidShown(e.Said); said != "" {
		why = append(why, said)
	}
	if len(why) == 0 {
		return shelllocale.T("launcher-ai-request-failed")
	}
	return aiFailedBecause(strings.Join(why, ": "))
}
