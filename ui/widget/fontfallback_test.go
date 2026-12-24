package widget

import (
	"testing"

	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/stubbedev/lys/lib/render"
)

func fallbackFaces(t *testing.T) (primary, other *render.Typeface) {
	t.Helper()
	primary, err := render.LoadFont(goregular.TTF)
	if err != nil {
		t.Fatal(err)
	}
	other, err = render.LoadFont(gomono.TTF)
	if err != nil {
		t.Fatal(err)
	}
	return primary, other
}

func TestALabelWithAnUncoveredRuneRelayersOnceItsFaceLands(t *testing.T) {
	f := newFakeInvoker(t)
	primary, other := fallbackFaces(t)
	release := make(chan struct{})
	chain := render.NewChain(primary).WithResolver(func(string, int) *render.Typeface {
		<-release
		return other
	}, FontFallback)
	var l *Label
	onTime(t, "a label showing a rune no face of its own covers", func() {
		l = NewLabel(TextFace{Font: chain, Px: 14}, "a你", 0)
		l.Measure(Row, Unknown)
		l.Arrange(render.Rect{W: 200, H: 30})
		paintOnce(l, 200, 30)
	})
	if l.run().Runs() != 1 {
		t.Fatalf("before the answer the label shaped %d runs, want the primary alone", l.run().Runs())
	}
	misses := l.measureMissCount()
	close(release)
	f.drain(t, 1)
	l.Measure(Row, Unknown)
	if l.measureMissCount() == misses {
		t.Error("the answer left the label's measure standing")
	}
	if l.run().Runs() != 2 {
		t.Errorf("after the answer the label shaped %d runs, want 2", l.run().Runs())
	}
}

func TestAFallbackSettlesInlineWithoutALoop(t *testing.T) {
	SetInvoker(nil)
	primary, other := fallbackFaces(t)
	chain := render.NewChain(primary).WithResolver(func(string, int) *render.Typeface { return other }, FontFallback)
	if n := NewLabel(TextFace{Font: chain, Px: 14}, "a你", 0).run().Runs(); n != 2 {
		t.Errorf("a label without a loop shaped %d runs, want its fallback's 2", n)
	}
	if n := NewRichLabel(TextFace{Font: chain, Px: 14}, "b好", 0).shaped[0].sh.Runs(); n != 2 {
		t.Errorf("a rich label without a loop shaped %d runs, want its fallback's 2", n)
	}
}

// missingFace is a chain whose fallback answers once release closes.
func missingFace(t *testing.T) (chain *render.Chain, release chan struct{}) {
	t.Helper()
	primary, other := fallbackFaces(t)
	release = make(chan struct{})
	chain = render.NewChain(primary).WithResolver(func(string, int) *render.Typeface {
		<-release
		return other
	}, FontFallback)
	return chain, release
}

func TestALandedFaceRelaysOutOnlyTheLabelThatMissedIt(t *testing.T) {
	f := newFakeInvoker(t)
	chain, release := missingFace(t)
	covered := NewLabel(TextFace{Font: chain, Px: 14}, "ab", 0)
	missing := NewLabel(TextFace{Font: chain, Px: 14}, "a你", 0)
	row := NewBox(Row, 0, 0)
	row.Append(covered, false)
	row.Append(missing, false)
	arrangeTree(t, row, 300, 30)
	paintOnce(row, 300, 30)
	CollectDamage(row)
	before := missing.Bounds()
	coveredMisses, missingMisses, rowMisses := covered.measureMissCount(), missing.measureMissCount(), row.measureMissCount()

	close(release)
	f.drain(t, 1)
	misses, damage := relaidOut(row, 300, 30)
	if missing.measureMissCount() == missingMisses {
		t.Error("the label that missed the face kept its measure")
	}
	if missing.run().Runs() != 2 {
		t.Errorf("the label that missed the face shaped %d runs, want the fallback's 2", missing.run().Runs())
	}
	if covered.measureMissCount() != coveredMisses {
		t.Errorf("the label its own face covers measured %d more times", covered.measureMissCount()-coveredMisses)
	}
	if misses != missing.measureMissCount()-missingMisses+row.measureMissCount()-rowMisses {
		t.Errorf("the landed face measured %d widgets anew, want the label that missed it and its row", misses)
	}
	if damage.Empty() {
		t.Fatal("the label that missed the face repainted nothing")
	}
	if reach := before.Union(missing.Bounds()); damage.Intersect(reach) != damage {
		t.Errorf("damage %v reaches past the label that missed the face, %v", damage, reach)
	}
}

func TestFallbackAnswersShareOnePass(t *testing.T) {
	f := newFakeInvoker(t)
	chain, release := missingFace(t)
	close(release)
	l := NewLabel(TextFace{Font: chain, Px: 14}, "a你", 0)
	arrangeTree(t, l, 200, 30)
	f.drain(t, 1)
	FontFallback.FacesResolved()
	FontFallback.FacesResolved()
	f.drain(t, 1)
	if n := len(f.got); n != 0 {
		t.Errorf("answers before the loop's pass queued %d more passes, want them sharing one", n)
	}
}

