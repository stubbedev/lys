package settings

import (
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// newSidebar is Sidebar on lys-ui's sidebar beside content: the title over
// the search field, one collapsible group per nav section with active
// open, and the reset-all button. Picking a page reports its id to onNavigate,
// a page's row taking or losing the pointer or the keys reports it to
// onHighlight; the footer button runs onResetAll.
func newSidebar(k *kit, sections []navSection, active string, content, search widget.Widget, onNavigate func(id string), onHighlight func(id string, on bool), onResetAll func()) *widget.Sidebar {
	t := locale.T()
	s := widget.NewSidebar(k.face, content)
	s.SetCollapse(widget.SidebarNone)
	s.SetNarrowWidth(0)

	th := widget.Current()
	title := widget.NewBox(widget.Row, th.Spacing, 0)
	title.AppendAligned(k.icon("ld-settings-symbolic", "sidebar-icon"), false, widget.AlignCenter)
	title.AppendAligned(k.label(t.Get("settings-title"), "sidebar-title", css.LargeText), false, widget.AlignCenter)
	header := widget.NewBox(widget.Column, th.Spacing, th.Padding)
	header.AddClass("sidebar-header")
	header.Append(title, false)
	header.Append(search, false)
	s.SetHeader(header)

	for _, sec := range sections {
		items := make([]widget.SidebarItem, 0, len(sec.pages))
		for _, p := range sec.pages {
			if p.unlisted && p.id != active {
				continue
			}
			id := p.id
			items = append(items, widget.SidebarItem{
				Label:       t.Get(p.navKey),
				ID:          id,
				Icon:        k.icon(p.icon, "sidebar-item-icon"),
				Active:      id == active,
				OnActivate:  func() { onNavigate(id) },
				OnHighlight: func(on bool) { onHighlight(id, on) },
			})
		}
		if len(items) == 0 {
			continue
		}
		s.AddCollapsibleGroup(t.Get(sec.key), k.icon(sec.tileIcon(), "sidebar-group-icon"), true, items...)
	}

	reset, _ := k.contentButton(roleQuiet, buttonRoles[roleReset].icon, t.Get("settings-reset-all"), onResetAll)
	reset.AddClass("sidebar-reset-all")
	s.SetFooter(reset)
	return s
}
