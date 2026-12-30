package settings

import (
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

// searchKey takes the API key of who searches the web for the agents, and says
// whether there is one. The key itself is never shown.
type searchKey struct {
	onBox
	k       *kit
	slot    slot[string]
	of      config.AgentSearchProvider
	label   *widget.ButtonContent
	remove  *widget.Button
	outcome *inlineState
}

func newSearchKey(k *kit, s slot[string]) *searchKey {
	c := &searchKey{k: k, slot: s, outcome: k.inlineState()}
	c.root = rootBox{gapBox(widget.Column), owned{c}}
	var enter *widget.Button
	enter, c.label = k.contentButton(roleSecondary, symbolic.KeyRound, locale.T().Get("settings-agents-search-key-add"), c.ask)
	c.remove = k.removeButton("settings-agents-search-key-remove", c.askRemove)
	line := gapBox(widget.Row)
	line.AppendAligned(enter, false, widget.AlignCenter)
	line.AppendAligned(c.remove, false, widget.AlignCenter)
	c.root.AppendAligned(line, false, widget.AlignEnd)
	c.root.Append(c.outcome.widget(), false)
	c.show(false)
	c.refresh()
	return c
}

func (c *searchKey) refresh() {
	if of := config.AgentSearchProvider(c.slot.shown()); of != c.of {
		c.of = of
		c.outcome.Clear()
		c.show(false)
		c.look()
	}
}

func (c *searchKey) show(held bool) {
	key := "settings-agents-search-key-add"
	if held {
		key = "settings-agents-search-key-replace"
	}
	c.label.SetLabel(locale.T().Get(key))
	c.remove.SetVisible(held)
}

// look finds out whether there is a key.
func (c *searchKey) look() {
	of := c.of
	if !of.NeedsKey() {
		return
	}
	type found struct {
		held bool
		err  error
	}
	async(c.k, func() found {
		held, err := c.k.holdsAPIKey(agentSearchKey(of))
		return found{held, err}
	}, func(f found) {
		if of != c.of {
			return
		}
		if f.err != nil {
			c.outcome.Error(locale.T().Get("settings-agents-search-key-unread"), f.err, c.look)
			return
		}
		c.outcome.Clear()
		c.show(f.held)
	})
}

func (c *searchKey) name() string {
	return locale.T().Get(config.EnumLabelKey("AgentSearchProvider", string(c.of)))
}

func (c *searchKey) ask() {
	t, of := locale.T(), c.of
	key, row := c.k.apiKeyField()
	fields := widget.NewItemGroup()
	fields.Append(row)
	says := c.k.inlineState()
	content := gapBox(widget.Column)
	content.Append(fields, false)
	content.Append(says.widget(), false)
	busy := false
	_, err := c.k.openDialog("enter an API key", dialogSpec{
		title: t.Get("settings-agents-search-key-of", i18n.Str("provider", c.name())), width: passwordDialogWidth,
		content: content, focus: key, apply: t.Get("settings-launcher-ai-provider-save"),
		submit: func(closeDialog func()) {
			text := []byte(key.Text())
			if busy {
				return
			}
			if len(text) == 0 {
				says.Error(t.Get("settings-agents-search-key-empty"), nil, nil)
				return
			}
			busy = true
			says.Loading(t.Get("settings-launcher-ai-saving"))
			async(c.k, func() error {
				defer clear(text)
				return c.k.storeAPIKey(agentSearchKey(of), text)
			}, func(err error) {
				busy = false
				if err != nil {
					says.Error(t.Get("settings-launcher-ai-key-save-failed"), err, nil)
					return
				}
				closeDialog()
				c.look()
			})
		},
		onClosed: func() { key.SetText("") },
	})
	if err != nil {
		c.outcome.Error(t.Get("settings-launcher-ai-key-save-failed"), err, nil)
	}
}

func (c *searchKey) askRemove() {
	failed := func(err error) {
		c.outcome.Error(locale.T().Get("settings-launcher-ai-key-remove-failed"), err, nil)
	}
	of := c.of
	err := c.k.confirm("remove an API key", "settings-agents-search-key-remove", func() {
		async(c.k, func() error { return c.k.deleteAPIKey(agentSearchKey(of)) }, func(err error) {
			if err != nil {
				failed(err)
				return
			}
			c.look()
		})
	}, i18n.Str("provider", c.name()))
	if err != nil {
		failed(err)
	}
}
