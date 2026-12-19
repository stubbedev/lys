package files

import (
	"slices"

	"github.com/stubbedev/lys/files/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// tabCommands are what the tab bar's menu, its New Tab button and the
// tab keys run.
type tabCommands struct {
	newTab, reopen *widget.Action
	closeTab       *widget.ParamAction[*widget.TabPage]
}

// tabItems is the menu of the tab of p.
func (f *Files) tabItems(p *widget.TabPage) []widget.MenuItem {
	tr := locale.T()
	return []widget.MenuItem{
		widget.ActionItem(tr.Get("files-new-tab"), f.cmd.newTab),
		widget.ActionItem(tr.Get("files-reopen-tab"), f.cmd.reopen),
		widget.MenuSeparator(),
		widget.ActionItem(tr.Get("files-close-tab"), f.cmd.closeTab.Target(p)),
	}
}

// tabMenu is the tab bar with each tab's context menu, opening under
// the tab a right click or the Menu key lands on; the bar between and
// after the tabs has none.
type tabMenu struct {
	*widget.Box
	bar   *widget.TabBar
	face  widget.TextFace
	items func(*widget.TabPage) []widget.MenuItem
}

func newTabMenu(bar *widget.TabBar, face widget.TextFace, items func(*widget.TabPage) []widget.MenuItem) *tabMenu {
	m := &tabMenu{Box: widget.NewBox(widget.Row, 0, 0), bar: bar, face: face, items: items}
	m.Append(bar, true)
	return m
}

// OpenContextMenu implements widget.ContextMenuOpener.
func (m *tabMenu) OpenContextMenu(at widget.Point) {
	tabs := m.bar.Tabs()
	i := slices.IndexFunc(tabs, func(t widget.Widget) bool { return t.(widget.Boundser).Bounds().Contains(at.X, at.Y) })
	if i < 0 {
		return
	}
	widget.OpenMenu(m, tabs[i].(widget.Boundser), m.face, m.items(m.bar.View().Pages()[i]), widget.MenuOptions{})
}
