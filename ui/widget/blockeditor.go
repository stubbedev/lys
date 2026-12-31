package widget

import (
	"image"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/ui/internal/style"
	"github.com/stubbedev/lys/ui/widget/richtext"
)

// BlockEditor edits formatted text: a richtext.Doc of paragraphs, headings,
// quotes, nested lists and tasks, code, tables, rules and pictures. Each block
// is a row of its own, laid out once the scroll around the editor reaches it;
// the editor holds the caret and the selection in document places, and every
// edit, a change of style included, is one step of its undo history. A picture
// and a rule are one rune of the text: they select and delete whole.
//
// SetMarkdown makes it an editor of Markdown: what is typed as Markdown
// formats, and paragraphs stand apart. What the application alone knows it is
// handed: how code is coloured (SetCode), which words are misspelled
// (SetSpelling), what typing a mark such as @ or [[ offers (SetCompletions),
// the pixels of pictures (OnPictureShown, SetPictureImage) and the words of its
// menus and the icons beside them (SetWords, SetIcons).
type BlockEditor struct {
	composite
	body     *Box
	places   []*blockPlace
	face     TextFace
	color    render.Color
	variants VariantFunc
	markdown bool
	code     CodeLook
	spelling SpellChecker
	sought   string
	words    func(BlockWord) string
	about    func(BlockWord) BlockAbout
	// contents are the headings the contents lists show.
	contents []richtext.Headed
	// findTags are the words on a plate, nil for none.
	findTags func(text string) []RuneRange
	// hoveredLink is the link the pointer is on, nil for none.
	hoveredLink *linkAnchor
	// hoveredList is the contents list the pointer is on, nil for none.
	hoveredList *contentsList
	// sliding are the blocks on their way to where they were moved.
	sliding  []*blockPlace
	linkIcon func(richtext.Link) *Icon
	icon     func(BlockWord) *Icon
	page     *BlockPage
	// placeholder stands where nothing is written.
	placeholder string

	doc           richtext.Doc
	rev           uint64
	revs          uint64
	caret, anchor richtext.Pos
	// images are the pixels of the pictures, by address.
	images map[string]image.Image
	// typing is the style the next rune typed takes where it is set: a
	// mark switched on or off with nothing selected.
	typing *richtext.Style
	// prefX is the x vertical motion keeps to, while hasPref.
	prefX   int
	hasPref bool
	hist    undoStack[stateEdit[blockState]]
	// within is how many edits being made as one enclose the next.
	within int
	blink  CaretBlink
	// comp is the input method's composing text, shown at the caret with
	// its own caret peCur runes into it (-1 hidden).
	comp  composing
	peCur int
	// markFrom and markTo are the blocks the selection shows in, none where
	// markTo is before markFrom.
	markFrom, markTo int
	// unspelled is where the caret stood at the end of a misspelled word it
	// was typing, not told of until the caret leaves it; spelling reports one.
	unspelled   richtext.Pos
	isUnspelled bool
	readOnly    bool
	// whole is that the blocks the selection touches are picked whole.
	whole bool
	// shown are the blocks that show as picked.
	shown   richtext.Blocks
	handles blockHandles
	// held are the modifiers held with the press.
	held Mods

	completions []BlockCompletion
	offer       blockOffer
	bar         blockBar

	// OnChanged fires after the document changes, whatever changed it.
	OnChanged func()
	// OnSelectionChanged fires after the caret or the selection moved, or
	// the style typing takes there changed: what a toolbar showing the
	// style at the caret follows.
	OnSelectionChanged func()
	// OnPictureShown fires as a picture without pixels comes into view: what
	// loads them hands them to SetPictureImage.
	OnPictureShown func(richtext.Picture)
	// OnPastePicture takes a picture pasted as data of a media type, to store it
	// and put it in the text (InsertPicture); nil pastes none.
	OnPastePicture func(mime string, data []byte)
	// OnPasteLink fires after a link was pasted as its address: SetLinkText
	// gives it a title once one is known.
	OnPasteLink func(richtext.Link)
	// OnOpenLink opens a link pressed with Ctrl held, or from the menu.
	OnOpenLink func(richtext.Link)
	// OnAskLink asks for the address to link the selection to (SetLink), as
	// Ctrl+K and the bar over the selection do.
	OnAskLink func()
	// OnBlockHovered fires as the handles of a block show, -1 as they go.
	OnBlockHovered func(i int)
	// OnLinkHovered fires as the pointer comes to a link, which is over, and with
	// no link and nil as it leaves.
	OnLinkHovered func(l richtext.Link, over Boundser)
	// OnCopyBlockLink copies a link to a block; nil offers none.
	OnCopyBlockLink func(richtext.Block)
}

