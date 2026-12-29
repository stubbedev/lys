package widget

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/widget/css"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// BlockCompletion is what typing Trigger at the start of a word offers: Find
// has show show what matches the text typed after it, in groups, at once or
// later on the UI goroutine, and what comes after more was typed is dropped.
// Picking an item runs its OnSelect with the trigger and that text gone and the
// caret where they were, all one step of the history.
type BlockCompletion struct {
	Trigger string
	Find    func(query string, show func([]CommandGroup))
}

// SetCompletions sets what typing in the text offers. SlashCompletion is the
// editor's own.
func (e *BlockEditor) SetCompletions(cs ...BlockCompletion) {
	e.closeOffer()
	e.completions = cs
}

// maxOfferQuery is how many runes after a trigger still ask for something.
const maxOfferQuery = 64

// blockOffer is the list of what a trigger typed offers, under the text.
type blockOffer struct {
	list *Command
	from richtext.Pos
	end  func()
	// asked counts what was looked for and what made its answer come too late.
	asked int
	// suggested is that nothing typed asked for the list, which is of one item
	// that Tab takes and that goes with the next edit.
	suggested bool
	// declined is where the trigger stands whose offer was closed or found
	// nothing, isDeclined whether there is one.
	declined   richtext.Pos
	isDeclined bool
}

func (o *blockOffer) open() bool { return o.list != nil }

// textAnchor is a place in the text a popover hangs from, and goes with as
// the text is scrolled or laid out anew: at the edge of what shows once the
// place is scrolled past it.
type textAnchor struct {
	e  *BlockEditor
	at richtext.Pos
	// last is where it was when it was last laid out.
	last render.Rect
}

// anchorAt is the anchor at p, false where nothing up to p is laid out.
func (e *BlockEditor) anchorAt(p richtext.Pos) (*textAnchor, bool) {
	a := &textAnchor{e: e, at: p}
	return a, a.place()
}

// place finds where the anchor is, false for nowhere yet. A block that no
// layout has reached, as one just typed, is under the last one that has been.
func (a *textAnchor) place() bool {
	i := a.at.Block
	for i >= 0 && a.e.places[i].row == nil {
		i--
	}
	if i < 0 {
		return false
	}
	at := a.at.Offset
	if i < a.at.Block {
		at = len(a.e.runes(i))
	}
	x, top, h := a.e.places[i].row.body.caretAt(at)
	if i < a.at.Block {
		x, top = a.e.places[i].Bounds().X, top+h
	}
	a.last = render.Rect{X: x, Y: top, W: atScale(blockRuleMin), H: h}
	return true
}

// Bounds implements Boundser.
func (a *textAnchor) Bounds() render.Rect {
	a.place()
	return withinView(a.e, a.last)
}

// triggerAt is the completion whose trigger stands last before the caret, where
// it stands and what follows it, false for none.
func (e *BlockEditor) triggerAt() (c BlockCompletion, from richtext.Pos, query string, ok bool) {
	if e.selectionActive() || formOf(e.doc.Block(e.caret.Block)) == formCode {
		return c, from, "", false
	}
	before := e.runes(e.caret.Block)[:e.caret.Offset]
	at := -1
	for _, each := range e.completions {
		trigger := []rune(each.Trigger)
		for i := len(before) - len(trigger); i >= max(0, len(before)-len(trigger)-maxOfferQuery) && i > at; i-- {
			if !slices.Equal(before[i:i+len(trigger)], trigger) || i > 0 && text.IsWordRune(before[i-1]) {
				continue
			}
			rest := string(before[i+len(trigger):])
			if !strings.HasPrefix(rest, " ") && !strings.ContainsAny(rest, "\t\n"+string(richtext.LineBreak)) {
				c, at, query = each, i, rest
			}
			break
		}
	}
	return c, richtext.Pos{Block: e.caret.Block, Offset: at}, query, at >= 0
}

// offerAtCaret opens the list of what the trigger before the caret offers, or
// brings the one open up to what is typed.
func (e *BlockEditor) offerAtCaret() {
	c, from, query, ok := e.triggerAt()
	if !ok {
		e.offer.isDeclined = false
		e.closeOffer()
		return
	}
	if e.offer.isDeclined && e.offer.declined == from {
		return
	}
	e.offer.asked++
	asked := e.offer.asked
	c.Find(query, func(groups []CommandGroup) {
		if e.offer.asked == asked {
			e.showOffer(from, query, groups)
		}
	})
}

