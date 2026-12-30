package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stubbedev/lys/ui/widget"
)

func TestAWindowIsReadAsAFrameOfItsTitle(t *testing.T) {
	s := newPopoverStage(t)
	s.win.win = &Window{app: s.a}
	if s.win.accessible != nil {
		t.Error("a window nobody read has a frame")
	}
	roots := s.a.AppendRoots(nil)
	if len(roots) != 1 {
		t.Fatalf("%d roots are read, want the window", len(roots))
	}
	frame := roots[0].Widget
	if kids := widget.AppendAccessibleChildren(frame, nil); len(kids) != 1 || kids[0] != s.win.router.Root {
		t.Errorf("in the window there is %v, want its tree", kids)
	}
	marked := a11yWatch(t)
	for _, title := range []string{"Notes", "Shopping list"} {
		marked()
		s.win.win.SetTitle(title)
		if !marked() {
			t.Errorf("nothing marked the title %q", title)
		}
		st := widget.Describe(frame)
		if st.Role != widget.RoleFrame || st.Name != title || st.Bounds.W != 400 || st.Bounds.H != 300 {
			t.Errorf("the window reads %+v, want a frame called %q", st, title)
		}
	}
	p, err := s.open(PopoverConfig{Anchor: s.button, Content: widget.NewBox(widget.Column, 0, 0), OnClosed: func() {}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Dismiss()
	s.pass(t)
	if roots := s.a.AppendRoots(nil); len(roots) != 2 || roots[0].Widget != frame || roots[1].Parent != frame {
		t.Errorf("the roots are %+v, want the same frame and the popover over it", roots)
	}
}

func TestALayerSurfaceIsReadAsAFrameOfItsTitle(t *testing.T) {
	s := newPopoverStage(t)
	s.win.layer, s.win.cfg.title = &LayerWindow{app: s.a}, "Bar"
	roots := s.a.AppendRoots(nil)
	if len(roots) != 1 {
		t.Fatalf("%d roots are read, want the surface", len(roots))
	}
	if st := widget.Describe(roots[0].Widget); st.Role != widget.RoleFrame || st.Name != "Bar" {
		t.Errorf("the surface reads %+v, want a frame called Bar", st)
	}
}

func TestAnApplicationIsCalledByItsNameOrItsProgram(t *testing.T) {
	a := &Application{}
	if got, want := a.AccessibleName(), filepath.Base(os.Args[0]); got != want {
		t.Errorf("without a name the application is called %q, want %q", got, want)
	}
	WithAccessibleName(func() string { return "Notes" })(a)
	if got := a.AccessibleName(); got != "Notes" {
		t.Errorf("the application is called %q", got)
	}
}
