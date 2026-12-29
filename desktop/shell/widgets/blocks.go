package widgets

import (
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/ui/widget"
)

var blockWords = map[widget.BlockWord]string{
	widget.BlockWordText:          "blocks-text",
	widget.BlockWordHeading1:      "blocks-heading1",
	widget.BlockWordHeading2:      "blocks-heading2",
	widget.BlockWordHeading3:      "blocks-heading3",
	widget.BlockWordBullets:       "blocks-bullets",
	widget.BlockWordNumbers:       "blocks-numbers",
	widget.BlockWordTasks:         "blocks-tasks",
	widget.BlockWordQuote:         "blocks-quote",
	widget.BlockWordCode:          "blocks-code",
	widget.BlockWordTable:         "blocks-table",
	widget.BlockWordRule:          "blocks-rule",
	widget.BlockWordBold:          "blocks-bold",
	widget.BlockWordItalic:        "blocks-italic",
	widget.BlockWordStrike:        "blocks-strike",
	widget.BlockWordMonospace:     "blocks-monospace",
	widget.BlockWordLink:          "blocks-link",
	widget.BlockWordFormat:        "blocks-format",
	widget.BlockWordTurnInto:      "blocks-turn-into",
	widget.BlockWordOpenLink:      "blocks-open-link",
	widget.BlockWordCopyMarkdown:  "blocks-copy-markdown",
	widget.BlockWordLanguage:      "blocks-language",
	widget.BlockWordPlainText:     "blocks-plain-text",
	widget.BlockWordRowBelow:      "blocks-row-below",
	widget.BlockWordColumnAfter:   "blocks-column-after",
	widget.BlockWordDeleteRow:     "blocks-delete-row",
	widget.BlockWordDeleteColumn:  "blocks-delete-column",
	widget.BlockWordAlignLeft:     "blocks-align-left",
	widget.BlockWordAlignCenter:   "blocks-align-center",
	widget.BlockWordAlignRight:    "blocks-align-right",
	widget.BlockWordAddBelow:      "blocks-add-below",
	widget.BlockWordGrip:          "blocks-grip",
	widget.BlockWordDuplicate:     "blocks-duplicate",
	widget.BlockWordCopyBlockLink: "blocks-copy-block-link",
	widget.BlockWordMoveUp:        "blocks-move-up",
	widget.BlockWordMoveDown:      "blocks-move-down",
	widget.BlockWordDelete:        "blocks-delete",
}

// BlockWord is a word of a widget.BlockEditor in the desktop's language: what
// its SetWords takes.
func BlockWord(w widget.BlockWord) string { return shelllocale.T(blockWords[w]) }

var blockIcons = map[widget.BlockWord]string{
	widget.BlockWordText:          symbolic.Pilcrow,
	widget.BlockWordHeading1:      symbolic.Heading1,
	widget.BlockWordHeading2:      symbolic.Heading2,
	widget.BlockWordHeading3:      symbolic.Heading3,
	widget.BlockWordBullets:       symbolic.List,
	widget.BlockWordNumbers:       symbolic.ListOrdered,
	widget.BlockWordTasks:         symbolic.ListChecks,
	widget.BlockWordQuote:         symbolic.Quote,
	widget.BlockWordCode:          symbolic.Code,
	widget.BlockWordTable:         symbolic.Table,
	widget.BlockWordRule:          symbolic.Minus,
	widget.BlockWordTurnInto:      symbolic.Repeat,
	widget.BlockWordAddBelow:      symbolic.Plus,
	widget.BlockWordGrip:          symbolic.GripVertical,
	widget.BlockWordDuplicate:     symbolic.CopyPlus,
	widget.BlockWordCopyBlockLink: symbolic.Link,
	widget.BlockWordMoveUp:        symbolic.ArrowUp,
	widget.BlockWordMoveDown:      symbolic.ArrowDown,
	widget.BlockWordDelete:        symbolic.Delete,
}

// BlockIcon is what leads a row of the menus of a widget.BlockEditor and what
// its handles show, nil for what has none: what its SetIcons takes.
func (m Metrics) BlockIcon(w widget.BlockWord) *widget.Icon {
	name, ok := blockIcons[w]
	if !ok {
		return nil
	}
	return m.Icon(name)
}
