package settings

import (
	"context"

	"github.com/stubbedev/lys/desktop/config"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/launcherbus"
	"github.com/stubbedev/lys/ui/widget"
)

const clearHistoryKey = "settings-launcher-clear-history"

// clearHistoryOver has the shell forget every launch the launcher ranks by.
func clearHistoryOver(dial func() (*dbus.Conn, error)) error {
	return askShell(dial, func(ctx context.Context, conn *dbus.Conn) error {
		return launcherbus.NewClient(conn).ClearHistory(ctx)
	})
}

// clearHistoryRow asks before lys-shell forgets the launcher's history.
func clearHistoryRow() rowSpec {
	return field("launcher.history.enable", withKey(clearHistoryKey), func(r *rowSpec) {
		r.action = true
		r.editor = func(k *kit, _ valuePlace, _ config.FieldMeta) control { return newClearHistory(k) }
	})
}

type clearHistory struct {
	onBox
	k       *kit
	button  *widget.Button
	outcome *inlineState
}

func newClearHistory(k *kit) *clearHistory {
	c := &clearHistory{k: k, outcome: k.inlineState()}
	c.root = rootBox{gapBox(widget.Row), owned{c}}
	c.button = k.destructiveButton(locale.T().Get(clearHistoryKey+"-button"), c.ask)
	c.root.AppendAligned(c.button, false, widget.AlignCenter)
	c.root.Append(c.outcome.widget(), true)
	return c
}

func (c *clearHistory) refresh() {}

func (c *clearHistory) ask() {
	if err := c.k.confirm("clear the launcher history", clearHistoryKey, c.clear); err != nil {
		c.show(err)
	}
}

func (c *clearHistory) clear() {
	c.button.SetEnabled(false)
	async(c.k, c.k.clearHistory, func(err error) {
		c.button.SetEnabled(true)
		c.show(err)
	})
}

func (c *clearHistory) show(err error) {
	t := locale.T()
	if err != nil {
		c.outcome.Error(t.Get(clearHistoryKey+"-failed"), err, nil)
		return
	}
	c.outcome.Empty("", t.Get(clearHistoryKey+"-done"))
}
