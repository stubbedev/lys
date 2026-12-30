package launcher

import (
	"context"
	"errors"
	"image"
	"log"
	"math"
	"sync/atomic"
	"time"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/shell/launcherview"
	"github.com/stubbedev/lys/desktop/shell/preview"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	engine "github.com/stubbedev/lys/shell/service/launcher"
	"github.com/stubbedev/lys/shell/service/launcher/conversation"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	// previewWidth is the pane's width, in logical pixels at scale 1.
	previewWidth = 360
	// previewMinRows is the least the list area is tall beside a preview:
	// a pane one row high shows nothing.
	previewMinRows = 7
	// heroIconSize is the summary's picture, in logical pixels at scale 1.
	heroIconSize = 72
	// previewPad is the pane's padding, and previewTextH the height a
	// file's text shows in, in logical pixels at scale 1.
	previewPad = 12
	factDotPx  = 8
	// noteLines is how much of a note shows.
	noteLines    = 6
	previewTextH = 260
)

// levelTimeout bounds a dragged level's write to the service behind it.
const levelTimeout = 5 * time.Second

// previewSettle is how long the selection must rest before its preview
// loads: arrowing through a list reads no files and captures no windows.
const previewSettle = 40 * time.Millisecond

// previewPane is the side pane every kind of session shows its selected
// row in: a file as Quick Look shows it, a picture, text, the facts that
// describe the row, or, with nothing to load, the row's own summary. It
// is built once; showing another row rebinds its widgets.
type previewPane struct {
	box     *paneBox
	title   *widget.Label
	note    *widget.Label
	file    *preview.View
	image   *widget.Image
	code    *widgets.CodeView
	lines   *matchedLines
	facts   *widget.Box
	rows    []factRow
	summary *rowSummary
	chat    *chatTranscript
	font    render.Font
	// level is the slider a row's level shows in, built the first time a
	// row has one; setLevel applies what it is dragged to.
	level    *widgets.DebouncedSlider
	setLevel func(ctx context.Context, percent float64) error
	loop     widgets.Loop
	// sources are what the file shown loads through: the session's.
	sources atomic.Pointer[preview.Sources]
	// shown is the picture the image widget holds.
	shown image.Image
	// dotPx is the size of a fact's color.
	dotPx int
	// width is the pane's width in pixels at the session's scale.
	width int
}

// paneBox is the pane's column, height tall whatever it shows: what is
// previewed never resizes the panel around it.
type paneBox struct {
	*widget.Box
	height int
}

// Measure is the content's width and the fixed height.
func (b *paneBox) Measure(axis widget.Axis, forSize int) widget.Sizes {
	if axis == widget.Column {
		return widget.FixedSizes(b.height)
	}
	return b.Box.Measure(axis, forSize)
}

// factRow is one labelled line under the content.
type factRow struct {
	box   *widget.Box
	label *widget.Label
	// color is filled with that of what value names.
	color  *widget.Box
	filled render.Color
	value  *widget.Label
}

// newPreviewPane is the preview beside the list, in d's font and typing
// files by d's mimetype database, its work posted through d's Invoke and
// run by spawn.
func newPreviewPane(d Deps, px func(int) int, spawn func(func())) *previewPane {
	font, invoke := d.Font, d.Invoke
	p := &previewPane{
		box: &paneBox{Box: widget.NewBox(widget.Column, 0, px(previewPad))}, font: font, width: px(previewWidth), dotPx: px(factDotPx),
		loop: widgets.Loop{Invoke: invoke, Clock: paneClock{now: d.Now, after: d.After}},
	}
	p.box.AddClass("launcher-preview")
	p.box.SetInlineStyle(styling.WidthStyle(p.width))
	inner := p.width - 2*px(previewPad) - 4*widget.Current().Padding
	file, err := preview.New(preview.Config{
		Font: font, Class: "launcher-preview-file", Image: image.Pt(inner, inner*3/4), Text: image.Pt(inner, px(previewTextH)),
		IconPx: px(heroIconSize), NameChars: 28, MIME: d.MIME, Invoke: invoke, Spawn: spawn,
		Load: func(ctx context.Context, req preview.Request) preview.Content {
			return preview.Load(ctx, *p.sources.Load(), req)
		},
	})
	if err != nil {
		panic(err)
	}
	p.file = file
	p.image = widget.NewImage(nil)
	p.image.SetScale(widget.ImageFit)
	p.image.AddClass("launcher-preview-image")
	p.code = widgets.NewCodeView(font, launcherview.SmallPx())
	p.lines = newMatchedLines(font, px)
	p.facts = widget.NewBox(widget.Column, px(4), 0)
	p.facts.AddClass("launcher-preview-facts")
	p.summary = newRowSummary(font, px)
	p.title = newPaneTitle(font)
	p.box.Append(p.title, false)
	p.note = widget.NewLabel(widget.TextFace{Font: font, Px: launcherview.SmallPx()}, "", 0)
	p.note.SetWrap(true)
	p.note.SetEllipsize(widget.EllipsizeEnd)
	p.note.SetMaxLines(noteLines)
	p.note.SetMargin(render.Insets{Top: px(4), Bottom: px(8)})
	p.box.Append(p.note, false)
	p.box.Append(p.file.Root(), false)
	p.box.Append(p.image, true)
	p.box.Append(p.code, true)
	p.chat = newTranscript(d, px, spawn, copyTo(d.Copy))
	p.box.Append(p.chat.View.Widget(), true)
	p.box.Append(p.lines.box, false)
	p.box.Append(p.facts, false)
	p.box.Append(p.summary.box, false)
	p.show(engine.Preview{}, engine.PreviewContent{}, nil)
	p.box.SetVisible(false)
	return p
}

