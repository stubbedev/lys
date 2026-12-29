package widgets

import (
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/ui/widget"
)

// DiffWords are the words of a widget.DiffView in the desktop's language.
func DiffWords() widget.DiffWords {
	return widget.DiffWords{
		Unchanged: func(n int) string { return shelllocale.T("diff-unchanged", i18n.Int("count", int64(n))) },
		Lines: func(first, last int) string {
			if first == last {
				return shelllocale.T("diff-line", i18n.Int("line", int64(first)))
			}
			return shelllocale.T("diff-lines", i18n.Int("first", int64(first)), i18n.Int("last", int64(last)))
		},
		Counts: ChangedLines,
	}
}

// ChangedLines are how many lines came and how many went, in signs.
func ChangedLines(added, removed int) (plus, minus string) {
	l := shelllocale.Desktop()
	return "+" + l.Integer(int64(added)), "−" + l.Integer(int64(removed))
}