// showOffer offers groups for query, typed after the trigger at from.
func (e *BlockEditor) showOffer(from richtext.Pos, query string, groups []CommandGroup) {
	if !slices.ContainsFunc(groups, func(g CommandGroup) bool { return len(g.Items) > 0 }) {
		e.closeOffer()
		e.offer.declined, e.offer.isDeclined = from, query != ""
		return
	}
	e.offer.isDeclined = false
	for i := range groups {
		groups[i].Items = slices.Clone(groups[i].Items)
		for k := range groups[i].Items {
			do := groups[i].Items[k].OnSelect
			groups[i].Items[k].OnSelect = func() { e.take(do) }
		}
	}
	if e.offer.open() && !e.offer.suggested && e.offer.from == from {
		e.offer.list.SetGroups(groups...)
		return
	}
	e.openOffer(from, groups)
}

// Suggest offers it under the last runes before the caret until that moves: Tab
// or a click takes it.
func (e *BlockEditor) Suggest(runes int, it CommandItem) {
	it.Shortcut = AccelLabel(xkb.KeyTab, 0)
	do := it.OnSelect
	it.OnSelect = func() {
		e.closeOffer()
		do()
	}
	e.openOffer(richtext.Pos{Block: e.caret.Block, Offset: max(0, e.caret.Offset-runes)}, []CommandGroup{{Items: []CommandItem{it}}})
	e.offer.suggested = e.offer.open()
}

func (e *BlockEditor) openOffer(from richtext.Pos, groups []CommandGroup) {
	e.closeOffer()
	anchor, ok := e.anchorAt(from)
	if !ok {
		return
	}
	list := NewCommandList(e.face, groups...)
	e.offer.list, e.offer.from = list, from
	e.offer.end = OpenPopover(e, anchor, list, PopoverOptions{
		NoGrab: true, Align: PopoverStart, Gap: PopoverGap(),
		OnClosed: func() {
			if e.offer.list == list {
				e.offer.list, e.offer.end = nil, nil
			}
		},
	})
}

// take runs do in place of the trigger and what was typed after it.
func (e *BlockEditor) take(do func()) {
	from := e.offer.from
	e.closeOffer()
	e.asOne(func() {
		e.remove(from, e.caret)
		if do != nil {
			do()
		}
	})
}

// followOffer closes the list once the caret left what it completes, or moved
// at all after what was only suggested.
func (e *BlockEditor) followOffer() {
	e.offer.asked++
	if e.offer.open() && (e.offer.suggested || e.caret.Block != e.offer.from.Block || !e.offer.from.Before(e.caret)) {
		e.closeOffer()
	}
}

func (e *BlockEditor) closeOffer() {
	end := e.offer.end
	e.offer.asked++
	e.offer.list, e.offer.end, e.offer.suggested = nil, nil, false
	if end != nil {
		end()
	}
}

// offerKey gives the list its keys while it is open: up and down, Enter to
// take, Esc to close it.
func (e *BlockEditor) offerKey(sym xkb.Keysym) bool {
	if !e.offer.open() {
		return false
	}
	a, ok := KeyActionForSym(sym)
	if !ok {
		return false
	}
	switch a {
	case KeyDismiss:
		if !e.offer.suggested {
			e.offer.declined, e.offer.isDeclined = e.offer.from, true
		}
		e.closeOffer()
		return true
	case KeyUp, KeyDown, KeyEnter:
		return !e.offer.suggested && e.offer.list.navigate(a)
	}
	return false
}

// blockTurn is what a block can be made, by the menus, the slash and the bar.
type blockTurn struct {
	word BlockWord
	kind richtext.Kind
	keys []string
}

var blockTurns = [...]blockTurn{
	{BlockWordText, richtext.Paragraph, nil},
	{BlockWordHeading1, richtext.Heading1, []string{"h1", "#"}},
	{BlockWordHeading2, richtext.Heading2, []string{"h2", "##"}},
	{BlockWordHeading3, richtext.Heading3, []string{"h3", "###"}},
	{BlockWordBullets, richtext.Bullet, []string{"ul", "-"}},
	{BlockWordNumbers, richtext.Numbered, []string{"ol", "1."}},
	{BlockWordTasks, richtext.Task, []string{"todo", "[]"}},
	{BlockWordCode, richtext.Code, []string{"```"}},
}

