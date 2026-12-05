package bar

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"

	"github.com/stubbedev/lys/shell/internal/appicons"
)

// cwsWindow is one compositor window as a backend reports it. order is
// the backend's window sort key ahead of the id: niri's scrolling
// (column, tile), zero for sway (id order).
type cwsWindow struct {
	id           uint64
	workspace    uint64
	hasWorkspace bool
	app          appicons.Window
	urgent       bool
	order        [2]int
}

// shownWindows is windows as the strip shows them, each with the app
// icon the view resolves for it when the strip shows app icons.
func (m *cwsView) shownWindows(windows []cwsWindow) []barview.WorkspaceWindow {
	out := make([]barview.WorkspaceWindow, len(windows))
	for i, w := range windows {
		out[i] = barview.WorkspaceWindow{ID: w.id, Workspace: w.workspace, HasWorkspace: w.hasWorkspace, Urgent: w.urgent, Order: w.order}
		if m.cfg.AppIconsShow {
			out[i].Icon = m.icons.Resolve(w.app)
		}
	}
	return out
}

func cwsFollowsTitles(cfg config.CompositorWorkspacesConfig) bool {
	return cfg.AppIconsShow && appicons.HasTitlePatterns(cfg.AppIconMap)
}
