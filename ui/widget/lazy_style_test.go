package widget

import (
	"testing"
)

// The style pass a lazy column's layout runs reads no cascade for a
// row it holds back: a row past the reach has no place, paints nothing
// and takes no hit, so nothing a stylesheet says about it can show this
// frame. Its first style lands with its first layout, the frame its
// view meets it (#577).
func TestAHeldRowCostsNoCascade(t *testing.T) {
	loadCSS(t, `label { color: #cccccc; } row:hover { background-color: #1a1a1a; }`)
	p := newLazyPage(t, 400, true, true)
	laid, _ := p.laid()
	if laid == 0 || laid == len(p.rows) {
		t.Fatalf("the first layout laid out %d of %d rows, want a view held back past it", laid, len(p.rows))
	}
	styledHeld := 0
	for _, r := range p.rows {
		if ArrangeCount(r) > 0 {
			continue
		}
		styledHeld += RestyleCount(r)
	}
	if styledHeld != 0 {
		t.Errorf("the rows held back computed %d styles, want none: no layout reaches them", styledHeld)
	}
	// Each laid-out widget restyles at most once, so the page's styles
	// are its arranged widgets and nothing else.
	if styled, arranged := RestyleCount(p.sc), ArrangeCount(p.sc); styled > arranged {
		t.Errorf("the first layout styled %d widgets and arranged %d, want no style beyond the widgets it laid out", styled, arranged)
	}
}

// A display or position declaration is the one fact a held row's cascade
// could carry that changes how it takes part in its column's layout, so
// a sheet declaring one brings every held row back to the cascade: the
// pass cannot know the row flows in without asking.
func TestADisplayDeclarationBringsHeldRowsToTheCascade(t *testing.T) {
	loadCSS(t, `row { display: flex; }`)
	p := newLazyPage(t, 400, true, true)
	styledHeld := 0
	for _, r := range p.rows {
		if ArrangeCount(r) > 0 {
			continue
		}
		styledHeld += RestyleCount(r)
	}
	if styledHeld == 0 {
		t.Error("a sheet declaring display styled none of the held rows, want the cascade its flow comes from")
	}
}

// A scroll step styles what it lays out and nothing else: the rows the
// reach newly meets, in the frame they land in. A step that lands no row
// styles none, and no step styles a row it leaves held.
func TestAScrollStepStylesOnlyWhatItLaysOut(t *testing.T) {
	loadCSS(t, `label { color: #cccccc; } row:hover { background-color: #1a1a1a; }`)
	p := newLazyPage(t, 400, true, true)
	for step := range 40 {
		if p.sc.AxisRange(Column).Offset >= p.sc.AxisRange(Column).Total {
			break
		}
		styled, arranged := RestyleCount(p.sc), ArrangeCount(p.sc)
		p.sc.ScrollBy(0, 1)
		p.layout()
		styled, arranged = RestyleCount(p.sc)-styled, ArrangeCount(p.sc)-arranged
		if styled > arranged {
			t.Fatalf("scroll step %d styled %d widgets and arranged %d, want no style beyond the widgets it laid out", step, styled, arranged)
		}
	}
}

// Hovering a row restyles that row and what a selector reads of it,
// never the page: a pointer crossing a long list costs its two rows, not
// the rows between them.
func TestHoveringARowRestylesOnlyThatRow(t *testing.T) {
	loadCSS(t, `row:hover { background-color: #1a1a1a; } row:hover label { color: #ffffff; }`)
	p := newLazyPage(t, 400, true, true)
	row := p.rows[3]
	styled := RestyleCount(p.sc)
	setHoverChain(nil, row)
	if got, limit := RestyleCount(p.sc)-styled, CountWidgets(row); got > limit {
		t.Errorf("hovering a row of %d widgets styled %d, want no more than the row itself", limit, got)
	}
	styled = RestyleCount(p.sc)
	setHoverChain(row, p.rows[5])
	if got, limit := RestyleCount(p.sc)-styled, CountWidgets(p.rows[3])+CountWidgets(p.rows[5]); got > limit {
		t.Errorf("moving the hover two rows down styled %d widgets, want the two rows' %d", got, limit)
	}
}
