package preview

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"log"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/pagetext"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/ui/widget"
)

// textState is how far the text in the picture shown was read.
type textState uint8

const (
	textUnread textState = iota
	textReading
	textRead
)

// liveText makes the text in the picture shown selectable, as macOS's
// Live Text does: nothing is read as the picture opens; the first press
// on it, Select All or the find bar has the host read its text off the
// loop, and once read, a drag starting on text selects it, which the
// window copies, a right click on it opens the text menu, and a search
// marks its matches. A picture whose text cannot be read, or that holds
// none, shows and pans as any other. The picture read is page 0 of its
// reading.
type liveText struct {
	*reading
	root          *widget.Overlay
	layer         *pictureText
	picture       *widget.ImageView
	invoke, spawn func(func())
	// reader reads the text of the picture shown, nil while what shows
	// offers none; stored is how its file turns it, shown its size so
	// turned, and size the size in pixels of the picture the text was
	// read off, shown until it is.
	reader func(context.Context) (dochelper.ImageText, error)
	stored exif.Orientation
	shown  image.Point
	size   image.Point
	state  textState
	cancel context.CancelFunc
	// gen counts the pictures offered, so a reading of another lands
	// nowhere; selectAll is Select All asked before the text was read.
	gen       uint64
	selectAll bool
}

func newLiveText(font render.Font, picture *widget.ImageView, invoke, spawn func(func())) *liveText {
	l := &liveText{picture: picture, invoke: invoke, spawn: spawn}
	l.reading = newReading(font, l, l.invalidate, invoke, spawn)
	l.layer = newPictureText(l, font)
	l.root = widget.NewOverlay()
	l.root.Append(l.layer)
	l.root.AppendAligned(l.find.bar, widget.AlignEnd, widget.AlignStart)
	return l
}

// offer lets the text of the picture shown, of size shown as its file
// turns it with stored, be read through reader once it is asked for.
func (l *liveText) offer(reader func(context.Context) (dochelper.ImageText, error), stored exif.Orientation, shown image.Point) {
	l.clear()
	l.reader, l.stored, l.shown, l.size = reader, stored, shown, shown
}

// clear forgets the picture offered: a reading under way gives up, and
// what was read, selected and searched goes.
func (l *liveText) clear() {
	if l.cancel != nil {
		l.cancel()
		l.cancel = nil
	}
	l.gen++
	l.reader, l.state, l.selectAll = nil, textUnread, false
	l.reset()
}

// offered reports a picture showing whose text can be read.
func (l *liveText) offered() bool { return l.reader != nil }

// request reads the text of the picture offered off the loop, unless it
// was asked for already.
func (l *liveText) request() {
	if l.reader == nil || l.state != textUnread {
		return
	}
	l.state = textReading
	ctx, cancel := context.WithCancel(context.Background())
	l.cancel = cancel
	gen, reader := l.gen, l.reader
	l.spawn(func() {
		t, err := reader(ctx)
		l.invoke(func() { l.land(gen, t, err) })
	})
}

// land keeps the text read, unless another picture shows meanwhile. A
// reading that failed leaves the picture with no text.
func (l *liveText) land(gen uint64, t dochelper.ImageText, err error) {
	if gen != l.gen {
		return
	}
	l.cancel()
	l.cancel, l.state = nil, textRead
	if err != nil {
		log.Printf("preview: reading the text in the picture shown: %v", err)
		return
	}
	l.size = t.Size
	l.keepRead(0, pageRead{text: pagetext.New(t.Text)})
	if l.selectAll {
		l.selectAll = false
		l.reading.selectAll(0)
	}
}

// selectEverything selects all the text read, once it is.
func (l *liveText) selectEverything() {
	l.request()
	if l.state != textRead {
		l.selectAll = true
		return
	}
	l.reading.selectAll(0)
}

func (l *liveText) invalidate(int) { l.layer.Invalidate() }

