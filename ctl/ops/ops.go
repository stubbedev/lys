// Package ops lists every noun of lysctl. A noun is a package beside this
// one and a line here.
package ops

import (
	"github.com/stubbedev/lys/ctl/dial"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/ctl/ops/account"
	"github.com/stubbedev/lys/ctl/ops/agent"
	"github.com/stubbedev/lys/ctl/ops/app"
	"github.com/stubbedev/lys/ctl/ops/audio"
	"github.com/stubbedev/lys/ctl/ops/auth"
	"github.com/stubbedev/lys/ctl/ops/bar"
	"github.com/stubbedev/lys/ctl/ops/bluetooth"
	"github.com/stubbedev/lys/ctl/ops/calendar"
	"github.com/stubbedev/lys/ctl/ops/capture"
	"github.com/stubbedev/lys/ctl/ops/clipboard"
	"github.com/stubbedev/lys/ctl/ops/compositor"
	"github.com/stubbedev/lys/ctl/ops/config"
	"github.com/stubbedev/lys/ctl/ops/contact"
	"github.com/stubbedev/lys/ctl/ops/file"
	"github.com/stubbedev/lys/ctl/ops/focus"
	"github.com/stubbedev/lys/ctl/ops/icon"
	"github.com/stubbedev/lys/ctl/ops/idle"
	"github.com/stubbedev/lys/ctl/ops/input"
	"github.com/stubbedev/lys/ctl/ops/launcher"
	"github.com/stubbedev/lys/ctl/ops/login"
	"github.com/stubbedev/lys/ctl/ops/mail"
	"github.com/stubbedev/lys/ctl/ops/media"
	"github.com/stubbedev/lys/ctl/ops/network"
	"github.com/stubbedev/lys/ctl/ops/note"
	"github.com/stubbedev/lys/ctl/ops/notification"
	"github.com/stubbedev/lys/ctl/ops/output"
	"github.com/stubbedev/lys/ctl/ops/portal"
	"github.com/stubbedev/lys/ctl/ops/power"
	"github.com/stubbedev/lys/ctl/ops/secret"
	"github.com/stubbedev/lys/ctl/ops/session"
	"github.com/stubbedev/lys/ctl/ops/shell"
	"github.com/stubbedev/lys/ctl/ops/system"
	"github.com/stubbedev/lys/ctl/ops/todo"
	"github.com/stubbedev/lys/ctl/ops/tray"
	"github.com/stubbedev/lys/ctl/ops/vault"
	"github.com/stubbedev/lys/ctl/ops/vpn"
	"github.com/stubbedev/lys/ctl/ops/wallpaper"
	"github.com/stubbedev/lys/ctl/ops/widget"
	"github.com/stubbedev/lys/ctl/ops/wifi"
	"github.com/stubbedev/lys/ctl/ops/window"
	"github.com/stubbedev/lys/ctl/ops/workspace"
	settings "github.com/stubbedev/lys/desktop/config"
)

// Nouns is every noun, on the services c reaches.
func Nouns(c *dial.Connections) []op.Noun {
	return []op.Noun{
		account.Noun(c),
		agent.Noun(),
		app.Noun(c),
		audio.Noun(c),
		auth.Noun(c),
		bar.Noun(c),
		bluetooth.Noun(c),
		calendar.Noun(c),
		capture.Noun(c),
		clipboard.Noun(c),
		compositor.Noun(),
		config.Noun(settings.StderrDiagnostics),
		contact.Noun(c),
		file.Noun(c),
		focus.Noun(c),
		icon.Noun(c),
		idle.Noun(c),
		input.Noun(),
		launcher.Noun(c),
		login.Noun(),
		mail.Noun(c),
		media.Noun(c),
		network.Noun(c),
		note.Noun(c),
		notification.Noun(c),
		output.Noun(c),
		portal.Noun(c),
		power.Noun(c),
		secret.Noun(c),
		session.Noun(c),
		shell.Noun(c),
		system.Noun(),
		todo.Noun(c),
		tray.Noun(c),
		vault.Noun(c),
		vpn.Noun(c),
		wallpaper.Noun(c),
		widget.Noun(c),
		wifi.Noun(c),
		window.Noun(),
		workspace.Noun(),
	}
}
