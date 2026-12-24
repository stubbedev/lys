package onerender

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func TestAPageShownWholeHoldsNothingInPlace(t *testing.T) {
	const html = `<style>*{margin:0;padding:0}</style><div style="height:900px">text</div>` +
		`<div id="fixed" style="position:fixed;top:5px;left:7px;height:20px;width:30px"></div>` +
		`<div id="sticky" style="position:sticky;bottom:0;height:20px;width:30px"></div>`
	for _, whole := range []bool{true, false} {
		p, doc := resizePage(t, html, Options{Whole: whole})
		p.SetScroll(0, 300)
		if _, y := p.ScrollOffset(p.Tree().Root()); (y == 0) != whole {
			t.Errorf("whole %v: the page is scrolled to %v", whole, y)
		}
		want := map[string]Rect{"fixed": {0, 900, 30, 20}, "sticky": {0, 920, 30, 20}}
		if !whole {
			want = map[string]Rect{"fixed": {7, 5, 30, 20}, "sticky": {0, 580, 30, 20}}
		}
		for id, box := range want {
			n := p.NodeOf(doc.ElementByID(id))
			if got, _ := p.BoundingClientRect(n); got != box {
				t.Errorf("whole %v: the %s box lies at %+v, want %+v", whole, id, got, box)
			}
			if hit := p.ElementFromPoint(box.X+1, box.Y+1); hit != n {
				t.Errorf("whole %v: at the %s box a point hits %d, want %d", whole, id, hit, n)
			}
		}
		if hit := p.ElementFromPoint(1, 930); (hit != NoNode) != whole {
			t.Errorf("whole %v: a point below the viewport hits %d", whole, hit)
		}
		if hit := p.ElementFromPoint(-1, 10); hit != NoNode {
			t.Errorf("whole %v: a point left of the page hits %d", whole, hit)
		}
	}
}

// A part of the page is what a viewport there shows.
func TestAPartOfAPageIsPaintedAsAViewportScrolledToItShowsIt(t *testing.T) {
	html := `<style>*{margin:0}</style><body style="background:linear-gradient(red,blue)">` +
		strings.Repeat(`<p style="border:1px solid;padding:3px">text</p><div style="opacity:.5;height:50px;overflow:hidden"><b style="position:relative;left:9px">b</b></div>`, 40) +
		`<div style="height:30px;background:red">text</div>`
	scrolled, _ := resizePage(t, html, Options{})
	still, _ := resizePage(t, html, Options{})
	for _, y := range []float64{0, 600, 1234} {
		scrolled.SetScroll(0, y)
		var want, got DisplayList
		if err := scrolled.Paint(&want, PaintOptions{}); err != nil {
			t.Fatal(err)
		}
		if err := still.Paint(&got, PaintOptions{Part: Rect{0, y, 800, 600}}); err != nil {
			t.Fatal(err)
		}
		near := func(a, b float64) bool { return math.Abs(a-b) < 1e-6 }
		same := func(a, b Item) bool {
			return a.Kind == b.Kind && a.ID == b.ID && a.Content == b.Content && near(a.Rect.X, b.Rect.X) && near(a.Rect.Y, b.Rect.Y) && near(a.Rect.W, b.Rect.W) && near(a.Rect.H, b.Rect.H)
		}
		if !slices.EqualFunc(got.Items(), want.Items(), same) {
			t.Errorf("the part at %v is painted otherwise than the viewport scrolled there", y)
		}
	}
}

func TestAFixedBackgroundLiesInTheViewportOrInTheBoxOfAPageShownWhole(t *testing.T) {
	const html = `<div style="height:700px"></div><div style="height:600px;background:linear-gradient(red,blue) fixed"></div>`
	for whole, top := range map[bool]float64{true: 0, false: 600 - 700} {
		p, _ := resizePage(t, html, Options{Whole: whole})
		var l DisplayList
		if err := p.Paint(&l, PaintOptions{Part: Rect{0, 700, 800, 600}}); err != nil {
			t.Fatal(err)
		}
		if got := math.Round(l.gradients[0].From[1]); got != top {
			t.Errorf("whole %v: painted from 700 px on, the background starts at %v, want %v", whole, got, top)
		}
	}
}

func TestADocumentInAPageShownWholeIsSeenThroughItsFrame(t *testing.T) {
	p, doc := resizePage(t, `<iframe id="f" srcdoc="<div style='height:900px'></div>"></iframe>`, Options{Whole: true})
	inner := p.FrameDocument(p.NodeOf(doc.ElementByID("f")))
	inner.SetScroll(0, 200)
	if _, y := inner.ScrollOffset(inner.Tree().Root()); y != 200 {
		t.Errorf("the document in the frame is scrolled to %v, want 200", y)
	}
}

func TestADropDownOfAPageShownWholeOpensAtItsControl(t *testing.T) {
	p, doc := resizePage(t, `<div style="height:900px"></div><select id="s"><option>one<option>two</select><div style="height:300px"></div>`, Options{Whole: true})
	at := pointAt(p, doc.ElementByID("s"))
	at.Action = PointerDown
	p.Pointer(at)
	control, _ := p.BoundingClientRect(p.NodeOf(doc.ElementByID("s")))
	box, rows, open := p.SelectPopup(p.NodeOf(doc.ElementByID("s")))
	if !open || len(rows) != 2 || box.Y != control.Y+control.H {
		t.Fatalf("the drop-down of the control at %+v is open %v at %+v with %d options", control, open, box, len(rows))
	}
	var l DisplayList
	if err := p.Paint(&l, PaintOptions{Part: Rect{0, 850, 800, 200}}); err != nil {
		t.Fatal(err)
	}
	painted := box
	painted.Y -= 850
	if !slices.ContainsFunc(l.Items(), func(it Item) bool { return it.Rect == painted }) {
		t.Errorf("the drop-down is not painted at %+v of the part", painted)
	}
}
