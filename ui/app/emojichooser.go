package app

import (
	"time"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/anim"
	"github.com/stubbedev/lys/ui/internal/emoji"
	"github.com/stubbedev/lys/ui/internal/sysfont"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The emoji chooser (#92): a popover over the internal/emoji table -
// category sections in a scrollable grid, a search field over the
// names and keywords, and a click picking the emoji. GTK binds it on
// ctrl+period; lys-ui leaves the binding to the app (an accel or OnKey)
// and wires the insertion target with EmojiChooserForEntry.

// emojiFace resolves an emoji-capable face: an emoji family from the
// system font configuration, else the UI face (the picker still
// inserts real emoji; the display falls back to whatever the system
// can shape).
func emojiFace(sizePx float64) render.Font {
	for _, family := range []string{"Noto Color Emoji", "emoji", "EmojiOne"} {
		if tf, err := sysfont.Best(family, sizePx); err == nil {
			return tf
		}
	}
	tf, err := sysfont.UI()
	if err != nil {
		return nil
	}
	return tf
}

// EmojiChooser opens the emoji picker beside anchor on host: categories in a
// scrollable grid, a search field, and OnPick receiving the chosen
// emoji string exactly once (the popover closes with the pick).
func (a *Application) EmojiChooser(host Host, anchor widget.Boundser, onPick func(emoji string)) (*Popover, error) {
	face := a.resolveFace(nil)
	if face == nil {
		return nil, ErrNoDialogFace
	}
	glyph := emojiFace(emojiPx)
	if glyph == nil {
		glyph = face
	}

	var pop *Popover
	pick := func(e string) {
		if pop != nil {
			pop.Dismiss()
		}
		if onPick != nil {
			onPick(e)
		}
	}
	var err error
	pop, err = a.OpenPopover(host, PopoverConfig{
		Anchor:    anchor,
		Content:   newEmojiPicker(face, glyph, pick),
		MaxHeight: 320,
	})
	return pop, err
}

// emojiPx is an emoji's size in the chooser, emojiPerLine the most in a line,
// emojiGap the room between them, emojiHeight the most they take before they
// scroll, and emojiMatches the most a search finds.
const (
	emojiPx      = 18
	emojiPerLine = 9
	emojiGap     = 4
	emojiHeight  = 260
	emojiMatches = 200
)

// emojiPicker is the chooser's content: the search over the categories, or
// over what it finds.
type emojiPicker struct {
	*widget.Box
	search     *widget.SearchEntry
	categories *widget.Scroll
	found      *widget.KeyedRows[emoji.Emoji, string]
	grid       *widget.GridView
}

// newEmojiPicker paints the emoji with glyph and all else with face; pick
// takes the one chosen. It opens on the first category, which is taller than
// emojiHeight, and each frame then adds one more below what shows, no wider
// than it opened.
func newEmojiPicker(face, glyph render.Font, pick func(emoji string)) *emojiPicker {
	p := &emojiPicker{Box: widget.NewBox(widget.Column, 8, 10)}
	shown := func(e emoji.Emoji) *widget.Label {
		l := widget.NewLabel(widget.TextFace{Font: glyph, Px: emojiPx}, e.Glyph, 0)
		l.SetAlignment(render.AlignCenter)
		return l
	}
	button := func(e emoji.Emoji) *widget.Button {
		btn := widget.NewButton(shown(e), 6, 2)
		btn.OnClick = func() { pick(e.Glyph) }
		return btn
	}
	sections := widget.NewBox(widget.Column, 6, 0)
	section := func(cat emoji.Category) {
		name := widget.NewLabel(widget.TextFace{Font: face, Px: 12}, cat.Name, 0)
		name.AddClass(css.DimLabel)
		sections.Append(name, false)
		flow := widget.NewFlowBox(emojiGap, emojiGap)
		flow.SetSelectionMode(widget.SelectionNone)
		flow.SetMaxChildrenPerLine(emojiPerLine)
		for _, e := range cat.Items {
			flow.Append(button(e))
		}
		sections.Append(flow, false)
	}
	categories := emoji.Categories()
	section(categories[0])
	later := categories[1:]
	anim.Drive(p, func(time.Time) bool {
		width := sections.Bounds().W
		sections.SetSizeRequest(width, 0)
		sections.SetMaximumSize(width, 0)
		section(later[0])
		later = later[1:]
		return len(later) > 0
	})
	cell := widget.SizeWithin(button(categories[0].Items[0]), widget.Size{W: emojiHeight, H: emojiHeight})
	p.categories = widget.NewScroll(sections)
	p.categories.SetMaxContentHeight(emojiHeight)

	p.found, p.grid = widget.NewKeyedGrid(widget.KeyedBy(func(e emoji.Emoji) string { return e.Glyph }),
		func(e emoji.Emoji) widget.Widget { return shown(e) }, cell.W, cell.H)
	p.grid.SetMaxColumns(emojiPerLine)
	p.grid.SetColumnSpacing(emojiGap)
	p.grid.SetRowSpacing(emojiGap)
	p.grid.SetSelectionMode(widget.SelectionNone)
	p.grid.SetSingleClickActivate(true)
	p.grid.SetMaxHeight(emojiHeight)
	p.grid.OnActivate = func(i int) {
		if e, ok := p.found.At(i); ok {
			pick(e.Glyph)
		}
	}
	p.grid.SetVisible(false)

	p.search = widget.NewSearchEntry(widget.TextFace{Font: face, Px: 13}, "search emoji")
	p.search.SetDelay(0)
	p.search.OnSearchChanged = p.show

	p.Append(p.search.Entry, false)
	p.Append(p.categories, true)
	p.Append(p.grid, true)
	return p
}

// show shows what query finds, the categories for none.
func (p *emojiPicker) show(query string) {
	p.categories.SetVisible(query == "")
	p.grid.SetVisible(query != "")
	if query == "" {
		return
	}
	p.found.Become(emoji.Matches(query, emojiMatches))
	p.grid.SetAxisOffset(widget.Column, 0)
}

// EmojiInserter is the insertion half an emoji target offers: Entry
// and TextArea both implement it (Insert at the caret).
type EmojiInserter interface {
	widget.Boundser
	Insert(s string)
}

// EmojiChooserForEntry opens the picker beside target on host and inserts the
// chosen emoji into target at its caret - the ctrl+period flow. The
// binding itself stays the app's (an accel); this is the handler.
func (a *Application) EmojiChooserForEntry(host Host, target EmojiInserter) (*Popover, error) {
	return a.EmojiChooser(host, target, func(e string) { target.Insert(e) })
}
