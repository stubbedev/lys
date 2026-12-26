package settings

import (
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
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
	id := c.spec.identity
	if id == nil || !id.unique || cd.identity == nil || i >= len(c.local) {
		return
	}
	s := valueText(c.local[i][id.key])
	if s != "" && c.keyCount(id.key, s) > 1 {
		cd.identity.marked().AddClass(css.Error)
		cd.identity.marked().SetTooltip(locale.T().Get("settings-toast-preset-id-duplicate"))
		return
	}
	cd.identity.marked().RemoveClass(css.Error)
	cd.identity.marked().SetTooltip("")
}

// keyCount is how many items hold value under key.
func (c *cardList) keyCount(key, value string) int {
	n := 0
	for _, m := range c.local {
		if valueText(m[key]) == value {
			n++
		}
	}
	return n
}

// addClash builds card i's clash row, last in the card, the first time
// its value clashes.
func (c *cardList) addClash(cd *card, i int) {
	cd.clash = gapBox(widget.Row)
	cd.clash.AddClass("card-clash")
	cd.clash.SetPadding(cardInsets())
	cd.clashMsg = c.k.label("", css.Caption, css.Warning)
	cd.clashMsg.SetWrap(true)
	cd.clash.AppendAligned(cd.clashMsg, true, widget.AlignCenter)
	cd.clashFix = c.k.secondaryButton(locale.T().Get("settings-clash-replace"), func() { c.replace(i) })
	cd.clash.AppendAligned(cd.clashFix, false, widget.AlignCenter)
	cd.root.Append(cd.clash, false)
}

// markClashes marks the cards whose clashKey value another card, or a
// value outside the list, holds. The clashes are found when a built
// card first asks for them, so a list none of whose cards is built yet
// reads no chord.
func (c *cardList) markClashes() {
	if c.spec.clashKey == "" {
		return
	}
	c.partners = nil
	for i, cd := range c.cards {
		c.markClash(i, cd)
	}
}

// clashPartners is, for each item, the index of the value its clashKey
// value clashes with, the list's items first and the values outside it
// after, or -1.
func (c *cardList) clashPartners() []int {
	if c.partners != nil {
		return c.partners
	}
	all := make([]string, len(c.local))
	for i, m := range c.local {
		all[i] = valueText(m[c.spec.clashKey])
	}
	for _, o := range c.clashOwners() {
		all = append(all, o.value)
	}
	c.partners = chordClashes(all, identifyChord)
	return c.partners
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
// the card or value it clashes with. A card built and never clashing
// builds no clash row.
func (c *cardList) markClash(i int, cd *card) {
	if c.spec.clashKey == "" || cd.root == nil || i >= len(c.local) {
		return
	}
	partners := c.clashPartners()
	if i >= len(partners) {
		return
	}
	p := partners[i]
	if p < 0 {
		if cd.clash != nil {
			cd.clash.SetVisible(false)
		}
		return
	}
	if cd.clash == nil {
		c.addClash(cd, i)
	}
	cd.clash.SetVisible(true)
	values := len(c.local)
	inside := p < values
	cd.clashFix.SetVisible(inside)
	other := ""
	if inside {
		other = c.spec.title(c.local[p], p+1)
	} else {
		other = c.clashOwners()[p-values].owner()
	}
	cd.clashMsg.SetText(clashText(valueText(c.local[i][c.spec.clashKey]), other))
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
	if c.spec.reset == nil || cd.reset.button == nil || i >= len(c.local) {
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
	partners := c.clashPartners()
	if i >= len(partners) || partners[i] < 0 || partners[i] >= len(c.local) {
		return
	}
	p := partners[i]
	delete(c.local[p], c.spec.clashKey)
	if p < len(c.cards) {
		for _, ctl := range c.cards[p].controls {
			ctl.refresh()
		}
	}
	c.retitle(p)
	c.commit()
}