// CodeLook is how an editor colours code: Lookup is the highlighter of the
// language a block names, Scheme its colours under a theme, and Languages the
// names the menu offers.
type CodeLook struct {
	Lookup    func(language string) (Highlighter, bool)
	Scheme    func(*Theme) TextScheme
	Languages []string
}

// blockState is the editor as one step of its history leaves it.
type blockState struct {
	doc           richtext.Doc
	rev           uint64
	caret, anchor richtext.Pos
}

func (s blockState) same(o blockState) bool {
	return s.rev == o.rev && s.caret == o.caret && s.anchor == o.anchor
}

// NewBlockEditor returns an empty editor setting its text in tf and
// color.
func NewBlockEditor(tf TextFace, color render.Color) *BlockEditor {
	e := &BlockEditor{face: TextFace{Font: requireFace("widget.NewBlockEditor", tf.Font), Px: tf.Px}, color: color, peCur: -1, markTo: -1, words: BlockWord.String, about: BlockWord.About, icon: func(BlockWord) *Icon { return nil }, handles: blockHandles{at: -1}, images: map[string]image.Image{}}
	e.body = NewBox(Column, 0, 0)
	e.body.SetLazy(true)
	e.initComposite(e, e.body)
	e.boxed = true
	e.AddClass(blockEditorClass)
	e.blink.Bind(e, e.repaintCaret)
	e.show(richtext.Doc{})
	return e
}

func (e *BlockEditor) elementName() (Widget, string) { return e, "textview" }

// Role implements Roleer.
func (e *BlockEditor) Role() Role { return RoleTextArea }

func (e *BlockEditor) a11yContent(st A11yState) A11yState {
	st.Editable = e.editable()
	st.Multiline = true
	st.Text = e.Text()
	start, end := e.Selection()
	st.Caret = e.doc.Offset(e.caret)
	st.SelStart, st.SelEnd, st.HasSelection = e.doc.Offset(start), e.doc.Offset(end), start != end
	return st
}

// styleRestyled implements styleRestyler: links, code and marks take their
// colours from the theme as they are laid out.
func (e *BlockEditor) styleRestyled(old, new style.Values) {
	if old.Color != new.Color {
		e.refresh()
	}
}

// refresh lays every block on show out anew.
func (e *BlockEditor) refresh() {
	for i := range e.places {
		e.refill(i)
	}
}

// refill lays block i out anew where it is on show.
func (e *BlockEditor) refill(i int) {
	if r := e.places[i].row; r != nil {
		r.show(e.composingIn(i))
	}
}

// composingIn is the composing text in block i.
func (e *BlockEditor) composingIn(i int) composing {
	if i != e.caret.Block {
		return composing{caret: -1}
	}
	c := e.comp
	c.caret = e.caret.Offset
	return c
}

// rebuild makes the rows of every block anew.
func (e *BlockEditor) rebuild() {
	d := e.doc
	e.body.Clear()
	e.places = nil
	e.show(d)
	e.selectionMoved()
}

// SetVariants sets the faces bold and italic text shape with.
func (e *BlockEditor) SetVariants(v VariantFunc) {
	e.variants = v
	e.rebuild()
}

// SetMarkdown makes the editor one of Markdown, or of plain formatted text.
func (e *BlockEditor) SetMarkdown(on bool) {
	e.markdown = on
	e.settle()
}

// SetCode sets how code is coloured.
func (e *BlockEditor) SetCode(look CodeLook) {
	e.code = look
	e.refresh()
}

// SetWords sets the words of the editor's menus and bar, in the reader's
// language.
func (e *BlockEditor) SetWords(words func(BlockWord) string) { e.words = words }

// SetAbout sets what the slash list tells of the kinds of blocks, in the
// reader's language.
func (e *BlockEditor) SetAbout(about func(BlockWord) BlockAbout) { e.about = about }

// SetIcons sets what leads the rows of the slash list and of the menus, and
// what the handles show, by the words they say; nil leads one with nothing.
func (e *BlockEditor) SetIcons(icon func(BlockWord) *Icon) { e.icon = icon }

// Document is the document being edited.
func (e *BlockEditor) Document() richtext.Doc { return e.doc }