// slashTable is the table the slash inserts: its rows, its header among them,
// and its columns.
const slashTableRows, slashTableColumns = 3, 3

// SlashCompletion has a "/" typed offer SlashCommands.
func (e *BlockEditor) SlashCompletion() BlockCompletion {
	return BlockCompletion{Trigger: "/", Find: func(query string, show func([]CommandGroup)) { show(e.SlashCommands(query)) }}
}

// SlashCommands are the kinds a block can be made and what can be put under it,
// those query matches.
func (e *BlockEditor) SlashCommands(query string) []CommandGroup {
	var items []CommandItem
	add := func(word BlockWord, keys []string, do func()) {
		label := e.words(word)
		match := query == "" || slices.ContainsFunc(keys, func(k string) bool { return strings.HasPrefix(k, query) })
		if !match {
			_, match = FuzzyScore(query, label)
		}
		if match {
			it := CommandItem{Label: label, OnSelect: do}
			if icon := e.icon(word); icon != nil {
				it.Icon = icon
			}
			items = append(items, it)
		}
	}
	for _, t := range blockTurns {
		add(t.word, t.keys, func() { e.setKind(t.kind) })
	}
	add(BlockWordQuote, []string{">"}, e.ToggleQuote)
	add(BlockWordTable, []string{"|"}, func() {
		e.InsertDocument(richtext.New(richtext.NewTable(slashTableRows, slashTableColumns)))
		start := richtext.Pos{Block: e.caret.Block}
		if e.doc.Block(start.Block).Kind == richtext.Table {
			e.moveTo(start, start)
		}
	})
	add(BlockWordRule, []string{"---", "hr"}, func() { e.InsertDocument(richtext.New(richtext.RuleBlock())) })
	if len(items) == 0 {
		return nil
	}
	return []CommandGroup{{Items: items}}
}

// blockBar is the bar over the selection.
type blockBar struct {
	start, end richtext.Pos
	marks      []barMark
	kinds      []barKind
	quote      *ToggleButton
	close      func()
}

type barMark struct {
	mark   richtext.Marks
	button *ToggleButton
}

type barKind struct {
	kind   richtext.Kind
	button *ToggleButton
}

// The marks and kinds the bar offers, by the glyphs their buttons show.
var (
	barMarks = [...]struct {
		mark   richtext.Marks
		markup string
		word   BlockWord
	}{
		{richtext.Bold, "<b>B</b>", BlockWordBold},
		{richtext.Italic, "<i>I</i>", BlockWordItalic},
		{richtext.Strike, "<s>S</s>", BlockWordStrike},
		{richtext.Monospace, "<tt>&lt;&gt;</tt>", BlockWordMonospace},
	}
	barKinds = [...]struct {
		kind   richtext.Kind
		markup string
		word   BlockWord
	}{
		{richtext.Heading1, "H1", BlockWordHeading1},
		{richtext.Heading2, "H2", BlockWordHeading2},
		{richtext.Bullet, ListBullets[0], BlockWordBullets},
		{richtext.Numbered, "1.", BlockWordNumbers},
	}
)

// The classes of the bar and of the rule between its marks and its kinds.
const (
	blockBarClass     = "block-bar"
	blockBarRuleClass = "rule"
)

// openBar opens the bar over the selection, in an editor of Markdown, unless
// what is selected is no text.
func (e *BlockEditor) openBar() {
	start, end := e.Selection()
	if !e.markdown || !e.editable() || e.whole || start == end || start.Block == end.Block && formOf(e.doc.Block(start.Block)) != formText {
		return
	}
	e.closeBar()
	anchor, ok := e.anchorAt(start)
	if !ok {
		return
	}
	content := e.newBar()
	e.bar.start, e.bar.end = start, end
	e.bar.close = OpenPopover(e, anchor, content, PopoverOptions{
		NoGrab: true, Side: PopoverAbove, Align: PopoverStart, Gap: PopoverGap(),
		OnClosed: func() { e.bar.close = nil },
	})
}

