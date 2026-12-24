package preview

import (
	"context"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/dochelper/pagetext"
	"github.com/stubbedev/lys/desktop/ocr"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/exif"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/xcursor"
	"github.com/stubbedev/lys/lib/xkb"
	"github.com/stubbedev/lys/ui/menutest"
	"github.com/stubbedev/lys/ui/widget"
)

// The line the text picture shows, drawn in the fixture face at
// textPx from textLeft on textBaseline.
const (
	textLine     = "Disk quota exceeded"
	textPx       = 28
	textLeft     = 10
	textBaseline = 40
)

// textPicture is a PNG of textLine, black on white.
func textPicture(t *testing.T) []byte {
	t.Helper()
	face := fixtureFace(t)
	w, h := 360, 60
	data := make([]byte, render.Stride(w)*h)
	cv := render.New(data, render.Stride(w), w, h)
	cv.FillRect(render.Rect{W: w, H: h}, render.RGB(255, 255, 255))
	face.Draw(cv, face.Shape(textLine, textPx), textLeft, textBaseline, render.RGB(0, 0, 0))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(data); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = data[i+2], data[i+1], data[i], data[i+3]
	}
	return pngData(t, img)
}

func fixtureFace(t *testing.T) *render.Typeface {
	t.Helper()
	face, err := render.LoadFont(render.FixtureFontData())
	if err != nil {
		t.Fatal(err)
	}
	return face
}

// textReader reads pictures' text as lys-docthumb does, in process,
// with the fixture face, counting its readings; err, when set, is every
// reading's failure.
type textReader struct {
	face  *render.Typeface
	reads atomic.Int32
	err   error
}

func (tr *textReader) read(ctx context.Context, path string) (dochelper.ImageText, error) {
	tr.reads.Add(1)
	if tr.err != nil {
		return dochelper.ImageText{}, tr.err
	}
	f, err := os.Open(path)
	if err != nil {
		return dochelper.ImageText{}, err
	}
	defer func() { _ = f.Close() }()
	src, err := png.Decode(f)
	if err != nil {
		return dochelper.ImageText{}, err
	}
	img := image.NewRGBA(src.Bounds())
	for y := range img.Rect.Dy() {
		for x := range img.Rect.Dx() {
			img.Set(x, y, src.At(x, y))
		}
	}
	r, err := ocr.New(tr.face)
	if err != nil {
		return dochelper.ImageText{}, err
	}
	text, err := r.Read(ctx, img)
	if err != nil {
		return dochelper.ImageText{}, err
	}
	return dochelper.ImageText{Size: img.Rect.Size(), Text: text}, nil
}

// pictureLook is a frame look showing the picture data in a file named
// name, its text read through tr.
func pictureLook(t *testing.T, tr *textReader, name string, data []byte) *frameLook {
	t.Helper()
	path := writeFile(t, filepath.Join(t.TempDir(), name), data)
	return newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], path, func(c *Config) { c.ReadText = tr.read })
}

// charAt is the logical point the middle of character i of textLine
// shows at, the picture's text read or not.
func (f *frameLook) charAt(t *testing.T, i int) widget.Point {
	t.Helper()
	face := fixtureFace(t)
	x := textLeft + (face.Shape(textLine[:i], textPx).Advance()+face.Shape(textLine[:i+1], textPx).Advance())/2
	vx, vy := f.v.live.viewAt(x, textBaseline-textPx/4)
	return widget.Point{X: int(vx), Y: int(vy)}
}

// hovered is the pointer's shape at p.
func hovered(r *widget.Router, p widget.Point) string {
	r.Move(p)
	if c, ok := r.Hovered().(interface{ CursorName() string }); ok {
		return c.CursorName()
	}
	return ""
}

// drag presses at from, moves to to and releases there.
func drag(r *widget.Router, from, to widget.Point) {
	r.Move(from)
	r.Press(evdev.BTNLeft, from, 0, widget.NoInputTime)
	r.Move(to)
	r.Release(evdev.BTNLeft, to, widget.NoInputTime)
}

// selected is the selection of the widget focused, which the window
// copies.
func selected(t *testing.T, r *widget.Router) (string, bool) {
	t.Helper()
	sel, ok := r.Focused().(widget.SelectedTexter)
	if !ok {
		t.Fatalf("the press focused %T, which has no selection to copy", r.Focused())
	}
	return sel.SelectedText()
}

// liveMarked counts the boxes the picture's marks paint in col, every
// one for a zero col.
func (f *frameLook) liveMarked(col render.Color) int {
	n := 0
	f.v.live.marks(0).Each(f.v.live.read[0].text, widget.Current().Accent, func(_ dochelper.Box, c render.Color) {
		if col == 0 || c == col {
			n++
		}
	})
	return n
}