// SetDocument replaces the document, the caret at its start and the
// history empty: a document the application sets is no edit to undo.
func (e *BlockEditor) SetDocument(d richtext.Doc) {
	e.hist.reset()
	if d.Equal(e.doc) {
		e.Select(0, 0)
		return
	}
	e.dropPreedit()
	e.apply(blockState{doc: d, rev: e.nextRev()})
}

// Revise puts d in place of the document as one step of the history, what
// somebody else changed in it, with the caret and the selection where they
// were in the text.
func (e *BlockEditor) Revise(d richtext.Doc) {
	e.dropPreedit()
	was, is := []rune(e.doc.Text()), []rune(d.Text())
	before := 0
	for before < min(len(was), len(is)) && was[before] == is[before] {
		before++
	}
	after := 0
	for after < min(len(was), len(is))-before && was[len(was)-1-after] == is[len(is)-1-after] {
		after++
	}
	follow := func(p richtext.Pos) richtext.Pos {
		switch o := e.doc.Offset(p); {
		case o <= before:
			return d.PosAt(o)
		case o >= len(was)-after:
			return d.PosAt(o + len(is) - len(was))
		default:
			return d.PosAt(min(o, len(is)-after))
		}
	}
	e.land(d, follow(e.caret), follow(e.anchor))
}

// Text is the document's text, its blocks joined by line breaks: what
// the offsets of SetCaret and Select count.
func (e *BlockEditor) Text() string { return e.doc.Text() }

// SetText replaces the document with plain text, a paragraph a line.
func (e *BlockEditor) SetText(s string) { e.SetDocument(richtext.FromPlain(s)) }

// Selection is the selection in document order, start equal to end
// when nothing is selected.
func (e *BlockEditor) Selection() (start, end richtext.Pos) {
	return richtext.Order(e.caret, e.anchor)
}

// SetCaret implements TextSelector.
func (e *BlockEditor) SetCaret(offset int) { e.Select(offset, offset) }

// Select implements TextSelector.
func (e *BlockEditor) Select(start, end int) {
	caret, anchor := e.snap(e.doc.PosAt(end)), e.snap(e.doc.PosAt(start))
	if caret == e.caret && anchor == e.anchor && !e.whole && !e.comp.on() {
		return
	}
	e.moveTo(caret, anchor)
}

// snap is p at the start of the grapheme cluster it falls in.
func (e *BlockEditor) snap(p richtext.Pos) richtext.Pos {
	p.Offset = text.SnapCluster(e.runes(p.Block), p.Offset)
	return p
}

// runes is block i's text.
func (e *BlockEditor) runes(i int) []rune { return e.places[i].runes() }

func (e *BlockEditor) nextRev() uint64 {
	e.revs++
	return e.revs
}

func (e *BlockEditor) state() blockState {
	return blockState{doc: e.doc, rev: e.rev, caret: e.caret, anchor: e.anchor}
}

// apply shows s: its document and its caret.
func (e *BlockEditor) apply(s blockState) {
	changed := s.rev != e.rev
	e.settleSlides()
	if changed {
		e.leaveLink()
	}
	e.markBlocks(richtext.Pos{}, richtext.Pos{})
	e.caret, e.anchor = s.doc.Clamp(s.caret), s.doc.Clamp(s.anchor)
	e.doc, e.rev = s.doc, s.rev
	e.show(s.doc)
	e.typing, e.hasPref, e.whole = nil, false, false
	e.selectionMoved()
	if changed && e.OnChanged != nil {
		e.OnChanged()
	}
}

// edit lands d with the caret at caret as one step of the history.
func (e *BlockEditor) edit(d richtext.Doc, caret richtext.Pos) { e.land(d, caret, caret) }

// restyle lands d, where it differs, with the caret and selection where they
// are.
func (e *BlockEditor) restyle(d richtext.Doc) {
	if !d.Equal(e.doc) {
		e.land(d, e.caret, e.anchor)
	}
}

func (e *BlockEditor) land(d richtext.Doc, caret, anchor richtext.Pos) {
	e.asOne(func() { e.apply(blockState{doc: d, rev: e.nextRev(), caret: caret, anchor: anchor}) })
}

// asOne makes the edits do makes one step of the history.
func (e *BlockEditor) asOne(do func()) {
	before := e.state()
	e.within++
	do()
	e.within--
	if e.within == 0 {
		e.hist.record(stateEdit[blockState]{before: before, after: e.state()})
	}
}

// SetReadOnly sets whether the text can only be read and copied from.
func (e *BlockEditor) SetReadOnly(on bool) { e.readOnly = on }

