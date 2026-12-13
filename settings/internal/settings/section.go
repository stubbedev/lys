package settings

import (
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// sectionGap is how far apart a page sets its sections.
func sectionGap() int { return 3 * widget.Current().Spacing }

// sectionStack is a column of sections a panel builds itself, as far apart
// as a page's own.
func sectionStack() *widget.Box { return widget.NewBox(widget.Column, sectionGap(), 0) }

// newSection is a page section: its title, its description when it has
// one, and body on a card.
func newSection(k *kit, title string, body widget.Widget) *widget.Box {
	section, _ := newSectionParts(k, title, body)
	return section
}

func newSectionParts(k *kit, title string, body widget.Widget) (section, group *widget.Box) {
	section = gapBox(widget.Column)
	section.AddClass("settings-section")
	section.Append(sectionHead(k, title), false)
	group = sectionGroup(body)
	section.Append(group, false)
	return section, group
}

// collapsibleSection is a section folded away under its header: the
// title and description a section reads, the whole of them the
// disclosure's trigger, the card under them shown only while open. It
// starts closed.
func collapsibleSection(k *kit, title string, body widget.Widget) (section, group *widget.Box, fold *disclosure) {
	section = gapBox(widget.Column)
	section.AddClass("settings-section")
	group = sectionGroup(body)
	fold = k.headerDisclosure(sectionHead(k, title), false, group.SetVisible)
	fold.button.AddClass("settings-section-header")
	section.Append(fold.button, false)
	section.Append(group, false)
	return section, group, fold
}

// sectionHead is a section's title over its description, when it has
// one.
func sectionHead(k *kit, title string) *widget.Box {
	head := gapBox(widget.Column)
	head.Append(k.label(locale.T().Get(title), "settings-section-title", css.CaptionHeading, css.DimLabel), false)
	if desc := description(title); desc != "" {
		head.Append(k.note(desc, "settings-section-description"), false)
	}
	return head
}

// sectionGroup is a section's card around body.
func sectionGroup(body widget.Widget) *widget.Box {
	group := widget.NewBox(widget.Column, 0, 0)
	group.AddClass(css.Card)
	group.Append(body, false)
	return group
}
