package app

import (
	"testing"

	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
)

func TestAWindowsRootHostPassesThrough(t *testing.T) {
	root, entry := chordTree(t)
	host := windowRoot(root)

	t.Run("measure and arrange match the root", func(t *testing.T) {
		con := widget.Size{W: 200, H: 100}
		if got, want := widget.SizeWithin(host, con), widget.SizeWithin(root, con); got != want {
			t.Errorf("host measure = %v, want %v", got, want)
		}
		host.Arrange(render.Rect{X: 0, Y: 0, W: 200, H: 100})
		if got := root.(*widget.Box).Bounds(); got != (render.Rect{W: 200, H: 100}) {
			t.Errorf("the tree was arranged at %v", got)
		}
	})

	t.Run("hit test lands on real widgets", func(t *testing.T) {
		bs := entry.Bounds()
		hit := host.HitTest(widget.Point{X: bs.X + bs.W/2, Y: bs.Y + bs.H/2})
		if hit != widget.Widget(entry) {
			t.Errorf("hit = %T, want the entry", hit)
		}
	})

	t.Run("children expose the root for tree walks", func(t *testing.T) {
		kids := host.Children()
		if len(kids) != 1 || kids[0] != root {
			t.Errorf("children = %v, want the tree", kids)
		}
	})
}

// TestAWindowsRootHostCarriesInvalidationsToTheWindow pins the host as a link in
// the parent chain: a window is Fader -> host -> root, and a
// change deep in the root must leave the fader's cache stale, or the
// window keeps the old layout.
func TestAWindowsRootHostCarriesInvalidationsToTheWindow(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	label := widget.NewLabel(widget.TextFace{Font: face, Px: 12}, "a", render.RGBA(0, 0, 0, 255))
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(label, false)
	host := windowRoot(root)
	fader := widget.NewFader(host)
	con := widget.Size{W: 400, H: 400}
	for range 3 {
		widget.SizeWithin(fader, con)
		fader.Arrange(render.Rect{W: 400, H: 400})
	}
	if root.Parent() != widget.Widget(host) {
		t.Fatalf("root parent = %T, want the host", root.Parent())
	}
	if widget.LayoutPending(fader) {
		t.Fatal("a settled window is pending")
	}
	label.SetText("a much longer label")
	if !widget.LayoutPending(fader) {
		t.Error("a label change under the host never reached the window")
	}
}

// TestStyleRootKeepsScopedRootVariables pins the style root: below the
// fader and the host, a sheet scoped to the user root still sees
// that root as :root, so its variables resolve.
func TestStyleRootKeepsScopedRootVariables(t *testing.T) {
	face, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	label := widget.NewLabel(widget.TextFace{Font: face, Px: 10}, "Big", render.RGBA(0, 0, 0, 255))
	root := widget.NewBox(widget.Column, 0, 0)
	root.Append(label, false)
	root.AttachStylesheet(widget.NewStylesheet(`:root { --big: 40px; } label { font-size: var(--big); }`, widget.StylePriorityUser))
	fader := widget.NewFader(windowRoot(root))
	con := widget.Size{W: 400, H: 400}
	widget.SizeWithin(fader, con)
	fader.Arrange(render.Rect{W: 400, H: 400})
	for widget.LayoutPending(fader) {
		widget.SizeWithin(fader, con)
		fader.Arrange(render.Rect{W: 400, H: 400})
	}
	if h := label.Bounds().H; h < 40 {
		t.Errorf("label height %d: the scoped :root variable did not resolve", h)
	}
}