// editable reports whether edits land.
func (e *BlockEditor) editable() bool { return !e.readOnly && IsEnabled(e) }

// Undo implements Undoer.
func (e *BlockEditor) Undo() bool {
	if !e.editable() {
		return false
	}
	e.dropPreedit()
	return e.hist.undo(func(s stateEdit[blockState]) { e.apply(s.before) })
}

// Redo implements Undoer.
func (e *BlockEditor) Redo() bool {
	if !e.editable() {
		return false
	}
	e.dropPreedit()
	return e.hist.redo(func(s stateEdit[blockState]) { e.apply(s.after) })
}

// undoPending reports whether there is a step to take back, and one to make
// again.
func (e *BlockEditor) undoPending() (undo, redo bool) { return e.hist.pending() }

// show lays d out, a row a block: the rows of the blocks that changed show
// what took their place, and only those the document has more or less of are
// made or taken out.
func (e *BlockEditor) show(d richtext.Doc) {
	n, had := d.Len(), len(e.places)
	keep := 0
	for keep < min(n, had) && e.places[keep].block.Equal(d.Block(keep)) {
		keep++
	}
	tail := 0
	for tail < min(n, had)-keep && e.places[had-1-tail].block.Equal(d.Block(n-1-tail)) {
		tail++
	}
	gone, come := had-keep-tail, n-keep-tail
	same := min(gone, come)
	at := keep + same
	for range gone - same {
		e.body.RemoveAt(at)
	}
	fresh := make([]*blockPlace, 0, come-same)
	for i := at; i < n-tail; i++ {
		p := &blockPlace{block: d.Block(i)}
		p.Deferred = NewDeferred(func() Widget {
			p.row = e.newRow(p)
			e.markRow(p)
			return p.row
		})
		e.body.InsertAt(i, p.Deferred, false)
		fresh = append(fresh, p)
	}
	e.places = slices.Concat(e.places[:at], fresh, e.places[had-tail:])
	e.settle()
	for i := keep; i < at; i++ {
		p := e.places[i]
		p.block, p.text = d.Block(i), nil
		e.refill(i)
	}
	e.settleContents()
}

// settle gives each block the number and the distance the ones before it make
// for it.
func (e *BlockEditor) settle() {
	numbers := e.doc.Numbers()
	hidden := e.doc.Hidden()
	var lists []blockList
	var in callout
	for i, p := range e.places {
		number, lead := numbers[i], 0
		beside := in.last
		in = e.calloutAt(i, in)
		beside = beside || in.first
		title, hint := e.pageLook(i)
		quoted := 0
		b := e.doc.Block(i)
		if i > 0 {
			above := e.doc.Block(i - 1)
			quoted = min(above.Quotes, b.Quotes)
			if e.markdown {
				lead = e.ems(gapBetween(above, b, beside, b.Depth < len(lists) && lists[b.Depth] == listOf(b)))
				if under, _ := e.pageLook(i - 1); under {
					lead = e.ems(blockTitleGapEms)
				}
			}
		}
		lists = append(lists[:min(b.Depth, len(lists))], listOf(b))
		if p.hidden != hidden[i] {
			p.hidden = hidden[i]
			p.SetVisible(!p.hidden)
		}
		if p.title != title || p.hint != hint || p.callout.alert != in.alert {
			p.title, p.hint, p.callout.alert = title, hint, in.alert
			e.refill(i)
		}
		if p.number == number && p.lead == lead && p.quoted == quoted && p.callout == in {
			continue
		}
		p.number, p.lead, p.quoted, p.callout = number, lead, quoted, in
		if p.row != nil {
			p.row.settle()
		}
	}
}

// blockList is what list a block is an item of at its depth.
type blockList uint8

const (
	noList blockList = iota
	markedList
	numberedList
	foldList
)

func listOf(b richtext.Block) blockList {
	switch b.Kind {
	case richtext.Numbered:
		return numberedList
	case richtext.Bullet, richtext.Task:
		return markedList
	case richtext.Fold:
		return foldList
	}
	return noList
}

// isPlate reports whether b is a surface of its own rather than a line of text:
// a picture, code or a card.
func isPlate(b richtext.Block) bool {
	form := formOf(b)
	return form == formPicture || form == formCode || form == formCard
}

