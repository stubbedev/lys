package search

import (
	"errors"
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

// refusalShown is what a chat says of e.
func refusalShown(e *model.Error) string {
	var why []string
	if e.Status == http.StatusUnauthorized {
		why = append(why, shelllocale.T("launcher-ai-key-refused"))
	}
	if said := strings.Join(strings.Fields(e.Said), " "); said != "" {
		why = append(why, boundedText(said, aiProviderSaidMax))
	}
	if len(why) == 0 {
		return shelllocale.T("launcher-ai-request-failed")
	}
	return aiFailedBecause(strings.Join(why, ": "))
}
