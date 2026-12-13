package widget

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/render"
)

// revealedCard is a card with an icon, in a revealer added to a laid-out
// tree, its reveal asked for as a surface that is already on screen gains
// it. The icon's answer stays with f until the test hands it over.
func revealedCard(t *testing.T) (c *animClock, rev *Revealer, root *Box, card *solidLeaf, f *fakeInvoker) {
	t.Helper()
	f = newFakeInvoker(t)
	c = pinAnimClock(t)
	path := filepath.Join(t.TempDir(), "card.svg")
	if err := os.WriteFile(path, []byte(testGreenSVG), 0o600); err != nil {
		t.Fatal(err)
	}
	card = &solidLeaf{sz: Size{W: 16, H: 16}, col: revealFill}
	box := NewBox(Column, 0, 0)
	box.Append(card, false)
	box.Append(NewFileIcon(path, 16), false)
	rev = NewRevealer(box)
	rev.SetDuration(100 * time.Millisecond)
	root = NewBox(Column, 0, 0)
	root.Append(rev, false)
	SetDeviceScale(root, render.DeviceScale{Num: 120, Denom: 120})
	c.host(t, root)
	rev.SetRevealed(true)
	layoutRoot(root, 80, 60)
	return c, rev, root, card, f
}

// pass is one window pass over the tree: a frame passes and the tree
// paints, so a reveal's first frame is drawn as a surface's is.
func pass(c *animClock, root Widget, cv *render.Canvas) {
	c.tick(c.now().Add(16 * time.Millisecond))
	root.Paint(cv)
	AttachAnimations(c.clock)
}

// blank is a w x h canvas to paint a tree on.
func blank(w, h int) *render.Canvas {
	return render.New(make([]byte, render.Stride(w)*h), render.Stride(w), w, h)
}

func TestARevealWaitsForTheIconItOwesBeforeItShows(t *testing.T) {
	c, _, root, card, f := revealedCard(t)
	if owed := TreeAssetsOwed(root); owed != 1 {
		t.Fatalf("the card owes %d icons as it lays out, want 1", owed)
	}
	cv := blank(80, 60)
	for range 5 {
		pass(c, root, cv)
	}
	if card.paints != 0 {
		t.Fatalf("the card drew %d frame(s) while its icon was still owed", card.paints)
	}
	f.drain(t, 1)
	for range 3 {
		pass(c, root, cv)
	}
	if card.paints == 0 {
		t.Error("the card never drew once its icon landed")
	}
}

func TestAnIconThatNeverLandsHoldsTheCardOnlyToItsBound(t *testing.T) {
	c, _, root, card, _ := revealedCard(t)
	cv := blank(80, 60)
	start := c.now()
	for c.now().Sub(start) < AssetStall-time.Millisecond {
		pass(c, root, cv)
	}
	if card.paints != 0 {
		t.Fatalf("the card drew %d frame(s) inside the stall with its icon still owed", card.paints)
	}
	for range 5 {
		pass(c, root, cv)
	}
	if card.paints == 0 {
		t.Error("the card never drew past the bound with its icon undecoded")
	}
}

// A reveal whose child owes nothing, the content a surface gains with its
// icons already decoded, draws at once.
func TestARevealWithNothingOwedShowsAtOnce(t *testing.T) {
	c := pinAnimClock(t)
	card := &solidLeaf{sz: Size{W: 40, H: 20}, col: revealFill}
	rev := NewRevealer(card)
	rev.SetDuration(0)
	root := NewBox(Column, 0, 0)
	root.Append(rev, false)
	c.host(t, root)
	layoutRoot(root, 80, 60)
	rev.SetRevealed(true)
	root.Paint(blank(80, 60))
	if card.paints == 0 {
		t.Error("a reveal with no assets owed drew nothing, want the child at once")
	}
}
