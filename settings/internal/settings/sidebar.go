package settings

import (
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// sidebar is lys-ui's sidebar that also says which page's row the
// pointer is over, so the window can build that page before the click.
type sidebar struct {
	*widget.Sidebar
	// rows are the pages' ids by the icon leading each one's row, and
	// byButton by the row's button, once a hit found it.
	rows     map[*widget.Icon]string
	byButton map[widget.Widget]string
	// onHover hears the id of the page whose row the pointer is over, ""
	// once it is over none.
	onHover func(id string)
}

// HitTest is the sidebar's, telling onHover whose row p is over.
func (s *sidebar) HitTest(p widget.Point) widget.Widget {
	hit := s.Sidebar.HitTest(p)
	if s.onHover != nil {
		s.onHover(s.rowOf(hit))
	}
	return hit
}

// rowOf is the id of the page whose row hit is, "" for anything else: a
// row is the button holding its icon in its line.
func (s *sidebar) rowOf(hit widget.Widget) string {
	if _, ok := hit.(*widget.Button); !ok {
		return ""
	}
	if id, ok := s.byButton[hit]; ok || len(s.byButton) == len(s.rows) {
		return id
	}
	for icon, id := range s.rows {
		if line, ok := icon.Parent().(interface{ Parent() widget.Widget }); ok && line.Parent() == hit {
			s.byButton[hit] = id
			return id
		}
	}
	return ""
}

// newSidebar is Sidebar on lys-ui's sidebar beside content: the title over
// the search field, one collapsible group per nav section with active
// open, and the reset-all button. Picking a page reports its id to onNavigate; the
// footer button runs onResetAll.
func newSidebar(k *kit, sections []navSection, active string, content, search widget.Widget, onNavigate func(id string), onResetAll func()) *sidebar {
	t := locale.T()
	s := &sidebar{Sidebar: widget.NewSidebar(k.face, content), rows: map[*widget.Icon]string{}, byButton: map[widget.Widget]string{}}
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
			icon := k.icon(p.icon, "sidebar-item-icon")
			s.rows[icon] = id
			items = append(items, widget.SidebarItem{
				Label:      t.Get(p.navKey),
				ID:         id,
				Icon:       icon,
				Active:     id == active,
				OnActivate: func() { onNavigate(id) },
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
