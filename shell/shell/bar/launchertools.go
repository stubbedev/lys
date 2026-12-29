package bar

import (
	"log"
	"time"

	"github.com/stubbedev/lys/desktop/colorformat"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/desktopnotify"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/shell/service/launcher/search"
)

// desktopNotifier posts the timers' notifications on the session bus,
// as the shell's other notices are.
type desktopNotifier struct{}

// Notify implements timers.Notifier.
func (desktopNotifier) Notify(summary, body string) {
	desktopnotify.Notify(desktopnotify.Notice{AppName: identity.Name, Summary: summary, Body: body, Icon: symbolic.Timer})
}

// newCalculations keeps the calculator's answers in the state directory
// env names; without one the launcher keeps none.
func newCalculations(env xdg.Env, now func() time.Time) search.CalculatorHistory {
	path, ok := search.CalcHistoryPath(env)
	if !ok {
		log.Print("launcher: no state directory: the calculator history is unavailable")
		return nil
	}
	return search.NewCalcHistory(path, now)
}

// themeBackground is the palette's background style draws with, nil
// without a style.
func themeBackground(style *barStyle) search.ThemeBackground {
	if style == nil || style.palette == nil {
		return nil
	}
	bg := style.palette.Bg
	return func() (colorformat.RGB, bool) { return colorformat.RGB{R: bg.R(), G: bg.G(), B: bg.B()}, true }
}
