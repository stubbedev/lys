package widget

import (
	"image"
	"testing"

	"github.com/stubbedev/lys/ui/widget/richtext"
)

func editorPicture(t *testing.T, id string) richtext.Picture {
	t.Helper()
	p, err := richtext.NewPicture(id, id+".png")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// pictureEditor is an editor holding "ab", a picture of w x h pixels,
// and "cd", laid out 300 wide.
func pictureEditor(t *testing.T, w, h int) (*RichEditor, *Router, richtext.Picture) {
	t.Helper()
	e, r := richEditor(t, "ab\ncd", 300)
	cat := editorPicture(t, "cat@x")
	e.SetPictureImage(cat.ID(), image.NewRGBA(image.Rect(0, 0, w, h)))
	e.SetCaret(2)
	e.InsertPicture(cat)
	relayoutEditor(t, e, 300)
	return e, r, cat
}

func TestAPictureShowsScaledIntoTheTextKeepingItsAspectAndAMostHeight(t *testing.T) {
	for _, c := range []struct {
		name       string
		w, h       int
		wantW      int
		wantH      int
		tallerThan bool
	}{
		{"small", 40, 20, 40, 20, false},
		{"wide", 1200, 300, 0, 0, false},
		{"tall", 100, 4000, 0, 0, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e, _, _ := pictureEditor(t, c.w, c.h)
			pic := e.rows[1].picture
			if pic == nil {
				t.Fatal("the picture's line shows no picture")
			}
			got, text := pic.drawn(), e.rows[0].label.Bounds()
			most := int(e.face.Px * richPictureEms)
			switch {
			case c.wantW > 0 && (got.W != c.wantW || got.H != c.wantH):
				t.Errorf("a %dx%d picture shows %dx%d, want its own size", c.w, c.h, got.W, got.H)
			case got.W > text.W || got.H > most:
				t.Errorf("a %dx%d picture shows %dx%d, past the text's %d width or the most height %d", c.w, c.h, got.W, got.H, text.W, most)
			case got.X != text.X:
				t.Errorf("the picture starts at x %d, not at the text's start %d", got.X, text.X)
			}
			if c.w > 0 && c.wantW == 0 {
				if want := (c.w*got.H + c.h/2) / c.h; got.W < want-1 || got.W > want+1 {
					t.Errorf("a %dx%d picture shows %dx%d, its aspect lost", c.w, c.h, got.W, got.H)
				}
			}
			if c.tallerThan && got.H != most {
				t.Errorf("a tall picture shows %d high, want the most %d", got.H, most)
			}
		})
	}
}

func TestAPictureWithoutPixelsShowsItsNameAndTakesThemLater(t *testing.T) {
	e, _ := richEditor(t, "", 300)
	cat := editorPicture(t, "cat@x")
	e.InsertPicture(cat)
	relayoutEditor(t, e, 300)
	pic := e.rows[0].picture
	if pic.shown != nil || pic.name.Text() != "cat@x.png" {
		t.Fatalf("a picture without pixels shows %v, named %q", pic.shown, pic.name.Text())
	}
	e.SetPictureImage(cat.ID(), image.NewRGBA(image.Rect(0, 0, 30, 10)))
	relayoutEditor(t, e, 300)
	if b := pic.drawn(); pic.shown == nil || b.W != 30 || b.H != 10 {
		t.Errorf("the pixels handed over show at %+v", b)
	}
	e.SetPictureImage(cat.ID(), nil)
	if pic.shown != nil {
		t.Error("the pixels taken back still show")
	}
}

func TestAPressOnAPictureSelectsItAndDeleteTakesItWholeAndUndoBringsItBack(t *testing.T) {
	e, r, cat := pictureEditor(t, 40, 20)
	d := e.rows[1].picture.drawn()
	e.PressAt(Point{X: d.X + 2, Y: d.Y + 2})
	b, _ := e.Selection()
	if got, ok := e.SelectedPicture(); !ok || got != cat || b != (richtext.Pos{Block: 1}) {
		t.Fatalf("a press on the picture selects %+v from %+v", got, b)
	}
	r.KeyAction(KeyDelete, 0)
	if got := e.Document().Pictures(); len(got) != 0 || e.Text() != "ab\n\ncd" {
		t.Fatalf("delete on the selected picture leaves %q with %+v", e.Text(), got)
	}
	if !e.Undo() || len(e.Document().Pictures()) != 1 {
		t.Errorf("undo leaves %q, want the picture back", e.Text())
	}
}

func TestBackspaceAfterAPictureSelectsItFirstThenDeletesIt(t *testing.T) {
	e, r, cat := pictureEditor(t, 40, 20)
	e.SetCaret(5)
	r.KeyAction(KeyBackspace, 0)
	if got, ok := e.SelectedPicture(); !ok || got != cat || e.Text() != "ab\n￼\ncd" {
		t.Fatalf("backspace at the line after a picture selects %+v, leaving %q", got, e.Text())
	}
	r.KeyAction(KeyBackspace, 0)
	if len(e.Document().Pictures()) != 0 {
		t.Errorf("a second backspace leaves %q, want the picture gone", e.Text())
	}
	e.Undo()
	e.SetCaret(2)
	r.KeyAction(KeyDelete, 0)
	if got, ok := e.SelectedPicture(); !ok || got != cat {
		t.Errorf("delete at the end of the line before a picture selects %+v", got)
	}
}

func TestTextDoesNotJoinOntoAPicture(t *testing.T) {
	e, r, _ := pictureEditor(t, 40, 20)
	e.SetCaret(4)
	r.KeyAction(KeyDelete, 0)
	if e.Text() != "ab\n￼\ncd" {
		t.Errorf("delete after a picture leaves %q, want the lines as they were", e.Text())
	}
	if caret, _ := e.Selection(); caret != (richtext.Pos{Block: 2}) {
		t.Errorf("delete after a picture leaves the caret at %+v, want the next line's start", caret)
	}
	if e.Undo() && e.Text() != "ab\ncd" {
		t.Errorf("a delete that changed nothing went into the history: undo leaves %q", e.Text())
	}
}

func TestRemovePicturesTakesThemOutAsOneStepAndSelectedPictureIsOnlyAWholePicture(t *testing.T) {
	e, _, cat := pictureEditor(t, 40, 20)
	e.Select(0, 4)
	if _, ok := e.SelectedPicture(); ok {
		t.Error("a selection of text and a picture reads as the picture")
	}
	e.RemovePictures(func(p richtext.Picture) bool { return p == cat })
	if len(e.Document().Pictures()) != 0 {
		t.Fatalf("the picture removed still shows in %q", e.Text())
	}
	if !e.Undo() || len(e.Document().Pictures()) != 1 {
		t.Errorf("undo leaves %q, want the picture back", e.Text())
	}
}

func TestAPressBesideAPictureOrCaretToPutsTheCaretAtItsSide(t *testing.T) {
	e, _, _ := pictureEditor(t, 40, 20)
	d := e.rows[1].picture.drawn()
	e.PressAt(Point{X: d.X + d.W + 50, Y: d.Y + 2})
	if start, end := e.Selection(); start != end || start != (richtext.Pos{Block: 1, Offset: 1}) {
		t.Errorf("a press right of the picture selects %+v to %+v, want the caret after it", start, end)
	}
	e.CaretTo(Point{X: d.X + 2, Y: d.Y + 2})
	if start, end := e.Selection(); start != end || start != (richtext.Pos{Block: 1}) {
		t.Errorf("the caret put on the picture's left half stands at %+v to %+v, want before it", start, end)
	}
}
