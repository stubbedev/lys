package settings

import (
	"log"
	"slices"

	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/ui/widget"
)

type configWatcher interface{ configChanged() }

// draftWatcher is an extra that follows every edit of the page's rows as
// it is made, before the backend has stored it.
type draftWatcher interface{ draftChanged() }

func (p *settingsPage) edited() {
	p.showSections()
	for _, e := range p.extras {
		if d, ok := e.configWatcher.(draftWatcher); ok {
			p.k.store.log.during(e.reads, d.draftChanged)
		}
	}
}

// dependentRow is a row that follows another field: enabled, or shown
// when it hides, while its condition holds; governing is the row editing
// that field.
// unmetCondition is what a row does while its condition does not hold.
type unmetCondition uint8

const (
	unmetDisables unmetCondition = iota
	unmetHides
)

type dependentRow struct {
	row       *fieldRow
	on        rowCondition
	value     valuePlace
	unmet     unmetCondition
	governing *fieldRow
}

func (d dependentRow) hides() bool { return d.unmet == unmetHides }

func (d dependentRow) holds() bool { return d.on.holds(d.value) }

// shownBox is a part of the page that shows or hides: a section's place
// in it.
type shownBox interface {
	widget.Widget
	Visible() bool
	SetVisible(bool)
}

type sectionCondition struct {
	box      shownBox
	when     func(s store) bool
	hardware wmipc.DeviceClass
	revealed bool
	first    int
	n        int
}

// foldedSection is a collapsible section of the page: its disclosure,
// its card, and the targets its rows are, a reveal of which opens it and
// builds the rows its places wait for.
type foldedSection struct {
	*disclosure
	group *widget.Box
	first int
	n     int
}

func (p *settingsPage) showSections() {
	for _, c := range p.sections {
		c.box.SetVisible((c.when == nil || c.when(p.k.store)) && (c.revealed || p.pointers.allows(c.hardware)))
	}
	for _, d := range p.dependent {
		if d.hides() {
			if d.governing == nil {
				continue
			}
			d.row.root.SetVisible(p.inEffect(d.row))
			continue
		}
		d.row.root.SetEnabled(d.holds())
	}
}

// inEffect is whether row shows: what it follows holds, and the row editing
// that shows too. A row can follow its own field, a list shown while it holds
// something.
func (p *settingsPage) inEffect(row *fieldRow) bool {
	for _, d := range p.dependent {
		if d.row == row && d.hides() && (!d.holds() || d.governing != row && !p.inEffect(d.governing)) {
			return false
		}
	}
	return true
}

func (p *settingsPage) follow(row *fieldRow, be backend, c rowCondition, unmet unmetCondition) {
	if !c.set() {
		return
	}
	p.dependent = append(p.dependent, dependentRow{row: row, on: c, value: be.place(c.path), unmet: unmet})
}

// governDependents finds, for each dependent row, the row editing the
// field it follows; a condition over a field the page has no row for is a
// page bug. The row it follows may stand in a part of the page built
// later, its own folded section among them: it governs the row once that
// part lands.
func (p *settingsPage) governDependents() {
	for i, d := range p.dependent {
		if d.governing != nil {
			continue
		}
		at := slices.IndexFunc(p.rows, func(r *fieldRow) bool { return r.path == d.on.path && !r.action })
		if at < 0 {
			if p.unbuilt > 0 || p.held > 0 {
				continue
			}
			log.Panicf("settings: the row %q follows %q, which has no row on its page", d.row.path, d.on.path)
		}
		p.dependent[i].governing = p.rows[at]
	}
}

type notifyingBackend struct {
	backend
	changed func()
}

func (b notifyingBackend) place(path string) valuePlace {
	return notifiedPlace{b.backend.place(path), b.changed}
}

type notifiedPlace struct {
	valuePlace
	changed func()
}

func (p notifiedPlace) told(err error) error {
	p.changed()
	return err
}

func (p notifiedPlace) set(v any) error { return p.told(p.valuePlace.set(v)) }
func (p notifiedPlace) unset() error    { return p.told(p.valuePlace.unset()) }