// gapBetween is how far b stands from the block above it, in ems; besideCallout
// reports that a callout begins or ends between them, and goesOn that b goes on
// with a list begun before.
func gapBetween(above, b richtext.Block, besideCallout, goesOn bool) float64 {
	switch {
	case b.Kind.Level() > 0:
		return blockHeadGapEms
	case besideCallout:
		return blockPlateGapEms
	case above.Kind == richtext.Callout:
		return blockUnderHeadEms
	case isPlate(above) || isPlate(b):
		return blockPlateGapEms
	case b.Kind.Holds() && (goesOn || above.Kind.Holds() && above.Depth < b.Depth):
		return blockItemGapEms
	case above.Kind.Level() > 0:
		return blockUnderHeadEms
	}
	return blockGapEms
}

// SetPictureImage hands the editor the pixels of p, which it shows it by
// wherever the document does; nil takes them back, the picture showing its
// name.
func (e *BlockEditor) SetPictureImage(p richtext.Picture, img image.Image) {
	if sameImage(e.images[p.URL()], img) {
		return
	}
	if img == nil {
		delete(e.images, p.URL())
	} else {
		e.images[p.URL()] = img
	}
	for _, place := range e.places {
		if place.row == nil {
			continue
		}
		if o, ok := place.row.body.(*objectBody); ok && o.picture != nil && o.picture.pic.URL() == p.URL() {
			o.picture.setImage(img)
		}
	}
}

// InsertPicture puts p in place of the selection, on a line of its own,
// as one step of the history.
func (e *BlockEditor) InsertPicture(p richtext.Picture) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, at := e.doc.InsertPicture(start, end, p)
	e.edit(d, at)
}

// object reports whether block i is a picture or a thing, one rune that selects
// whole.
func (e *BlockEditor) object(i int) bool {
	f := formOf(e.places[i].block)
	return f == formPicture || f == formThing
}

// SelectedPicture is the picture the selection is, false where it is
// anything else.
func (e *BlockEditor) SelectedPicture() (richtext.Picture, bool) {
	start, end := e.Selection()
	if start.Block != end.Block || start.Offset != 0 || end.Offset != 1 {
		return richtext.Picture{}, false
	}
	return e.doc.Block(start.Block).Picture()
}

// RemovePictures takes the pictures drop reports out of the document,
// as one step of the history.
func (e *BlockEditor) RemovePictures(drop func(richtext.Picture) bool) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	d := e.doc.WithoutPictures(drop)
	if d.Equal(e.doc) {
		return
	}
	start, _ := e.Selection()
	e.edit(d, start)
}

// showPreedit splices the composing text into the caret's row.
func (e *BlockEditor) showPreedit() {
	if e.comp.on() {
		e.comp.at = e.caret.Offset
		e.refill(e.caret.Block)
	}
}

// dropPreedit forgets the composing text without showing so.
func (e *BlockEditor) dropPreedit() { e.comp, e.peCur = composing{}, -1 }

// clearPreedit drops the composing text.
func (e *BlockEditor) clearPreedit() {
	if !e.comp.on() {
		return
	}
	e.dropPreedit()
	e.refill(e.caret.Block)
}

// moveTo puts the caret at caret and the anchor at anchor.
func (e *BlockEditor) moveTo(caret, anchor richtext.Pos) { e.stand(caret, anchor, false) }

// stand puts the caret at caret and the anchor at anchor, with whole the blocks
// from one to the other picked.
func (e *BlockEditor) stand(caret, anchor richtext.Pos, whole bool) {
	e.clearPreedit()
	e.whole = whole
	e.caret, e.anchor = e.doc.Clamp(caret), e.doc.Clamp(anchor)
	e.typing = nil
	e.selectionMoved()
}

// selectionMoved shows the selection where it is now and tells
// OnSelectionChanged.
func (e *BlockEditor) selectionMoved() {
	e.markBlocks(e.Selection())
	e.respell()
	e.followBar()
	e.followOffer()
	if e.focused {
		e.blink.Restart()
	}
	e.revealCaret()
	e.Invalidate()
	if e.OnSelectionChanged != nil {
		e.OnSelectionChanged()
	}
}

// markBlocks shows the text from start to end selected, and no other, or the
// blocks picked.
func (e *BlockEditor) markBlocks(start, end richtext.Pos) {
	e.markPicked()
	from, to := start.Block, end.Block
	if start == end || e.whole {
		from, to = 0, -1
	}
	oldFrom, oldTo := e.markFrom, e.markTo
	e.markFrom, e.markTo = from, to
	for i := oldFrom; i <= min(oldTo, len(e.places)-1); i++ {
		if r := e.places[i].row; r != nil && (i < from || i > to) {
			r.body.mark(0, 0)
		}
	}
	for i := from; i <= to; i++ {
		if r := e.places[i].row; r != nil {
			r.body.mark(e.markedIn(i, start, end))
		}
	}
}