// showFile shows the file at path as Quick Look does, loaded through
// sources.
func (p *previewPane) showFile(path string, sources preview.Sources) {
	p.sources.Store(&sources)
	p.closeChat()
	p.showLevel(nil)
	p.showHead("", "")
	p.image.SetVisible(false)
	p.code.SetVisible(false)
	p.lines.show(nil)
	p.showFacts(nil)
	p.summary.box.SetVisible(false)
	p.file.Root().SetVisible(true)
	p.file.Show(path)
}

// showChat shows the conversation chat makes, with facts under it, its
// pictures loaded through sources.
func (p *previewPane) showChat(ctx context.Context, facts []engine.PreviewFact, chat func() conversation.Conversation, sources preview.Sources) {
	p.show(engine.Preview{Facts: facts}, engine.PreviewContent{}, nil)
	p.chat.View.Scroll().SetVisible(true)
	p.chat.follow(ctx, sources, chat, func(func()) func() { return func() {} })
}

// closeChat lets go of the conversation shown.
func (p *previewPane) closeChat() {
	p.chat.leave()
	p.chat.View.Scroll().SetVisible(false)
}

// show binds what says says of a row, its title, note and facts, and its loaded content: an image, text, or the
// lines of a document that matched; err shows the facts alone. It reports whether the pane shows anything, so the caller can
// fall back to the row's summary.
func (p *previewPane) show(says engine.Preview, c engine.PreviewContent, err error) bool {
	if p.file.Root().Visible() {
		p.file.Close()
		p.file.Root().SetVisible(false)
	}
	p.closeChat()
	var img image.Image
	text := ""
	var lines []engine.PreviewLine
	if err == nil {
		img, text, lines = c.Image, c.Text, c.Lines
	}
	p.showHead(says.Title, says.Note)
	p.image.SetVisible(img != nil)
	if img != nil && img != p.shown {
		p.shown = img
		p.image.SetImage(img)
	}
	p.code.SetVisible(text != "")
	if text != "" && text != p.code.Text() {
		p.code.SetText(text, "")
	}
	shown := p.lines.show(lines)
	p.showFacts(says.Facts)
	p.showLevel(nil)
	p.summary.box.SetVisible(false)
	return img != nil || text != "" || shown || says.Note != "" || len(says.Facts) > 0
}

// showLevel shows level as a slider under the facts, or hides the slider
// for nil. It reports whether it shows one.
func (p *previewPane) showLevel(level *engine.PreviewLevel) bool {
	if level == nil {
		if p.level != nil {
			p.level.SetVisible(false)
		}
		return false
	}
	if p.level == nil {
		p.level = widgets.NewDebouncedSlider(level.Percent, widget.TextFace{Font: p.font, Px: launcherview.SmallPx()}, p.loop)
		p.level.AddClass("launcher-preview-level")
		p.level.Write = func(percent float64) func() {
			set := p.setLevel
			return func() {
				ctx, cancel := context.WithTimeout(context.Background(), levelTimeout)
				defer cancel()
				if err := set(ctx, percent); err != nil {
					log.Printf("launcher: set a level to %.0f%%: %v", percent, err)
				}
			}
		}
		p.box.Append(p.level, false)
	}
	p.setLevel = level.Set
	p.level.Reset(level.Percent)
	p.level.SetVisible(true)
	return true
}

// paneClock is the session's clock as a slider throttles by it.
type paneClock struct {
	now   func() time.Time
	after func(time.Duration, func()) func()
}

func (c paneClock) Now() time.Time { return c.now() }

func (c paneClock) AfterFunc(d time.Duration, fn func()) func() bool {
	stop := c.after(d, fn)
	return func() bool {
		stop()
		return true
	}
}

