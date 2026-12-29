package widget

import "fmt"

// BlockWord names something the menus and the bar of a BlockEditor say.
type BlockWord uint8

// The words of a BlockEditor.
const (
	BlockWordText BlockWord = iota
	BlockWordHeading1
	BlockWordHeading2
	BlockWordHeading3
	BlockWordBullets
	BlockWordNumbers
	BlockWordTasks
	BlockWordQuote
	BlockWordCode
	BlockWordTable
	BlockWordRule
	BlockWordBold
	BlockWordItalic
	BlockWordStrike
	BlockWordMonospace
	BlockWordLink
	BlockWordFormat
	BlockWordTurnInto
	BlockWordOpenLink
	BlockWordCopyMarkdown
	BlockWordLanguage
	BlockWordPlainText
	BlockWordRowBelow
	BlockWordColumnAfter
	BlockWordDeleteRow
	BlockWordDeleteColumn
	BlockWordAlignLeft
	BlockWordAlignCenter
	BlockWordAlignRight
	BlockWordAddBelow
	BlockWordGrip
	BlockWordDuplicate
	BlockWordCopyBlockLink
	BlockWordMoveUp
	BlockWordMoveDown
	BlockWordDelete
	blockWords
)

var blockWordKeys = [blockWords]string{
	BlockWordText:          "Text",
	BlockWordHeading1:      "Heading 1",
	BlockWordHeading2:      "Heading 2",
	BlockWordHeading3:      "Heading 3",
	BlockWordBullets:       "Bulleted List",
	BlockWordNumbers:       "Numbered List",
	BlockWordTasks:         "Checklist",
	BlockWordQuote:         "Quote",
	BlockWordCode:          "Code",
	BlockWordTable:         "Table",
	BlockWordRule:          "Divider",
	BlockWordBold:          "Bold",
	BlockWordItalic:        "Italic",
	BlockWordStrike:        "Strikethrough",
	BlockWordMonospace:     "Monospaced",
	BlockWordLink:          "Link",
	BlockWordFormat:        "Format",
	BlockWordTurnInto:      "Turn Into",
	BlockWordOpenLink:      "Open Link",
	BlockWordCopyMarkdown:  "Copy as Markdown",
	BlockWordLanguage:      "Language",
	BlockWordPlainText:     "Plain Text",
	BlockWordRowBelow:      "Insert Row Below",
	BlockWordColumnAfter:   "Insert Column After",
	BlockWordDeleteRow:     "Delete Row",
	BlockWordDeleteColumn:  "Delete Column",
	BlockWordAlignLeft:     "Align Left",
	BlockWordAlignCenter:   "Align Center",
	BlockWordAlignRight:    "Align Right",
	BlockWordAddBelow:      "Add Below",
	BlockWordGrip:          "Drag to Move, Click for Menu",
	BlockWordDuplicate:     "Duplicate",
	BlockWordCopyBlockLink: "Copy Link to Block",
	BlockWordMoveUp:        "Move Up",
	BlockWordMoveDown:      "Move Down",
	BlockWordDelete:        "Delete",
}

// String is the word in the toolkit's own language (Tr).
func (w BlockWord) String() string {
	if w >= blockWords {
		return fmt.Sprintf("BlockWord(%d)", uint8(w))
	}
	return Tr(blockWordKeys[w])
}

// BlockWords are every word a BlockEditor says.
func BlockWords() []BlockWord {
	out := make([]BlockWord, blockWords)
	for i := range out {
		out[i] = BlockWord(i)
	}
	return out
}
