package search

import (
	"context"

	"github.com/stubbedev/lys/desktop/i18n"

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
		copyAction(i18n.T("launcher-action-copy"), d.text),
		{Title: i18n.T("launcher-action-type"), Icon: "ld-keyboard-symbolic", Run: func(context.Context) Outcome { return Type{Text: d.text} }},
	}
}