// newBar builds the bar's buttons, showing the style of the selection.
func (e *BlockEditor) newBar() *Box {
	row := NewBox(Row, atScale(blockBarGap), 0)
	row.AddClass(blockBarClass)
	row.SetAccessibleName(e.words(BlockWordFormat))
	button := func(markup string, word BlockWord, do func()) *ToggleButton {
		glyph := NewRichLabel(e.face, markup, 0)
		if e.variants != nil {
			glyph.SetVariants(e.variants)
		}
		glyph.SetAlignment(render.AlignCenter)
		b := NewToggleButton(glyph, 0, 0)
		b.AddClass(css.Flat)
		b.SetFocusOnClick(false)
		b.SetTooltip(e.words(word))
		b.SetAccessibleName(e.words(word))
		b.OnClick = func() {
			do()
			e.syncBar()
		}
		row.AppendAligned(b, false, AlignCenter)
		return b
	}
	e.bar.marks, e.bar.kinds = nil, nil
	for _, m := range barMarks {
		e.bar.marks = append(e.bar.marks, barMark{m.mark, button(m.markup, m.word, func() { e.ToggleMarks(m.mark) })})
	}
	if e.OnAskLink != nil {
		button("<u>"+e.words(BlockWordLink)+"</u>", BlockWordLink, func() { e.OnAskLink() })
	}
	rule := NewBox(Column, 0, 0).Append(NewSeparator(Vertical), true)
	rule.AddClass(blockBarRuleClass)
	row.Append(rule, false)
	for _, k := range barKinds {
		e.bar.kinds = append(e.bar.kinds, barKind{k.kind, button(k.markup, k.word, func() { e.ToggleKind(k.kind) })})
	}
	e.bar.quote = button("<b>”</b>", BlockWordQuote, e.ToggleQuote)
	e.syncBar()
	return row
}

// blockBarGap is the gap between the bar's buttons at scale 1.
const blockBarGap = 2

// syncBar shows the style of the selection on the bar.
func (e *BlockEditor) syncBar() {
	marks := e.Marks()
	for _, m := range e.bar.marks {
		m.button.SetActive(marks.Has(m.mark))
	}
	kind, uniform := e.Kind()
	for _, k := range e.bar.kinds {
		k.button.SetActive(uniform && kind == k.kind)
	}
	e.bar.quote.SetActive(e.Quoted())
}

// followBar closes the bar once the selection it stands over changed.
func (e *BlockEditor) followBar() {
	if e.bar.close == nil {
		return
	}
	if start, end := e.Selection(); start != e.bar.start || end != e.bar.end {
		e.closeBar()
		return
	}
	e.syncBar()
}

func (e *BlockEditor) closeBar() {
	if end := e.bar.close; end != nil {
		e.bar.close = nil
		end()
	}
}

// FocusMoved implements FocusObserver: what stands over the text goes with the
// focus.
func (e *BlockEditor) FocusMoved(_, to Widget) {
	if to != Widget(e) {
		e.closeOffer()
		e.closeBar()
	}
}

// ContextMenuPoint implements ContextMenuPointer: the Menu key opens the menu
// at the caret.
func (e *BlockEditor) ContextMenuPoint() Point {
	r := e.IMECursorRect()
	return Point{X: r.X, Y: r.Y + r.H/2}
}

// OpenContextMenu implements ContextMenuOpener: the text menu, with what the
// place at is in offers besides. A place outside the selection takes the caret.
func (e *BlockEditor) OpenContextMenu(at Point) {
	p := e.posAt(at)
	if start, end := e.Selection(); p.Before(start) || end.Before(p) {
		e.moveTo(p, p)
	}
	e.closeBar()
	OpenTextMenu(e, e.face.Font, at, e.menuAt(p)...)
}

// maxSuggestions is how many words the menu offers for a misspelled one.
const maxSuggestions = 5