func (p *previewPane) showHead(title, note string) {
	p.title.SetText(title)
	p.title.SetVisible(title != "")
	p.note.SetText(note)
	p.note.SetVisible(note != "")
}

// showFacts binds facts to the pooled rows, growing the pool only past
// the most facts any row had.
func (p *previewPane) showFacts(facts []engine.PreviewFact) {
	for len(p.rows) < len(facts) {
		r := factRow{box: widget.NewBox(widget.Row, 8, 0)}
		r.label = widget.NewLabel(widget.TextFace{Font: p.font, Px: launcherview.SmallPx()}, "", 0)
		r.label.AddClass("launcher-preview-fact-label", css.DimLabel)
		r.value = widget.NewLabel(widget.TextFace{Font: p.font, Px: launcherview.SmallPx()}, "", 0)
		r.value.AddClass("launcher-preview-fact-value")
		r.value.SetWrap(true)
		r.color = widget.NewBox(widget.Row, 0, 0)
		r.color.AddClass("launcher-preview-fact-color")
		r.color.SetSizeRequest(p.dotPx, p.dotPx)
		r.box.AppendAligned(r.label, false, widget.AlignStart)
		r.box.AppendAligned(r.color, false, widget.AlignCenter)
		r.box.Append(r.value, true)
		p.facts.Append(r.box, false)
		p.rows = append(p.rows, r)
	}
	for i := range p.rows {
		r := &p.rows[i]
		r.box.SetVisible(i < len(facts))
		if i < len(facts) {
			r.label.SetText(facts[i].Label)
			r.value.SetText(facts[i].Value)
			r.value.SetClass(css.Error, facts[i].Alert)
			r.color.SetVisible(facts[i].Color != 0)
			if c := facts[i].Color; c != 0 && c != r.filled {
				r.filled = c
				r.color.SetInlineStyle("background-color: " + widgets.HexColor(c) + ";")
			}
		}
	}
	p.facts.SetVisible(len(facts) > 0)
}

// showSummary shows what a row says of itself, in place of content.
func (p *previewPane) showSummary(bind func(*launcherview.AsyncIcon, string), says rowSays) {
	p.show(engine.Preview{}, engine.PreviewContent{}, nil)
	p.summary.box.SetVisible(true)
	p.summary.show(bind, says)
}

// rowSays is what a row says of itself: the icon or the glyph it is
// pictured by, its title and its subtitle.
type rowSays struct {
	tint                         render.Color
	icon, glyph, title, subtitle string
}

// rowSummary is the pane for a row with nothing to load: its picture
// large, its title and its subtitle.
type rowSummary struct {
	box      *widget.Box
	icon     *launcherview.AsyncIcon
	glyph    *widget.Label
	title    *widget.Label
	subtitle *widget.Label
}

// newPaneTitle is the name of what the pane shows.
func newPaneTitle(font render.Font) *widget.Label {
	l := widget.NewLabel(widget.TextFace{Font: font, Px: math.Round(launcherview.FontPx() * 1.15)}, "", 0)
	l.AddClass("launcher-preview-title")
	l.SetWrap(true)
	return l
}

func newRowSummary(font render.Font, px func(int) int) *rowSummary {
	s := &rowSummary{box: widget.NewBox(widget.Column, px(8), 0)}
	s.box.AddClass("launcher-preview-summary")
	s.box.SetPadding(render.Insets{Top: px(24)})
	s.icon = launcherview.NewAsyncIcon(px(heroIconSize), "launcher-preview-icon")
	s.box.AppendAligned(s.icon.Slot, false, widget.AlignCenter)
	s.glyph = widget.NewLabel(widget.TextFace{Font: font, Px: float64(px(heroIconSize)) * launcherview.GlyphFontFactor}, "", 0)
	s.box.AppendAligned(s.glyph, false, widget.AlignCenter)
	s.title = newPaneTitle(font)
	s.title.SetAlignment(render.AlignCenter)
	s.box.Append(s.title, false)
	s.subtitle = widget.NewLabel(widget.TextFace{Font: font, Px: launcherview.SmallPx()}, "", 0)
	s.subtitle.AddClass(css.DimLabel)
	s.subtitle.SetWrap(true)
	s.subtitle.SetAlignment(render.AlignCenter)
	s.box.Append(s.subtitle, false)
	return s
}

func (s *rowSummary) show(bind func(*launcherview.AsyncIcon, string), says rowSays) {
	s.glyph.SetVisible(says.glyph != "")
	s.glyph.SetText(says.glyph)
	s.icon.Slot.SetVisible(says.glyph == "")
	if says.glyph == "" {
		s.icon.SetTint(says.tint)
		bind(s.icon, says.icon)
	}
	s.title.SetText(says.title)
	s.subtitle.SetText(says.subtitle)
	s.subtitle.SetVisible(says.subtitle != "")
}

