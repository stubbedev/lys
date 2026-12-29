package widgets

import (
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/ui/widget"
)

var blockWords = map[widget.BlockWord]string{
	widget.BlockWordText:         "blocks-text",
	widget.BlockWordHeading1:     "blocks-heading1",
	widget.BlockWordHeading2:     "blocks-heading2",
	widget.BlockWordHeading3:     "blocks-heading3",
	widget.BlockWordBullets:      "blocks-bullets",
	widget.BlockWordNumbers:      "blocks-numbers",
	widget.BlockWordTasks:        "blocks-tasks",
	widget.BlockWordQuote:        "blocks-quote",
	widget.BlockWordCode:         "blocks-code",
	widget.BlockWordTable:        "blocks-table",
	widget.BlockWordRule:         "blocks-rule",
	widget.BlockWordBold:         "blocks-bold",
	widget.BlockWordItalic:       "blocks-italic",
	widget.BlockWordStrike:       "blocks-strike",
	widget.BlockWordMonospace:    "blocks-monospace",
	widget.BlockWordLink:         "blocks-link",
	widget.BlockWordFormat:       "blocks-format",
	widget.BlockWordTurnInto:     "blocks-turn-into",
	widget.BlockWordOpenLink:     "blocks-open-link",
	widget.BlockWordCopyMarkdown: "blocks-copy-markdown",
	widget.BlockWordLanguage:     "blocks-language",
	widget.BlockWordPlainText:    "blocks-plain-text",
	widget.BlockWordRowBelow:     "blocks-row-below",
	widget.BlockWordColumnAfter:  "blocks-column-after",
	widget.BlockWordDeleteRow:    "blocks-delete-row",
	widget.BlockWordDeleteColumn: "blocks-delete-column",
	widget.BlockWordAlignLeft:    "blocks-align-left",
	widget.BlockWordAlignCenter:  "blocks-align-center",
	widget.BlockWordAlignRight:   "blocks-align-right",
}

// BlockWord is a word of a widget.BlockEditor in the desktop's language: what
// its SetWords takes.
func BlockWord(w widget.BlockWord) string { return shelllocale.T(blockWords[w]) }