// The text in a picture is read only once a press asks for it, never
// as it opens; then the beam shows over it, a drag selects its words
// for the window to copy, Select All selects it whole, a right click on
// it opens the text menu, find marks its matches, and Escape ends the
// search.
func TestAPicturesTextIsReadOnAPressThenSelectsCopiesAndFinds(t *testing.T) {
	tr := &textReader{face: fixtureFace(t)}
	f := pictureLook(t, tr, "text.png", textPicture(t))
	r := f.pointer()
	q := f.charAt(t, len("Disk "))
	if n := tr.reads.Load(); n != 0 || f.v.Renderer() != Image {
		t.Fatalf("opening the picture read its text %d times, shows %v", n, f.v.Renderer())
	}
	if c := hovered(r, q); c == xcursor.ShapeText {
		t.Error("the beam shows over text not read")
	}
	click(r, q)
	f.idle()
	if n := tr.reads.Load(); n != 1 {
		t.Fatalf("a press read the text %d times, want once", n)
	}
	if got := f.v.live.read[0].text; got.Text(pagetext.Span{From: 0, To: got.Len()}) != textLine {
		t.Fatalf("the picture reads %q", got.Text(pagetext.Span{From: 0, To: got.Len()}))
	}
	if c := hovered(r, q); c != xcursor.ShapeText {
		t.Errorf("the pointer over the text read is %q, want the beam", c)
	}
	drag(r, q, f.charAt(t, len("Disk quota")-1))
	if got, ok := selected(t, r); !ok || got != "quota" {
		t.Fatalf("the drag selected %q, %v", got, ok)
	}
	if n := f.liveMarked(0); n != len("quota") {
		t.Errorf("the selection marks %d boxes", n)
	}
	r.SelectAll()
	if got, _ := selected(t, r); got != textLine {
		t.Errorf("Select All selected %q", got)
	}
	items := menutest.Opened(t, f.root, func() {
		r.Move(q)
		r.Press(evdev.BTNRight, q, 0, widget.NoInputTime)
		r.Release(evdev.BTNRight, q, widget.NoInputTime)
	})
	if got := menutest.Labels(items); len(got) != 2 || got[0] != widget.Tr("Copy") || got[1] != widget.Tr("Select All") {
		t.Errorf("a right click on the text opened %q, want the text menu", got)
	}
	entry, ok := f.v.Find().(*widget.Entry)
	if !ok || !f.v.live.find.bar.Visible() {
		t.Fatalf("find over the picture shows its field %T", f.v.Find())
	}
	entry.SetText("EXCEEDED")
	if !f.v.FindNext(1) || f.v.live.find.page != 0 {
		t.Fatalf("a search of the picture shows page %d", f.v.live.find.page)
	}
	if n := f.liveMarked(pagetext.CurrentColor); n != len("exceeded") {
		t.Errorf("the match shown marks %d boxes", n)
	}
	if !f.v.Key(xkb.KeyEscape) || f.v.live.find.bar.Visible() || f.liveMarked(pagetext.CurrentColor) != 0 {
		t.Error("Escape leaves the search over the picture")
	}
	if n := tr.reads.Load(); n != 1 {
		t.Errorf("the text was read %d times, want once for the picture", n)
	}
}

// A picture held in memory has its text read from a private file its
// bytes are written to.
func TestAPictureInMemoryHasItsTextRead(t *testing.T) {
	tr := &textReader{face: fixtureFace(t)}
	data := textPicture(t)
	f := pictureLook(t, tr, "first.png", data)
	f.v.ShowPicture(Memory{Name: "copied", Read: func() ([]byte, error) { return data, nil }})
	f.idle()
	f.settle(t)
	r := f.pointer()
	from := f.charAt(t, 0)
	click(r, from)
	f.idle()
	drag(r, from, f.charAt(t, len("Disk")-1))
	if got, ok := selected(t, r); !ok || got != "Disk" {
		t.Fatalf("a drag over the copied picture selected %q, %v", got, ok)
	}
}