// previewLoader waits for the selection to rest and loads the selected
// row's preview off the UI loop. Starting another row drops the last
// one's wait and load, so only the row the selection rests on loads.
type previewLoader struct {
	after   func(time.Duration, func()) func()
	spawn   func(func())
	invoke  func(func())
	sources preview.Sources
	// stopWait and stopLoad end the current row's wait and load.
	stopWait func()
	stopLoad context.CancelFunc
	// loads counts the previews loaded: the reads and captures asked for.
	loads int
	// shown is the pane a file was last shown in.
	shown *previewPane
	// release lets go of the file a Preview.File made, nil for none.
	release func()
}

// newPreviewLoader loads previews on goroutines spawn starts, a file
// through sources.
func newPreviewLoader(d Deps, spawn func(func()), sources preview.Sources) *previewLoader {
	return &previewLoader{after: d.After, spawn: spawn, invoke: d.Invoke, sources: sources}
}

// start drops the last row's wait and load, and returns the context the
// next row loads under.
func (l *previewLoader) start(parent context.Context) context.Context {
	l.stop()
	ctx, cancel := context.WithCancel(parent)
	l.stopLoad = cancel
	return ctx
}

// stop drops the current row's wait and load.
func (l *previewLoader) stop() {
	l.hurry()
	if l.stopLoad != nil {
		l.stopLoad()
		l.stopLoad = nil
	}
}

// close drops the current row's wait and load, and closes the file
// shown, which lets go of what it holds: the session is over.
func (l *previewLoader) close() {
	l.stop()
	l.letGo()
	if l.shown != nil {
		l.shown.file.Close()
		l.shown = nil
	}
}

// settle runs fn once the selection has rested.
func (l *previewLoader) settle(fn func()) { l.stopWait = l.after(previewSettle, fn) }

// hurry ends the current row's wait, its load left running: the caller
// loads the row now, as Quick Look does the row it moves to.
func (l *previewLoader) hurry() {
	if l.stopWait != nil {
		l.stopWait()
		l.stopWait = nil
	}
}

// letGo releases the file a Preview.File made for the pane, if any.
func (l *previewLoader) letGo() {
	if l.release != nil {
		l.release()
		l.release = nil
	}
}

// makeFile makes p's file off the loop and shows it in pane as a file,
// unless ctx ended first, when it lets go of it; a failure shows the
// facts alone and is logged.
func (l *previewLoader) makeFile(ctx context.Context, pane *previewPane, p engine.Preview, done func(engine.PreviewContent, error)) {
	l.spawn(func() {
		path, release, err := p.File(ctx)
		l.invoke(func() {
			if ctx.Err() != nil {
				if err == nil {
					release()
				}
				return
			}
			if err != nil {
				log.Printf("launcher: preview: %v", err)
				done(engine.PreviewContent{}, err)
				return
			}
			l.letGo()
			l.release, l.shown = release, pane
			pane.showFile(path, l.sources)
		})
	})
}

// fetch shows p in pane: a file at once, as Quick Look does, which
// loads itself; anything else loaded off the loop, on a goroutine spawn
// starts, and handed to done on the loop, unless ctx ended first.
// Nothing to load is no failure; anything else is logged and handed on,
// so the pane shows what it still can.
func (l *previewLoader) fetch(ctx context.Context, pane *previewPane, p engine.Preview, done func(engine.PreviewContent, error)) {
	l.loads++
	if p.Path != "" {
		l.letGo()
		l.shown = pane
		pane.showFile(p.Path, l.sources)
		return
	}
	if p.Chat != nil {
		pane.showChat(ctx, p.Facts, p.Chat, l.sources)
		return
	}
	if p.File != nil {
		l.makeFile(ctx, pane, p, done)
		return
	}
	if p.Stream != nil {
		newest := feed.NewLatest(l.invoke, func(c engine.PreviewContent) {
			if ctx.Err() == nil {
				done(c, nil)
			}
		})
		l.spawn(func() {
			err := p.Stream(ctx, newest.Give)
			if err != nil && !errors.Is(err, engine.ErrNoPreview) && !errors.Is(err, context.Canceled) {
				log.Printf("launcher: preview: %v", err)
			}
		})
		return
	}
	l.spawn(func() {
		content, err := engine.LoadPreview(ctx, p)
		l.invoke(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil && !errors.Is(err, engine.ErrNoPreview) {
				log.Printf("launcher: preview: %v", err)
			}
			done(content, err)
		})
	})
}