// markedIn is the part of block i from start to end takes in.
func (e *BlockEditor) markedIn(i int, start, end richtext.Pos) (from, to int) {
	to = len(e.runes(i))
	if i == start.Block {
		from = start.Offset
	}
	if i == end.Block {
		to = end.Offset
	}
	return from, to
}

// markRow shows the selection in the row just built for p.
func (e *BlockEditor) markRow(p *blockPlace) {
	i := slices.Index(e.places, p)
	if start, end := e.Selection(); !e.whole && start != end && i >= start.Block && i <= end.Block {
		p.row.body.mark(e.markedIn(i, start, end))
	}
}

// Reveal puts the caret at p and scrolls it into view, whatever has the
// keyboard.
func (e *BlockEditor) Reveal(p richtext.Pos) {
	e.pick(richtext.Range{Start: p, End: p})
}

// revealCaret scrolls the caret into view while there is one.
func (e *BlockEditor) revealCaret() {
	if e.focused {
		e.revealPlace()
	}
}

// revealPlace scrolls where the caret is into view, laying its block out first
// where it is not, whatever has the keyboard.
func (e *BlockEditor) revealPlace() {
	if p := e.places[e.caret.Block]; p.row == nil {
		RevealRect(p.Deferred, p.Bounds())
		return
	}
	if r, ok := e.caretRect(); ok {
		reveal(e, r, false)
	} else if x, top, h, ok := e.caretShown(); ok {
		reveal(e, render.Rect{X: x, Y: top, W: atScale(blockRuleMin), H: h}, false)
	}
}

// caretShown is where the caret stands, the composing text before it counted:
// its x, and its row's top and height; false where its block is not laid out.
func (e *BlockEditor) caretShown() (x, top, h int, ok bool) {
	r := e.places[e.caret.Block].row
	if r == nil {
		return 0, 0, 0, false
	}
	at := e.caret.Offset
	if e.comp.on() {
		at += max(e.peCur, 0)
	}
	x, top, h = r.body.caretAt(at)
	return x, top, h, true
}

// caretRect is the caret's rect, false while nothing has the keyboard
// or the input method hides it.
func (e *BlockEditor) caretRect() (render.Rect, bool) {
	if !e.focused || e.readOnly || e.whole || e.comp.on() && e.peCur < 0 {
		return render.Rect{}, false
	}
	x, top, h, ok := e.caretShown()
	if !ok {
		return render.Rect{}, false
	}
	return caretShapeRect(x, top, h, 0, false, e.style(e).CaretShape), true
}

// Paint draws the blocks and the caret.
func (e *BlockEditor) Paint(cv *render.Canvas) {
	e.composite.Paint(cv)
	if rect, ok := e.caretRect(); ok {
		v := e.style(e)
		cv.FillRect(rect, e.blink.Ink(caretColor(v, textInk(e.color, v))))
	}
	if e.handles.at >= 0 {
		PaintChild(cv, e.handles.row)
	}
	e.paintCells(cv)
	e.paintLanding(cv)
}

// Children are the blocks and the handles beside one.
func (e *BlockEditor) Children() []Widget { return e.AppendChildren(nil) }

// AppendChildren appends the blocks and the handles, matching Children.
func (e *BlockEditor) AppendChildren(buf []Widget) []Widget {
	if buf = e.composite.AppendChildren(buf); e.handles.at >= 0 {
		buf = append(buf, e.handles.row)
	}
	return buf
}

func (e *BlockEditor) appendStyleKids(buf []Widget) []Widget {
	if buf = e.composite.appendStyleKids(buf); e.handles.row != nil {
		buf = append(buf, e.handles.row)
	}
	return buf
}

// RestartBlink implements CaretBlinker.
func (e *BlockEditor) RestartBlink() { e.blink.Restart() }

// StopBlink implements CaretBlinker.
func (e *BlockEditor) StopBlink() { e.blink.Stop() }

func (e *BlockEditor) detach() {
	e.StopBlink()
	e.closeBar()
	e.closeOffer()
}

func (e *BlockEditor) repaintCaret() {
	if r, ok := e.caretRect(); ok {
		e.repaintRect(r)
	}
}

