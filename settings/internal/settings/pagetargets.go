package settings

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/ui/widget"
)

// sectionTargets is how many places a section's rows take among a page's
// targets: every row, and the rows nested in it.
func sectionTargets(rows []rowSpec) int {
	n := 0
	for _, r := range rows {
		n += len(r.flat())
	}
	return n
}

// reveal scrolls row i into view at the next layout and hands its
// control the keys through focus.
type nester interface {
	nestedRows() []*fieldRow
	showsNested() bool
}

// pendingNester is a nester that builds the rows of a group only when
// it shows: the specs of its rows, in the order the page numbers them,
// and what builds the row at one of them and shows it.
type pendingNester interface {
	nestedSpecs() []rowSpec
	buildNested(i int) *fieldRow
}

// nestSelector is a nester showing one group of its rows at a time,
// which brings forward the group row is in.
type nestSelector interface{ showNested(row *fieldRow) }

type nestHost struct {
	row   *fieldRow
	group nester
}

func (p *settingsPage) addTarget(row *fieldRow) {
	p.targets[p.takeTargets(1)] = row
	p.nestTargets(row)
}

// takeTargets takes n places among the page's targets and returns the
// first of them: the next n of the section being built, or n new ones at
// the end of the page.
func (p *settingsPage) takeTargets(n int) int {
	if p.placing {
		at := p.at
		p.at += n
		if p.at > p.end {
			log.Panicf("settings: the rows of a section took more places than the %d the page reserved for them", p.end)
		}
		return at
	}
	at := len(p.targets)
	p.targets = append(p.targets, make([]*fieldRow, n)...)
	return at
}

// hold makes place buildable by build, which fills it when a reveal or an
// open needs the row that belongs there.
func (p *settingsPage) hold(place int, build func() *fieldRow) {
	if p.buildable == nil {
		p.buildable = map[int]func() *fieldRow{}
	}
	p.buildable[place] = build
}

// nestTargets takes the places the rows of row's control hold after its
// own, and those of the rows they nest in turn.
func (p *settingsPage) nestTargets(row *fieldRow) {
	n, ok := row.ctl.(nester)
	if !ok {
		return
	}
	if lazy, ok := n.(pendingNester); ok {
		p.reserveTargets(row, n, lazy)
		return
	}
	if p.hosts == nil {
		p.hosts = map[*fieldRow]nestHost{}
	}
	for _, c := range n.nestedRows() {
		p.hosts[c] = nestHost{row, n}
		p.targets[p.takeTargets(1)] = c
		p.nestTargets(c)
	}
}

// reserveTargets takes the places of the rows a control builds when the
// group they are in shows, in the order the page numbers them, so the
// rows before and after them keep their places: building one fills its
// place and the control's hosts.
func (p *settingsPage) reserveTargets(row *fieldRow, group nester, lazy pendingNester) {
	for i, rs := range lazy.nestedSpecs() {
		place := p.takeTargets(len(rs.flat()))
		p.hold(place, func() *fieldRow {
			built := lazy.buildNested(i)
			if built == nil {
				return nil
			}
			p.targets[place] = built
			if p.hosts == nil {
				p.hosts = map[*fieldRow]nestHost{}
			}
			p.hosts[built] = nestHost{row, group}
			return built
		})
	}
}

func (p *settingsPage) shown(row *fieldRow) *fieldRow {
	out := row
	for h, ok := p.hosts[row]; ok; h, ok = p.hosts[h.row] {
		if !h.group.showsNested() {
			out = p.governing(h.row)
		}
	}
	return out
}

// inUse is the row a reveal lands on for row: itself, or, while it is
// hidden as having no effect, the row in use among those that hide it.
func (p *settingsPage) inUse(row *fieldRow) *fieldRow {
	for _, d := range p.dependent {
		if d.row == row && d.hides() && !p.inEffect(row) {
			return p.inUse(d.governing)
		}
	}
	return row
}

func (p *settingsPage) governing(group *fieldRow) *fieldRow {
	if i := slices.IndexFunc(p.targets, func(r *fieldRow) bool { return r != nil && r != group && !r.action && r.path == group.path }); i >= 0 {
		return p.targets[i]
	}
	return group
}

func (p *settingsPage) reveal(i int, focus func(widget.Widget)) *fieldRow {
	p.land(i)
	if i >= 0 && i < len(p.targets) && p.targets[i] == nil {
		if build, ok := p.buildable[i]; ok {
			build()
		}
	}
	if i < 0 || i >= len(p.targets) || p.targets[i] == nil {
		return nil
	}
	for j, c := range p.sections {
		if i >= c.first && i < c.first+c.n {
			p.sections[j].revealed = true
			c.box.SetVisible(true)
		}
	}
	for _, d := range p.advanced {
		if i >= d.first && i < d.first+d.n {
			d.setOpen(true)
		}
	}
	child := p.targets[i]
	for h, ok := p.hosts[child]; ok; h, ok = p.hosts[h.row] {
		if s, ok := h.group.(nestSelector); ok {
			s.showNested(child)
		}
		child = h.row
	}
	row := p.inUse(p.shown(p.targets[i]))
	give := func() {
		if target := widget.FirstFocusable(row.ctl.widget()); target != nil && focus != nil {
			focus(target)
		}
	}
	if row.root.Bounds().Empty() {
		p.revealing, p.focusing = row, give
		p.InvalidateLayout()
		return row
	}
	widget.RevealRect(row.widget(), row.root.Bounds())
	p.focusing = nil
	give()
	return row
}
