package client

import (
	"slices"
	"testing"

	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	windowW = 1200
	windowH = 800
)

type pointer struct {
	hs *harness
	r  *widget.Router
}

func (hs *harness) layout() {
	widget.ArrangeOwn(hs.c.Root(), render.Rect{W: windowW, H: windowH})
}

func (hs *harness) pointer() *pointer {
	p := &pointer{hs: hs}
	hs.run(func() {
		hs.layout()
		p.r = &widget.Router{Root: hs.c.Root()}
	})
	return p
}

// rows is a list whose rows a test is at.
type rows interface {
	widget.Widget
	Children() []widget.Widget
	Selected() int
}

// rowFoot is how far above the foot of a row a pointer is over it, whatever
// heading the row has.
const rowFoot = 10

func (p *pointer) over(t *testing.T, list rows, row int) widget.Point {
	t.Helper()
	var at widget.Point
	p.hs.run(func() {
		p.hs.layout()
		shown := list.Children()
		if row >= len(shown) {
			t.Fatalf("row %d of %d shown", row, len(shown))
		}
		b := shown[row].(widget.Boundser).Bounds()
		at = widget.Point{X: b.X + b.W/2, Y: b.Y + b.H - rowFoot}
	})
	return at
}

func (p *pointer) hover(t *testing.T, list rows, row int) {
	t.Helper()
	at := p.over(t, list, row)
	p.hs.do(func() { p.r.Move(at) })
}

func (p *pointer) click(t *testing.T, list rows, row int) {
	t.Helper()
	at := p.over(t, list, row)
	p.hs.do(func() {
		p.r.Move(at)
		p.r.Press(evdev.BTNLeft, at, 0, 0)
		p.r.Release(evdev.BTNLeft, at, 0)
	})
}

func (p *pointer) key(t *testing.T, list rows, a widget.KeyAction) {
	t.Helper()
	p.hs.do(func() {
		if err := p.r.SetFocus(list); err != nil {
			t.Fatalf("focus the list: %v", err)
		}
		p.r.KeyAction(a, 0)
	})
}

func TestHoveringTheSidebarOpensNothingAndAClickOpensTheFolder(t *testing.T) {
	hs := newHarness(t, twoAccounts(t))
	hs.start()
	hs.showSidebar(t)
	lists := FolderOf("work", "Lists")
	at := rowOf(hs.c.side.rows, lists)
	p := hs.pointer()
	p.hover(t, hs.c.side.List, at)
	var src Source
	hs.run(func() { src = hs.c.messages.source() })
	if pages := hs.mail.called("Page"); src != Unified() || len(pages) != 0 {
		t.Fatalf("hovering the Lists folder opened %+v, pages %v", src, pages)
	}
	p.click(t, hs.c.side.List, at)
	hs.run(func() { src = hs.c.messages.source() })
	if src != lists || !slices.Equal(hs.messageSubjects(), []string{"Digest"}) {
		t.Fatalf("clicking the Lists folder opened %+v showing %q", src, hs.messageSubjects())
	}
}

func TestHoveringAMessageShowsAndReadsNothingAndAClickShowsIt(t *testing.T) {
	f := twoAccounts(t)
	f.shown[4] = shownMail{raw: "Subject: Dinner\r\n\r\nsoup"}
	hs := newHarness(t, f)
	hs.start()
	if shown, read := hs.mail.called("Display", "RemotePictures"), hs.mail.called("MarkRead"); !slices.Equal(shown, []string{"Display 3", "RemotePictures 3"}) || !slices.Equal(read, []string{"MarkRead [3] true"}) {
		t.Fatalf("opening mail showed %v and marked %v, want its first message", shown, read)
	}
	list := hs.c.messages.list
	p := hs.pointer()
	p.hover(t, list, 0)
	p.hover(t, list, 1)
	if shown, read := hs.mail.called("Display", "RemotePictures"), hs.mail.called("MarkRead"); len(shown) != 2 || len(read) != 1 {
		t.Fatalf("hovering messages showed %v and marked %v", shown, read)
	}
	p.click(t, list, 1)
	if shown, read := hs.mail.called("Display", "RemotePictures"), hs.mail.called("MarkRead"); !slices.Equal(shown, []string{"Display 3", "RemotePictures 3", "Display 4"}) || !slices.Equal(read, []string{"MarkRead [3] true", "MarkRead [4] true"}) {
		t.Fatalf("clicking the second message showed %v and marked %v", shown, read)
	}
	p.key(t, list, widget.KeyUp)
	var current int64
	hs.run(func() { current = hs.c.reader.current })
	if shown := hs.mail.called("Display", "RemotePictures"); !slices.Equal(shown, []string{"Display 3", "RemotePictures 3", "Display 4"}) || current != 3 {
		t.Fatalf("Up showed message %d asking %v, want the kept display of 3 without asking again", current, shown)
	}
}
