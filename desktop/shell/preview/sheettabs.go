package preview

import (
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/desktop/dochelper"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
)

// sheetTabs are a workbook's sheets as tabs over the foot of its pages,
// as a spreadsheet shows them: a click on one scrolls to its sheet's
// first page, and the tab of the sheet across the middle of the
// viewport is the one marked.
type sheetTabs struct {
	font  render.Font
	bar   *widget.Scroll
	row   *widget.Box
	tabs  []*widget.ToggleButton
	pages []int
}

func newSheetTabs(font render.Font) *sheetTabs {
	th := widget.Current()
	t := &sheetTabs{font: font, row: widget.NewBox(widget.Row, th.Spacing, th.Padding)}
	t.bar = widget.NewScroll(t.row)
	t.bar.AddClass(css.Toolbar, "preview-sheets")
	t.bar.SetVisible(false)
	return t
}

// show makes a tab of each sheet of info, a workbook's, whose entry of
// its outline leads to the sheet's first page, each scrolling there
// through goTo; anything but a workbook shows none.
func (t *sheetTabs) show(info dochelper.Info, goTo func(page int)) {
	t.row.Clear()
	t.tabs, t.pages = nil, nil
	if info.Layout == dochelper.Sheets {
		for _, o := range info.Outline {
			if o.Page < 0 {
				continue
			}
			page := o.Page
			tab := widget.NewToggleButton(widget.NewLabel(widget.TextFace{Font: t.font, Px: widgets.TextPx(styling.Caption, 1)}, o.Title, 0), 0, 0)
			tab.AddClass(css.Flat, "preview-sheet")
			tab.SetAccessibleName(o.Title)
			tab.OnClick = func() { goTo(page) }
			t.row.Append(tab, false)
			t.tabs, t.pages = append(t.tabs, tab), append(t.pages, page)
		}
	}
	t.bar.SetVisible(len(t.tabs) > 0)
	t.bar.SetSizeRequest(-1, t.row.Measure(widget.Column, widget.Unknown).Nat)
	t.mark(0)
}

// mark marks the tab of the sheet page is on: the last that starts at
// or before it.
func (t *sheetTabs) mark(page int) {
	at := -1
	for i, first := range t.pages {
		if first <= page {
			at = i
		}
	}
	for i, tab := range t.tabs {
		if tab.Active() != (i == at) {
			tab.SetActive(i == at)
		}
	}
}

// marked is the sheet whose tab is marked, -1 for none.
func (t *sheetTabs) marked() int {
	for i, tab := range t.tabs {
		if tab.Active() {
			return i
		}
	}
	return -1
}
