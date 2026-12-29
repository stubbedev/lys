package vcard

import (
	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/itemsync"
)

// Rules are how the cards of an address book that is synced are compared,
// merged and copied: property by property, an address, a number or a
// category at a time, with its label. It implements itemsync.Rules.
type Rules struct{}

type grammar struct{}

func (grammar) Line(l contentline.Line) (part string, sort contentline.Sort) {
	switch l.Name {
	case propFullName, propName:
		return propName, contentline.Single
	case propEmail, propPhone, propLink, propAddress, propHandle, propMember, propAppleMember, propAppleDate,
		"X-ABRELATEDNAMES", "X-SOCIALPROFILE", "RELATED", "KEY", "LANG", "":
		return l.Name, contentline.Several
	case propNickname, contentline.PropCategories:
		return l.Name, contentline.Listed
	case propAppleLabel, propAppleCountry:
		return l.Name, contentline.About
	case contentline.PropProduct:
		return l.Name, contentline.Noise
	case propModified:
		return l.Name, contentline.Clock
	}
	return l.Name, contentline.Single
}

func (grammar) Component(c *contentline.Component) (key string, sort contentline.Sort) {
	return c.Name, contentline.Single
}

func (grammar) Excludes(_, _, _ *contentline.Component) bool { return false }

// Same implements itemsync.Rules.
func (Rules) Same(a, b itemsync.Content) bool { return contentline.SameFile(a.Data, b.Data, grammar{}) }

// Merge implements itemsync.Rules.
func (Rules) Merge(base, local, remote itemsync.Content) (itemsync.Content, bool) {
	merged, ok := contentline.MergeFile(base.Data, local.Data, remote.Data, grammar{})
	return itemsync.Content{Type: remote.Type, Data: merged}, ok
}

// Copy implements itemsync.Rules.
func (Rules) Copy(c itemsync.Content, id itemsync.ID) itemsync.Content {
	root, _, err := contentline.ParseKept([]byte(c.Data))
	if err != nil {
		return c
	}
	for _, card := range root.Named(compCard) {
		card.SetText(propUID, string(id))
	}
	return itemsync.Content{Type: c.Type, Data: string(root.Encode())}
}
