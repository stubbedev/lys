package widget

import (
	"fmt"
	"strings"
)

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
	BlockWordLists
	BlockWordMedia
	BlockWordMore
	BlockWordFold
	BlockWordCallout
	BlockWordContents
	BlockWordNoHeadings
	BlockWordNote
	BlockWordTip
	BlockWordImportant
	BlockWordWarning
	BlockWordCaution
	BlockWordRowUp
	BlockWordRowDown
	BlockWordColumnLeft
	BlockWordColumnRight
	BlockWordCard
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
	BlockWordLists:         "Lists",
	BlockWordMedia:         "Media",
	BlockWordMore:          "More",
	BlockWordFold:          "Folding Section",
	BlockWordCallout:       "Callout",
	BlockWordContents:      "Table of Contents",
	BlockWordNoHeadings:    "Headings show here",
	BlockWordNote:          "Note",
	BlockWordTip:           "Tip",
	BlockWordImportant:     "Important",
	BlockWordWarning:       "Warning",
	BlockWordCaution:       "Caution",
	BlockWordRowUp:         "Move Row Up",
	BlockWordRowDown:       "Move Row Down",
	BlockWordColumnLeft:    "Move Column Left",
	BlockWordColumnRight:   "Move Column Right",
	BlockWordCard:          "Show as Card",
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

// BlockAbout is what the slash list tells of a kind of block besides its name.
type BlockAbout struct {
	// Line says in a few words what it is.
	Line string
	// Names are what else one may look for it by.
	Names []string
}

// ReadBlockAbout is a line of what a kind of block is, and names parted by
// commas.
func ReadBlockAbout(line, names string) BlockAbout {
	a := BlockAbout{Line: line}
	for name := range strings.SplitSeq(names, ",") {
		if name = strings.TrimSpace(name); name != "" {
			a.Names = append(a.Names, name)
		}
	}
	return a
}

var blockAbouts = map[BlockWord][2]string{
	BlockWordText:     {"Just start writing", ""},
	BlockWordHeading1: {"A large heading", "title"},
	BlockWordHeading2: {"A heading of a part", "subtitle"},
	BlockWordHeading3: {"A small heading", ""},
	BlockWordBullets:  {"A simple list", "list, points"},
	BlockWordNumbers:  {"A list that counts", "list, ordered"},
	BlockWordTasks:    {"Things to do, to tick off", "todo, to-do, checkbox"},
	BlockWordQuote:    {"What someone said", "citation"},
	BlockWordCode:     {"Text set as a program", "program, snippet"},
	BlockWordTable:    {"Rows and columns", "grid"},
	BlockWordRule:     {"A line between two parts", "line, separator"},
	BlockWordFold:     {"Hides what stands in it", "toggle, details, collapse"},
	BlockWordCallout:  {"A box that stands out", "note, tip, warning, box"},
	BlockWordContents: {"The headings of this page", "toc, outline, index"},
}

// About tells of the word in the toolkit's own language, the zero BlockAbout of
// what is no kind of block.
func (w BlockWord) About() BlockAbout {
	a, ok := blockAbouts[w]
	if !ok {
		return BlockAbout{}
	}
	return ReadBlockAbout(Tr(a[0]), a[1])
}
