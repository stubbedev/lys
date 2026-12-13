package settings

import (
	"slices"

	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// validate marks the card a list asks to mark: a duplicate key, a clash
// and a reset. A card the layout has yet to build is marked when it is.
func (c *cardList) validate() {
	c.markClashes()
	c.markResets()
	for i, cd := range c.cards {
		c.markUnique(i, cd)
	}
}

// markUnique marks card i's identity with the error class and tooltip
// while its unique key repeats another card's.
func (c *cardList) markUnique(i int, cd *card) {
	if c.spec.unique == "" || cd.identity == nil || i >= len(c.local) {
		return
	}
	w, ok := cd.identity.(interface {
		AddClass(...string)
		RemoveClass(...string)
		SetTooltip(string)
	})
	if !ok {
		return
	}
	s, _ := c.local[i][c.spec.unique].(string)
	if s != "" && c.keyCount(s) > 1 {
		w.AddClass(css.Error)
		w.SetTooltip(locale.T().Get("settings-toast-preset-id-duplicate"))
		return
	}
	w.RemoveClass(css.Error)
	w.SetTooltip("")
}

// keyCount is how many items hold value under the list's unique key.
func (c *cardList) keyCount(value string) int {
	n := 0
	for _, m := range c.local {
		if s, _ := m[c.spec.unique].(string); s == value {
			n++
		}
	}
	return n
}

func (c *cardList) addClash(cd *card, i int) {
	if c.spec.clashKey == "" {
		return
	}
	cd.clash = gapBox(widget.Row)
	cd.clash.AddClass("card-clash")
	cd.clash.SetPadding(cardInsets())
	cd.clashMsg = c.k.label("", css.Caption, css.Warning)
	cd.clashMsg.SetWrap(true)
	cd.clash.AppendAligned(cd.clashMsg, true, widget.AlignCenter)
	cd.clashFix = c.k.secondaryButton(locale.T().Get("settings-clash-replace"), func() { c.replace(i) })
	cd.clash.AppendAligned(cd.clashFix, false, widget.AlignCenter)
	cd.clash.SetVisible(false)
	cd.root.Append(cd.clash, false)
}

// markClashes marks the cards whose clashKey value another card, or a
// value outside the list, holds.
func (c *cardList) markClashes() {
	if c.spec.clashKey == "" {
		return
	}
	values := make([]string, len(c.local))
	for i, m := range c.local {
		values[i], _ = m[c.spec.clashKey].(string)
	}
	all := slices.Clone(values)
	for _, o := range c.clashOwners() {
		all = append(all, o.value)
	}
	c.partners = chordClashes(all, identifyChord)
	for i, cd := range c.cards {
		c.markClash(i, cd)
	}
}

// clashOwners are the values outside the list a card's clashKey value
// clashes with too.
func (c *cardList) clashOwners() []clashOwner {
	if c.spec.clashOthers == nil {
		return nil
	}
	return c.spec.clashOthers()
}

// markClash marks card i with the clash its clashKey value makes, and
// the card or value it clashes with.
func (c *cardList) markClash(i int, cd *card) {
	if c.spec.clashKey == "" || cd.clash == nil || i >= len(c.local) || i >= len(c.partners) {
		return
	}
	p := c.partners[i]
	cd.clash.SetVisible(p >= 0)
	if p < 0 {
		return
	}
	values := len(c.local)
	inside := p < values
	cd.clashFix.SetVisible(inside)
	other := ""
	if inside {
		other = c.spec.title(c.local[p], p+1)
	} else {
		other = c.clashOwners()[p-values].owner
	}
	value, _ := c.local[i][c.spec.clashKey].(string)
	cd.clashMsg.SetText(clashText(value, other))
}

// markResets shows the reset of each card with an item to go back to. A
// card the layout has yet to build shows it when it is.
func (c *cardList) markResets() {
	for i, cd := range c.cards {
		c.markReset(i, cd)
	}
}

// markReset shows card i's reset while there is an item to go back to.
func (c *cardList) markReset(i int, cd *card) {
	if c.spec.reset == nil || cd.reset.Button == nil || i >= len(c.local) {
		return
	}
	_, ok := c.spec.reset(c.local, i)
	cd.reset.show(ok)
}

// resetItem puts card i's item back to the one reset gives.
func (c *cardList) resetItem(i int) {
	if i >= len(c.local) || i >= len(c.cards) {
		return
	}
	item, ok := c.spec.reset(c.local, i)
	if !ok {
		return
	}
	c.local[i] = item
	for _, ctl := range c.cards[i].controls {
		ctl.refresh()
	}
	c.retitle(i)
	c.regroup(i)
	c.commit()
}

func (c *cardList) replace(i int) {
	if i >= len(c.partners) || c.partners[i] < 0 || c.partners[i] >= len(c.local) {
		return
	}
	p := c.partners[i]
	delete(c.local[p], c.spec.clashKey)
	if p < len(c.cards) {
		for _, ctl := range c.cards[p].controls {
			ctl.refresh()
		}
	}
	c.retitle(p)
	c.commit()
}