// Arrange lays the blocks out and keeps the caret in view.
func (e *BlockEditor) Arrange(r render.Rect) {
	e.composite.Arrange(r)
	if e.handles.drag != nil {
		e.aim()
	} else if e.handles.at >= 0 {
		e.besideBlock(e.handles.at)
	}
	e.revealCaret()
}

// HitTest takes every point inside the editor but a task's box: its blocks are
// its own.
func (e *BlockEditor) HitTest(p Point) Widget {
	if i := e.blockAt(p); i >= 0 {
		if r := e.places[i].row; r.marker != nil && r.marker.Visible() {
			for _, w := range [...]interface {
				Widget
				Boundser
				Visible() bool
			}{r.check, r.fold} {
				if w.Visible() && w.Bounds().Contains(p.X, p.Y) {
					return HitChild(w, p)
				}
			}
		}
	}
	return e.HitLeaf(e, p)
}

// blockAt is the block on show nearest p, up and down, -1 for none.
func (e *BlockEditor) blockAt(p Point) int {
	last := -1
	for i, place := range e.places {
		if place.row == nil || place.hidden {
			continue
		}
		last = i
		if b := place.Bounds(); p.Y < b.Y+b.H {
			break
		}
	}
	return last
}

// posAt is the place nearest p.
func (e *BlockEditor) posAt(p Point) richtext.Pos {
	i := e.blockAt(p)
	if i < 0 {
		return richtext.Pos{}
	}
	return e.snap(richtext.Pos{Block: i, Offset: e.places[i].row.body.runeAt(p)})
}

// SelectAll implements SelectAller.
func (e *BlockEditor) SelectAll() { e.moveTo(e.doc.End(), richtext.Pos{}) }

// SelectedText implements SelectedTexter: the selection as plain text.
func (e *BlockEditor) SelectedText() (string, bool) {
	start, end := e.Selection()
	if start == end {
		return "", false
	}
	return e.doc.Slice(start, end).Plain(), true
}

// style is the style text typed now takes.
func (e *BlockEditor) typingStyle() richtext.Style {
	if e.typing != nil {
		return *e.typing
	}
	start, _ := e.Selection()
	return e.doc.TypingStyle(start)
}

// Marks are the marks of the selection, or what typing takes with none.
func (e *BlockEditor) Marks() richtext.Marks {
	start, end := e.Selection()
	if start == end {
		return e.typingStyle().Marks
	}
	return e.doc.MarksIn(start, end)
}

// ToggleMarks sets m on the selection, or takes it off where all of it
// holds it; with nothing selected, on what is typed next.
func (e *BlockEditor) ToggleMarks(m richtext.Marks) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	if start == end {
		st := e.typingStyle()
		if e.Marks().Has(m) {
			st.Marks &^= m
		} else {
			st.Marks |= m
		}
		e.typing = &st
		if e.OnSelectionChanged != nil {
			e.OnSelectionChanged()
		}
		return
	}
	e.restyle(e.doc.ToggleMarks(start, end, m))
}

// Kind is the kind of every block the selection touches, false where
// they differ.
func (e *BlockEditor) Kind() (richtext.Kind, bool) {
	start, end := e.Selection()
	return e.doc.KindIn(start, end)
}

// ToggleKind makes the blocks the selection touches blocks of kind k,
// or paragraphs where every one is one already.
func (e *BlockEditor) ToggleKind(k richtext.Kind) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	e.restyle(e.doc.ToggleKind(start, end, k))
}

// setKind makes the blocks the selection touches blocks of kind k.
func (e *BlockEditor) setKind(k richtext.Kind) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	e.restyle(e.doc.SetKind(start, end, k))
}

// Quoted reports whether every block the selection touches lies in a quote.
func (e *BlockEditor) Quoted() bool { return e.doc.QuotedIn(e.Selection()) }

// ToggleQuote quotes the blocks the selection touches, or takes them out of
// their quotes where every one lies in one.
func (e *BlockEditor) ToggleQuote() {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	e.restyle(e.doc.ToggleQuote(e.Selection()))
}

// outdent takes the block at is in out of its list or its quotes, reporting
// false for a paragraph in none.
func (e *BlockEditor) outdent(at richtext.Pos) bool {
	d, ok := e.doc.Outdent(at)
	if ok {
		e.restyle(d)
	}
	return ok
}

// Link is the link of the selection's start or of the caret; false for
// none.
func (e *BlockEditor) Link() (richtext.Link, bool) {
	start, _ := e.Selection()
	l, _, _, ok := e.doc.LinkAt(start)
	return l, ok
}

