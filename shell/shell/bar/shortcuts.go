package bar

import (
	"log"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/lib/shellbus"
	"github.com/stubbedev/lys/shell/service/shellipc"
	"github.com/stubbedev/lys/ui/app"
)

type shellShortcut struct {
	id, description, trigger string
	press                    func()
}

type shortcutRegistrar func(id, appID, description, trigger string, on func(pressed bool, unixSec uint64), done func(*app.GlobalShortcut, error))

func registerShellShortcuts(register shortcutRegistrar, shortcuts []shellShortcut) (stop func()) {
	var live []*app.GlobalShortcut
	for _, sc := range shortcuts {
		register(sc.id, shellbus.AppID, sc.description, sc.trigger, func(pressed bool, _ uint64) {
			if pressed {
				sc.press()
			}
		}, func(s *app.GlobalShortcut, err error) {
			if err != nil {
				log.Printf("shortcut %s: %v; the CLI still opens it", sc.id, err)
				return
			}
			live = append(live, s)
		})
	}
	return func() {
		for _, s := range live {
			s.Destroy()
		}
	}
}

type barVisibility interface {
	hide(output string) error
	show(output string) error
	toggle(output string) error
}

// onEveryBar is a press that makes change to every bar.
func onEveryBar(change func(output string) error) func() {
	return func() {
		if err := change(""); err != nil {
			log.Printf("bar shortcut: %v", err)
		}
	}
}

func shellShortcuts(openLauncher, toggleDashboard func(), bars barVisibility) []shellShortcut {
	return []shellShortcut{
		{id: shellipc.ShortcutLauncher, description: shelllocale.T("shortcut-launcher"), trigger: "SUPER+Space", press: openLauncher},
		{id: "dashboard", description: shelllocale.T("shortcut-dashboard"), trigger: "SUPER+A", press: toggleDashboard},
		{id: "bar-hide", description: shelllocale.T("shortcut-bar-hide"), press: onEveryBar(bars.hide)},
		{id: "bar-show", description: shelllocale.T("shortcut-bar-show"), press: onEveryBar(bars.show)},
		{id: "bar-toggle", description: shelllocale.T("shortcut-bar-toggle"), press: onEveryBar(bars.toggle)},
	}
}