// Pages is 1 while a picture whose text can be read shows: the page its
// text is read off.
func (l *liveText) Pages() int {
	if l.offered() {
		return 1
	}
	return 0
}

func (l *liveText) topPage() int { return 0 }

func (l *liveText) showAt(int, float64) {}

func (l *liveText) source() pageSource { return pictureSource{page: l.read[0].text} }

// pictureSource is the text read off a picture, a page of no links.
type pictureSource struct{ page pagetext.Page }

func (s pictureSource) text(int) pagetext.Page { return s.page }

func (pictureSource) links(int) []dochelper.Link { return nil }

// turned is how the view turns the picture past what its file says.
func (l *liveText) turned() exif.Orientation { return l.stored.Inverse().Then(l.picture.Orientation()) }

// viewAt is the logical point the point x, y of the picture read
// shows at.
func (l *liveText) viewAt(x, y float64) (float64, float64) {
	w, h := float64(l.shown.X), float64(l.shown.Y)
	sx, sy := l.turned().Shown(float64(x*w)/float64(l.size.X), float64(y*h)/float64(l.size.Y), w, h)
	return l.picture.ViewAt(sx, sy)
}

// pageAt is the point of the picture read the logical point at shows.
func (l *liveText) pageAt(at widget.Point) (float64, float64) {
	t := l.turned()
	w, h := t.Size(l.shown.X, l.shown.Y)
	sx, sy := l.picture.PictureAt(at)
	x, y := t.Inverse().Shown(sx, sy, float64(w), float64(h))
	return float64(x*float64(l.size.X)) / float64(l.shown.X), float64(y*float64(l.size.Y)) / float64(l.shown.Y)
}

// overText reports the point x, y of the picture read lying on a
// character read off it.
func (l *liveText) overText(x, y float64) bool {
	return pagetext.Cursor(l.read[0].text, nil, x, y) == xcursor.ShapeText
}

// pictureText shows the picture with its text's selection and search
// matches marked over it, shown while the picture offers its text. It
// takes the pointer over the picture: a press asks for the text, one on text
// selects it as it drags, one elsewhere pans; the wheel, pinches and
// keys go on to the picture as they would without it.
type pictureText struct {
	widget.Base
	l    *liveText
	font render.Font
	kids [1]widget.Widget
	// cursor is the pointer's shape over the text where it hovers, ""
	// off it; panning is a press that landed off the text, pressing one
	// held.
	cursor   string
	panning  bool
	pressing bool
}

func newPictureText(l *liveText, font render.Font) *pictureText {
	s := &pictureText{Base: widget.NewBase(), l: l, font: font}
	s.kids[0] = l.picture
	s.SetOnPointer(s.menu)
	return s
}

// menu opens the text menu for a right click on the text read, or with
// text selected, asking for the text first; any other press goes on.
func (s *pictureText) menu(e widget.PointerEvent) bool {
	if e.Button != evdev.BTNRight || !s.l.offered() {
		return false
	}
	s.l.request()
	x, y := s.l.pageAt(e.At)
	if !s.l.overText(x, y) && s.l.selectedText() == "" {
		return false
	}
	widget.OpenTextMenu(s, s.font, e.At)
	return true
}

func (s *pictureText) picture() *widget.ImageView { return s.l.picture }

func (s *pictureText) Measure(axis widget.Axis, forSize int) widget.Sizes {
	return s.kids[0].Measure(axis, forSize)
}

func (s *pictureText) Arrange(r render.Rect) {
	s.ArrangeSelf(r)
	widget.ArrangeOwn(s.kids[0], r)
	widget.SetParents(s, s.kids[:]...)
}

func (s *pictureText) Paint(cv *render.Canvas) {
	widget.PaintChild(cv, s.kids[0])
	r, ok := s.l.read[0]
	if !ok {
		return
	}
	prev := cv.PushClip(s.Bounds())
	s.l.marks(0).Draw(cv, r.text, widget.Current().Accent, s.l.viewAt)
	cv.PopClip(prev)
}