// A picture holding no text, and one whose reading fails (the helper
// died, overran or refused a picture too large), shows on: it keeps the
// plain pointer, a drag selects nothing, Select All selects nothing, a
// right click opens no text menu, and the search finds nothing.
func TestAPictureWithoutTextOrWhoseReadingFailsSelectsNothing(t *testing.T) {
	for _, c := range []struct {
		name string
		data func(*testing.T) []byte
		err  error
	}{
		{"no text", func(t *testing.T) []byte { return pngData(t, gradient(360, 60)) }, nil},
		{"helper died", textPicture, dochelper.ErrHelperDied},
		{"too large", textPicture, dochelper.ErrTooLarge},
		{"overran", textPicture, dochelper.ErrTimeout},
	} {
		t.Run(c.name, func(t *testing.T) {
			tr := &textReader{face: fixtureFace(t), err: c.err}
			f := pictureLook(t, tr, "picture.png", c.data(t))
			r := f.pointer()
			from, to := f.charAt(t, len("Disk ")), f.charAt(t, len("Disk quota")-1)
			click(r, from)
			f.idle()
			if n := tr.reads.Load(); n != 1 || f.v.live.state != textRead {
				t.Fatalf("a press read the text %d times, leaving it %v", n, f.v.live.state)
			}
			if cur := hovered(r, from); cur == xcursor.ShapeText {
				t.Error("the beam shows over a picture with no text read")
			}
			drag(r, from, to)
			r.SelectAll()
			if got, ok := selected(t, r); ok || got != "" {
				t.Errorf("the picture selected %q", got)
			}
			items := menutest.Opened(t, f.root, func() {
				r.Press(evdev.BTNRight, from, 0, widget.NoInputTime)
				r.Release(evdev.BTNRight, from, widget.NoInputTime)
			})
			if items != nil {
				t.Errorf("a right click opened %q", menutest.Labels(items))
			}
			f.v.live.find.entry.SetText("quota")
			f.v.FindNext(1)
			f.idle()
			if f.v.live.find.page != -1 {
				t.Errorf("the search found a match on page %d", f.v.live.find.page+1)
			}
			if f.v.Renderer() != Image || f.v.shown.picture.img == nil {
				t.Errorf("the picture shows as %v", f.v.Renderer())
			}
			if n := tr.reads.Load(); n != 1 {
				t.Errorf("the text was read %d times, want once", n)
			}
		})
	}
}

// Without a host reading text, a picture offers none: the picture
// takes the pointer itself, and find shows no bar over it.
func TestAPictureOffersNoTextWithoutAHostReadingIt(t *testing.T) {
	path := writeFile(t, filepath.Join(t.TempDir(), "text.png"), textPicture(t))
	f := newFrameLook(t, treetest.DrawRaster, treetest.ReportSizes[1], path)
	r := f.pointer()
	b := f.v.Picture().Bounds()
	r.Move(widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2})
	if r.Hovered() != widget.Widget(f.v.Picture()) {
		t.Errorf("the pointer over the picture hovers %T", r.Hovered())
	}
	if f.v.Find() != nil {
		t.Error("find shows a bar over a picture whose text is not read")
	}
}

// A reading that lands after the view moved on to another picture is
// dropped: the next picture shows no text it did not read.
func TestATextReadingOfAPictureLeftLandsNowhere(t *testing.T) {
	tr := &textReader{face: fixtureFace(t)}
	f := pictureLook(t, tr, "text.png", textPicture(t))
	click(f.pointer(), f.charAt(t, 0))
	next := writeFile(t, filepath.Join(t.TempDir(), "next.png"), pngData(t, gradient(360, 60)))
	f.v.Show(next)
	f.idle()
	f.settle(t)
	if _, read := f.v.live.read[0]; read || f.v.live.state != textUnread {
		t.Errorf("the next picture holds text read %v, its reading %v", read, f.v.live.state)
	}
}

// The text read off a picture marks where the picture shows it however
// the view turns the picture.
func TestThePicturesTextFollowsItsTurn(t *testing.T) {
	tr := &textReader{face: fixtureFace(t)}
	f := pictureLook(t, tr, "text.png", textPicture(t))
	l := f.v.live
	f.v.Picture().RotateClockwise()
	if l.turned() != exif.RightTop {
		t.Fatalf("a quarter turn clockwise turns the picture %v", l.turned())
	}
	const x, y = 30.0, 20.0
	gx, gy := l.viewAt(x, y)
	wx, wy := f.v.Picture().ViewAt(60-y, x)
	if gx != wx || gy != wy {
		t.Errorf("the point (%v,%v) shows at (%v,%v), want (%v,%v)", x, y, gx, gy, wx, wy)
	}
	ox, _ := f.v.Picture().ViewAt(0, 0)
	px, _ := f.v.Picture().ViewAt(1, 0)
	slack := 1 / (px - ox)
	bx, by := l.pageAt(widget.Point{X: int(wx), Y: int(wy)})
	if bx < x-slack || bx > x+slack || by < y-slack || by > y+slack {
		t.Errorf("the point it shows at is (%v,%v) of the picture, want (%v,%v)", bx, by, x, y)
	}
}