// SetLink links the selection to l, or, with nothing selected, the
// link the caret is in, or inserts l's address linked to itself; the
// zero Link unlinks.
func (e *BlockEditor) SetLink(l richtext.Link) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	if start != end {
		e.restyle(e.doc.SetLink(start, end, l))
		return
	}
	if _, from, to, ok := e.doc.LinkAt(start); ok {
		e.restyle(e.doc.SetLink(from, to, l))
		return
	}
	if l.IsZero() {
		return
	}
	st := e.typingStyle()
	st.Link = l
	d, at := e.doc.InsertText(start, end, l.Shown(), st)
	e.edit(d, at)
}

// SetTags has the words that find gives of the text of a block show on a tinted
// plate. Code, links and pictures stand as richtext.ObjectRune
// in that text.
func (e *BlockEditor) SetTags(find func(text string) []RuneRange) {
	e.findTags = find
	for i := range e.places {
		e.refill(i)
	}
}

func (e *BlockEditor) tagsIn(spans []richtext.Span) []RuneRange {
	if e.findTags == nil {
		return nil
	}
	var text strings.Builder
	for _, sp := range spans {
		if sp.Style.Link.IsZero() && !sp.Style.Marks.Has(richtext.Monospace) {
			text.WriteString(sp.Text)
			continue
		}
		for range sp.Text {
			text.WriteRune(richtext.ObjectRune)
		}
	}
	return e.findTags(text.String())
}

// SetLinkIcons has every link that icon has one for show as a chip with it, a
// new one for each. Links it returns nil for show as text.
func (e *BlockEditor) SetLinkIcons(icon func(richtext.Link) *Icon) {
	e.linkIcon = icon
	for i := range e.places {
		e.refill(i)
	}
}

// InsertLink puts text linked to l in place of the selection, as one step of
// the history.
func (e *BlockEditor) InsertLink(l richtext.Link, text string) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	st := e.typingStyle()
	st.Link = l
	start, end := e.Selection()
	d, at := e.doc.InsertText(start, end, text, st)
	e.edit(d, at)
}

// SetLinkText puts text in place of the address of every link to l that shows
// it, as a title found for a link pasted does, and reports whether there was
// one. The caret stays in the text it is in.
func (e *BlockEditor) SetLinkText(l richtext.Link, text string) bool {
	d, moved := e.doc.RenameLink(l, text, e.caret)
	if d.Equal(e.doc) {
		return false
	}
	e.clearPreedit()
	e.edit(d, moved)
	return true
}

// ShowCard shows the link that the paragraph with the caret is all of as a card,
// and returns the link it is then, false where there is no such paragraph.
func (e *BlockEditor) ShowCard() (richtext.Link, bool) {
	if _, ok := e.doc.Block(e.caret.Block).LinkAlone(); !ok {
		return richtext.Link{}, false
	}
	if _, ok := e.doc.Block(e.caret.Block).Card(); !ok {
		e.clearPreedit()
		e.restyle(e.doc.Carded(e.caret.Block))
	}
	return e.doc.Block(e.caret.Block).Card()
}

// CaretBlock is the block the caret is in, and whether it stands at its end.
func (e *BlockEditor) CaretBlock() (b richtext.Block, atEnd bool) {
	return e.doc.Block(e.caret.Block), e.caret == e.anchor && e.caret.Offset == len(e.runes(e.caret.Block))
}

// LinkBlock links the whole text of the first block that is reports to l, or
// unlinks it for the zero Link, as one step of the history, and reports whether
// there was one. The caret stays where it is.
func (e *BlockEditor) LinkBlock(is func(richtext.Block) bool, l richtext.Link) bool {
	for i, p := range e.places {
		if !is(p.block) {
			continue
		}
		e.clearPreedit()
		e.restyle(e.doc.SetLink(richtext.Pos{Block: i}, richtext.Pos{Block: i, Offset: len(p.runes())}, l))
		return true
	}
	return false
}

// Insert implements TextInserter: s replaces the selection as plain
// text in the style typing takes, one step of the history.
func (e *BlockEditor) Insert(s string) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, at := e.doc.InsertText(start, end, s, e.typingStyle())
	e.edit(d, at)
}

// InsertDocument puts frag in place of the selection, its formatting
// and all, as one step of the history.
func (e *BlockEditor) InsertDocument(frag richtext.Doc) {
	if !e.editable() {
		return
	}
	e.clearPreedit()
	start, end := e.Selection()
	d, at := e.doc.Replace(start, end, frag)
	e.edit(d, at)
}