func (s *pictureText) Children() []widget.Widget { return s.kids[:] }

// AppendChildren appends Children onto buf, the buffered tree walks' form.
func (s *pictureText) AppendChildren(buf []widget.Widget) []widget.Widget {
	return append(buf, s.kids[:]...)
}

func (s *pictureText) HitTest(p widget.Point) widget.Widget { return s.HitLeaf(s, p) }

func (s *pictureText) PressAt(at widget.Point) {
	l := s.l
	l.request()
	x, y := l.pageAt(at)
	s.panning = !l.overText(x, y)
	if !s.panning {
		l.press(0, at, x, y)
		return
	}
	l.deselect()
	l.pressed = -1
	s.picture().PressAt(at)
}

func (s *pictureText) DragMove(at widget.Point) {
	if s.panning {
		s.picture().DragMove(at)
		return
	}
	x, y := s.l.pageAt(at)
	s.l.drag(at, x, y)
}

func (s *pictureText) SetPressed(on bool) {
	s.pressing = on
	s.picture().SetPressed(on)
	if !on {
		s.l.gesture.Release()
	}
}

func (s *pictureText) HoverMove(at widget.Point) {
	s.picture().HoverMove(at)
	x, y := s.l.pageAt(at)
	s.cursor = pagetext.Cursor(s.l.read[0].text, nil, x, y)
}

// CursorName is the text beam over the text read, else the picture's.
func (s *pictureText) CursorName() string {
	if s.cursor == "" || s.pressing && s.panning {
		return s.picture().CursorName()
	}
	return s.cursor
}

func (s *pictureText) ScrollBy(dx, dy int) { s.picture().ScrollBy(dx, dy) }

func (s *pictureText) ScrollPixels(dx, dy float64) { s.picture().ScrollPixels(dx, dy) }

func (s *pictureText) Gesture(g widget.Gesture) bool { return s.picture().Gesture(g) }

func (s *pictureText) KeyAction(a widget.KeyAction, mods widget.Mods) {
	s.picture().KeyAction(a, mods)
}

func (s *pictureText) InsertRune(r rune) { s.picture().InsertRune(r) }

// SelectedText is the text selected in the picture, which the window
// copies as the focused widget's selection.
func (s *pictureText) SelectedText() (string, bool) {
	text := s.l.selectedText()
	return text, text != ""
}

// SelectAll selects all the text in the picture, reading it first.
func (s *pictureText) SelectAll() { s.l.selectEverything() }

// offerText lets the text in the picture c shows be read once it is
// asked for, where the host reads text: a picture's own first page,
// from its file or from the bytes a picture in memory holds, not a
// thumbnail nor a model's drawing.
func (v *View) offerText(c Content) {
	read := v.cfg.ReadText
	if read == nil || c.renderer != Image || c.model != nil || v.page != 0 {
		return
	}
	path := v.shownPath
	reader := func(ctx context.Context) (dochelper.ImageText, error) { return read(ctx, path) }
	if m := v.memory; m != nil {
		reader = func(ctx context.Context) (dochelper.ImageText, error) { return readMemoryText(ctx, read, *m) }
	}
	v.live.offer(reader, c.picture.orient, pictureSize(v))
}

// readMemoryText reads the text in the picture m holds through read,
// from a private file its bytes are written to for the reading.
func readMemoryText(ctx context.Context, read func(context.Context, string) (dochelper.ImageText, error), m Memory) (dochelper.ImageText, error) {
	data, err := m.Read()
	if err != nil {
		return dochelper.ImageText{}, fmt.Errorf("preview: reading the picture %q: %w", m.Name, err)
	}
	path, remove, err := writePrivate(bytes.NewReader(data))
	if err != nil {
		return dochelper.ImageText{}, err
	}
	defer remove()
	return read(ctx, path)
}