func TestALandedFaceRepaintsAnEntryThatPaintedTheMiss(t *testing.T) {
	f := newFakeInvoker(t)
	chain, release := missingFace(t)
	e := NewEntry(TextFace{Font: chain, Px: 14}, 0)
	e.Insert("a你")
	row := NewBox(Row, 0, 0)
	row.Append(e, true)
	arrangeTree(t, row, 300, 30)
	paintOnce(row, 300, 30)
	CollectDamage(row)

	close(release)
	f.drain(t, 1)
	if _, damage := relaidOut(row, 300, 30); damage.Intersect(e.Bounds()).Empty() {
		t.Errorf("the landed face repainted %v, not the entry at %v that painted the miss", damage, e.Bounds())
	}
}

type arrangeShaper struct {
	stub
	face render.Font
	text string
}

func (a *arrangeShaper) Measure(axis Axis, forSize int) Sizes {
	if s, ok := a.measureHit(axis, forSize); ok {
		return s
	}
	return a.measureStore(axis, forSize, a.stub.Measure(axis, forSize))
}

func (a *arrangeShaper) Arrange(r render.Rect) {
	a.stub.Arrange(r)
	a.face.Shape(a.text, 14)
}

func TestALandedFaceRelaysOutOnlyTheOutOfFlowChildThatMissedItInArrange(t *testing.T) {
	loadCSS(t, `.anchor { position: relative; } .pin { position: absolute; left: 0; top: 0; }`)
	f := newFakeInvoker(t)
	chain, release := missingFace(t)
	pinned := &arrangeShaper{face: chain, text: "a你"}
	pinned.nat = Size{W: 40, H: 20}
	pinned.AddClass("pin")
	sibling := newStub(30, 20)
	row := NewBox(Row, 0, 0)
	row.AddClass("anchor")
	row.Append(sibling, false)
	row.Append(pinned, false)
	arrangeTree(t, row, 300, 30)
	siblingMisses, pinnedMisses := sibling.measureMissCount(), pinned.measureMissCount()

	close(release)
	f.drain(t, 1)
	relaidOut(row, 300, 30)
	if pinned.measureMissCount() == pinnedMisses {
		t.Error("the out-of-flow child that missed the face in its arrange kept its measure")
	}
	if n := sibling.measureMissCount() - siblingMisses; n != 0 {
		t.Errorf("the anchor's in-flow child measured %d more times", n)
	}
}

// A container that arranges a part itself, as a scrolled box moves its
// rows by arranging each at its shifted slot, charges a miss in the
// part's arrange to the part: once the face lands the row's own measure
// is dropped, not only the box's.
func TestALandedFaceRelaysOutTheRowThatMissedItInAScrollShift(t *testing.T) {
	f := newFakeInvoker(t)
	chain, release := missingFace(t)
	col := NewBox(Column, 0, 0)
	rows := make([]*arrangeShaper, 40)
	for i := range rows {
		rows[i] = &arrangeShaper{face: chain}
		rows[i].nat = Size{W: 200, H: 20}
		col.Append(rows[i], false)
	}
	sc := NewScroll(col)
	r := render.Rect{W: 400, H: 100}
	arrangeTree(t, sc, r.W, r.H)
	shifted := rows[2]
	shifted.text = "a你"
	arranges := shifted.arranges
	sc.SetOffset(0, 10)
	sc.Arrange(r)
	if shifted.arranges == arranges {
		t.Fatal("the scroll step did not arrange the row")
	}
	shifted.Measure(Row, Unknown)
	misses := shifted.measureMissCount()

	close(release)
	f.drain(t, 1)
	shifted.Measure(Row, Unknown)
	if shifted.measureMissCount() == misses {
		t.Error("the row that missed the face in the scroll shift's arrange kept its measure")
	}
}

type paintShaper struct {
	stub
	face render.Font
	text string
}

func (p *paintShaper) Measure(axis Axis, forSize int) Sizes {
	if s, ok := p.measureHit(axis, forSize); ok {
		return s
	}
	return p.measureStore(axis, forSize, p.stub.Measure(axis, forSize))
}

func (p *paintShaper) Paint(*render.Canvas) { p.face.Shape(p.text, 14) }

// The tab overview paints each page into its thumbnail: a miss in that
// paint is the page's, so once the face lands the page lays out again,
// and a page whose paint missed nothing keeps its measure.
func TestALandedFaceRelaysOutThePageWhoseThumbnailMissedIt(t *testing.T) {
	f := newFakeInvoker(t)
	chain, release := missingFace(t)
	missing := &paintShaper{face: chain, text: "a你"}
	covered := &paintShaper{face: chain, text: "ab"}
	v := NewTabView()
	v.Append(missing, "missing")
	v.Append(covered, "covered")
	o := NewTabOverview(TextFace{Font: testFace(t), Px: 12}, v, v)
	arrangeTree(t, o, 640, 480)
	o.SetOpen(true)
	missing.Measure(Row, Unknown)
	covered.Measure(Row, Unknown)
	missingMisses, coveredMisses := missing.measureMissCount(), covered.measureMissCount()

	close(release)
	f.drain(t, 1)
	missing.Measure(Row, Unknown)
	covered.Measure(Row, Unknown)
	if missing.measureMissCount() == missingMisses {
		t.Error("the page whose thumbnail missed the face kept its measure")
	}
	if n := covered.measureMissCount() - coveredMisses; n != 0 {
		t.Errorf("the page whose thumbnail missed nothing measured %d more times", n)
	}
}
