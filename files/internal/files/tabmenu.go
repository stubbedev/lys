package files

import (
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