// menuAt is what the menu offers at p besides what every text does.
func (e *BlockEditor) menuAt(p richtext.Pos) []MenuItem {
	var groups [][]MenuItem
	b := e.doc.Block(p.Block)
	if e.editable() {
		if word, start, end, ok := e.misspelledAt(p); ok {
			var items []MenuItem
			for _, s := range e.spelling.Suggest(word) {
				items = append(items, MenuItem{Label: s, OnClick: func() {
					style := e.doc.TypingStyle(end)
					d, at := e.doc.InsertText(start, end, s, style)
					e.edit(d, at)
				}})
			}
			groups = append(groups, items[:min(len(items), maxSuggestions)])
		}
	}
	if l, _, _, ok := e.doc.LinkAt(p); ok && e.OnOpenLink != nil {
		groups = append(groups, []MenuItem{{Label: e.words(BlockWordOpenLink), OnClick: func() { e.OnOpenLink(l) }}})
	}
	if e.markdown {
		groups = append(groups, []MenuItem{e.copyMarkdownItem()})
	}
	if e.editable() && e.markdown {
		switch b.Kind {
		case richtext.Table:
			groups = append(groups, e.tableItems(b, p))
		case richtext.Code:
			groups = append(groups, e.languageItems(b, p.Block))
		}
		groups = append(groups, []MenuItem{{Label: e.words(BlockWordTurnInto), Items: e.turnItems()}})
	}
	var out []MenuItem
	for _, g := range groups {
		if len(g) == 0 {
			continue
		}
		if len(out) > 0 {
			out = append(out, MenuSeparator())
		}
		out = append(out, g...)
	}
	return out
}

func (e *BlockEditor) copyMarkdownItem() MenuItem {
	clip, ok := clipboardOf(e, "widget.BlockEditor menu")
	return MenuItem{Label: e.words(BlockWordCopyMarkdown), Disabled: !ok || !e.selectionActive(), OnClick: func() {
		clip.CopyText(e.doc.Slice(e.Selection()).Markdown())
	}}
}

func (e *BlockEditor) turnItems() []MenuItem {
	kind, uniform := e.Kind()
	items := make([]MenuItem, 0, len(blockTurns)+1)
	for _, t := range blockTurns {
		items = append(items, MenuItem{Label: e.words(t.word), Kind: ItemRadio, Checked: uniform && kind == t.kind, OnClick: func() { e.setKind(t.kind) }})
	}
	return append(items, MenuSeparator(), MenuItem{Label: e.words(BlockWordQuote), Kind: ItemCheck, Checked: e.Quoted(), OnClick: e.ToggleQuote})
}

// languageItems offer what the code of block i is written in.
func (e *BlockEditor) languageItems(b richtext.Block, i int) []MenuItem {
	if len(e.code.Languages) == 0 {
		return nil
	}
	pick := func(label, name string) MenuItem {
		return MenuItem{Label: label, Kind: ItemRadio, Checked: b.Language == name, OnClick: func() { e.restyle(e.doc.SetLanguage(i, name)) }}
	}
	items := []MenuItem{pick(e.words(BlockWordPlainText), "")}
	for _, name := range e.code.Languages {
		items = append(items, pick(name, name))
	}
	return []MenuItem{{Label: e.words(BlockWordLanguage), Items: items}}
}

// tableItems offer the rows and columns of table b around p.
func (e *BlockEditor) tableItems(b richtext.Block, p richtext.Pos) []MenuItem {
	change := func(word BlockWord, do func(richtext.Pos) (richtext.Doc, richtext.Pos, bool)) MenuItem {
		return MenuItem{Label: e.words(word), OnClick: func() {
			if d, at, ok := do(p); ok {
				e.edit(d, at)
			}
		}}
	}
	items := []MenuItem{
		change(BlockWordRowBelow, e.doc.InsertRow),
		change(BlockWordColumnAfter, e.doc.InsertColumn),
		change(BlockWordDeleteRow, e.doc.DeleteRow),
		change(BlockWordDeleteColumn, e.doc.DeleteColumn),
		MenuSeparator(),
	}
	now := b.Columns[b.CellAt(p.Offset).Column]
	for _, a := range [...]struct {
		word  BlockWord
		align richtext.Align
	}{{BlockWordAlignLeft, richtext.AlignLeft}, {BlockWordAlignCenter, richtext.AlignCenter}, {BlockWordAlignRight, richtext.AlignRight}} {
		items = append(items, MenuItem{Label: e.words(a.word), Kind: ItemRadio, Checked: now == a.align, OnClick: func() {
			if d, ok := e.doc.AlignColumn(p, a.align); ok {
				e.restyle(d)
			}
		}})
	}
	return items
}
