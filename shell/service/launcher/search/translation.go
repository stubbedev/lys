package search

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/translate"
)

// Translator translates text into a language through the configured
// server (*translate.Client).
type Translator interface {
	Translate(ctx context.Context, text string, target translate.Language) (translate.Translation, error)
}

// translateWord leads a translation query: `tr de hello`.
const translateWord = "tr "

// TranslateAnswer answers `tr de hello` with a row that translates the
// text into German on Enter: nothing is sent while it is typed. Any
// other query costs a few comparisons.
type TranslateAnswer struct{ t Translator }

// NewTranslateAnswer translates through t.
func NewTranslateAnswer(t Translator) *TranslateAnswer { return &TranslateAnswer{t: t} }

// Spec implements Provider.
func (*TranslateAnswer) Spec() Spec { return Spec{Section: SectionAnswer} }

func (*TranslateAnswer) prefixes() []string { return []string{"tr"} }

// translateAsk is a translation row's data: the text and the language
// it goes into.
type translateAsk struct {
	text   string
	target translate.Language
}

// Answer implements Answerer.
func (*TranslateAnswer) Answer(query string) []Entry {
	arg, ok := typedArg(query, translateWord)
	if !ok {
		return nil
	}
	code, text, ok := strings.Cut(arg, " ")
	text = strings.TrimSpace(text)
	if !ok || text == "" {
		return nil
	}
	target, ok := translate.ParseLanguage(code)
	if !ok {
		return nil
	}
	return []Entry{{
		ID: "translate", Title: shelllocale.T("launcher-translate-into", i18n.Str("language", string(target))), Subtitle: text,
		Icon: iconWeb, Data: translateAsk{text: text, target: target},
	}}
}

// Actions implements Provider: Translate.
func (a *TranslateAnswer) Actions(e Entry) []Action {
	d, ok := e.Data.(translateAsk)
	if !ok {
		return nil
	}
	return []Action{translateAction(a.t, d.text, d.target)}
}

// translateAction sends text to t on Enter and shows what comes back.
func translateAction(t Translator, text string, target translate.Language) Action {
	title := shelllocale.T("launcher-translate")
	return Action{Title: title, Icon: symbolic.Globe, Run: func(ctx context.Context) Outcome {
		got, err := t.Translate(ctx, text, target)
		if err != nil {
			return failed(title, err)
		}
		subtitle := shelllocale.T("launcher-translated", i18n.Str("language", string(target)))
		if got.Detected != "" {
			subtitle = shelllocale.T("launcher-translated-from", i18n.Str("from", got.Detected), i18n.Str("language", string(target)))
		}
		return Push{Level: textLevel(title, []Entry{textAnswer("translation", subtitle, iconWeb, got.Text)})}
	}}
}
