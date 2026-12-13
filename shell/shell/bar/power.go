package bar

import (
	"errors"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/ui/widget"
)

// power is the icon-only power module: its bindings run the session
// commands, and the native `:menu` binding opens the power menu.
type powerModule struct {
	ctx ModuleContext
	btn *barButton
}

func newPower(ctx ModuleContext) (Module, error) {
	cfg := ctx.Config.Power
	ic := barview.Icon(cfg.Icon())
	if ic == nil {
		return nil, errors.New("power: icon-show is off and there is nothing to render")
	}
	return &powerModule{ctx: ctx, btn: newBarButton(ctx, ic, "")}, nil
}

func (m *powerModule) Root() widget.Widget { return m.btn }

func (m *powerModule) button() *barButton { return m.btn }

// RunAction intercepts the native :menu verb: it opens the power menu
// in-process.
func (m *powerModule) RunAction(action config.ClickAction) {
	if action.Kind == config.ClickShell && action.Command == ":menu" {
		if m.ctx.PowerMenu != nil {
			m.ctx.PowerMenu.Show()
		}
		return
	}
	runClickAction(m.ctx, action)
}
