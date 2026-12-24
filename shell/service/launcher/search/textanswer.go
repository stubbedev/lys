package search

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// textResult is a row standing for a piece of text worked out from the
// query: Enter copies it, and it can be inserted or shown in Large Type.
type textResult struct{ text string }

// textAnswer is the row showing text under subtitle, the words naming
// what it is.
func textAnswer(id, subtitle string, icon launcher.Icon, text string) Entry {
	return Entry{ID: id, Title: text, Subtitle: subtitle, Icon: icon, LargeType: largeType(text), Data: textResult{text: text}}
}

// textActions are a textResult row's actions: Copy, then Insert into
// the window the panel leaves focused; none for any other row.
func textActions(e Entry) []Action {
	d, ok := e.Data.(textResult)
	if !ok {
		return nil
	}
	return []Action{
		copyAction(shelllocale.T("launcher-action-copy"), d.text),
		{Title: shelllocale.T("launcher-action-type"), Icon: symbolic.Keyboard, Run: func(context.Context) Outcome { return Type{Text: d.text} }},
	}
}

// textRows is a level's rows, each a textResult: Copy, then Insert.
type textRows struct{ entries []Entry }

// textLevel is a level titled title listing entries, each a textResult.
func textLevel(title string, entries []Entry) *Level {
	return &Level{Title: title, Placeholder: shelllocale.T("launcher-placeholder-filter"), Providers: []Provider{&textRows{entries: entries}}}
}

func (*textRows) Spec() Spec { return Spec{Section: SectionNone} }

func (*textRows) Immediate() {}

func (p *textRows) Load(_ context.Context, publish func([]Entry)) { publish(p.entries) }

func (*textRows) Actions(e Entry) []Action { return textActions(e) }
