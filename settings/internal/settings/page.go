package settings

import (
	"errors"
	"log"
	"math"
	"slices"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// settingsPage is SettingsPage: the header and the sections in a
// scroll, refreshing its rows when the config changes. Its sections land
// as the layout of the page reaches them (pending.go), and a folded
// section's rows the first time its disclosure opens, so the frame that
// shows it builds what its first view meets.
type settingsPage struct {
	*widget.Scroll
	owned
	rows    []*fieldRow
	targets []*fieldRow
	hosts   map[*fieldRow]nestHost
	status  *wmStatus
	// revealing is the row the next layout scrolls into view.
	revealing *fieldRow
	focusing  func()
	releases  []func()
	// live says a release stops what runs while the page shows (a feed,
	// a device, a tick), which must not run on while it is hidden.
	live bool
	// closed says the page was released: the work off the loop it began
	// no longer writes into it.
	closed bool
	// awaitsWM says the page was built while lys-wm's config was being
	// opened, and is built again once it lands.
	awaitsWM  bool
	k         *kit
	sections  []*sectionCondition
	advanced  []*foldedSection
	dependent []dependentRow
	extras    []pageExtra
	// followed is how far the page has shown what changed in each config.
	followed [configFiles]config.Cursor
	pointers *pointerStrip
	// widths is the page's shared item widths, which the rows of every
	// section join, built now or later.
	widths *widget.ItemWidths
	// spins is the page's spin widths, which a part built after the page
	// joins (buildingOn).
	spins *spinWidths
	// places are the parts of the page the layout has yet to reach and
	// unbuilt counts those it still holds.
	places  []*pagePlace
	unbuilt int
	// landing is whether the page is laid out in one pass: whole, it
	// builds what it holds, folded sections' rows among it.
	landing pageLanding
	// held counts the folded sections whose rows the page holds until
	// their disclosure opens, and their places in its targets stay empty.
	held int
	// placing says the page is building the rows of a section it reserved
	// places for: at is the place the next target takes, end one past
	// the last of them.
	placing bool
	at, end int
	// buildable builds the target at a place a control that builds its
	// rows when they show left empty, until it does.
	buildable map[int]func() *fieldRow
}

// wmMissing is the card standing for lys-wm's settings while err keeps
// them from the page: reading while they are being opened, unreadable
// once they could not be.
func (k *kit) wmMissing(err error) *cardState {
	t := locale.T()
	s := k.cardState()
	if errors.Is(err, errWMOpening) {
		s.Loading(t.Get("settings-wm-reading"))
		return s
	}
	s.Unavailable(symbolic.NoApp, t.Get("settings-wm-unreadable"), err)
	return s
}

// pageLanding is how a page builds what its first view does not meet.
type pageLanding uint8

const (
	// landWhole builds the page in one pass, no frame building it.
	landWhole pageLanding = iota
	// landAcrossFrames builds each section past the first view as the
	// layout of the page reaches it (pending.go).
	landAcrossFrames
)

// buildPage lays out a page whole.
func buildPage(k *kit, spec pageSpec) *settingsPage { return buildPageIn(k, spec, landWhole) }

// buildPageIn lays out a page: its header and the parts its first view
// meets now, the rest as landing says.
func buildPageIn(k *kit, spec pageSpec, landing pageLanding) *settingsPage {
	k.builds++
	k.spins = newSpinWidths()
	defer func() { k.spins = nil }()
	t := locale.T()
	th := widget.Current()
	content := widget.NewBox(widget.Column, sectionGap(), 3*th.Padding)
	content.AddClass("settings-page")
	content.SetLazy(true)
	header := widget.NewBox(widget.Column, th.Spacing/2, 0)
	header.AddClass("settings-page-header")
	header.Append(k.label(t.Get(spec.section), "settings-breadcrumb", css.Caption, css.DimLabel), false)
	header.Append(k.label(t.Get(spec.header), "settings-page-title", css.H4), false)
	content.Append(header, false)
	content.Append(widget.NewSeparator(widget.Horizontal), false)
	p := &settingsPage{k: k, widths: widget.NewItemWidths(), spins: k.spins, landing: landing}
	p.followed = [configFiles]config.Cursor{shellConfig: k.store.svc.Changes(), wmConfig: k.wmChanges.Cursor()}
	defer buildingPage(k, p)()
	var be backend = k.store
	if spec.wm || spec.wmLead {
		w, err := k.wmBackend()
		if err != nil {
			missing := k.wmMissing(err)
			card := widget.NewBox(widget.Column, 0, 0)
			card.AddClass(css.Card)
			card.Append(widget.NewItemGroup(missing.widget()), false)
			content.Append(card, false)
			p.Scroll = k.pageScroll(content)
			return p
		}
		if spec.wm {
			be = w
		}
		p.status = newWMStatus(k, w)
		content.Append(p.status.widget(), false)
		if slices.ContainsFunc(spec.sections, func(s sectionSpec) bool { return s.hardware != "" }) {
			p.pointers = newPointerStrip(k, w)
			content.Append(p.pointers.widget(), false)
		}
	}
	if spec.lead != nil {
		content.Append(p.place(func(box *widget.Box) { box.Append(p.own(p.extra(func() widget.Widget { return spec.lead(k) })), false) }), false)
	}
	conditional := p.edited
	for _, s := range spec.sections {
		if len(s.rows) == 0 && len(s.links) == 0 {
			continue
		}
		content.Append(p.placeSection(sectionPlan{page: spec, section: s, be: be, conditional: conditional}), false)
	}
	if landing == landWhole {
		p.landAll()
	}
	p.finish()
	if p.pointers != nil {
		p.pointers.load(p.showSections)
	}
	if spec.footer != nil {
		content.Append(p.place(func(box *widget.Box) {
			box.Append(p.own(p.extra(func() widget.Widget { return spec.footer(k) })), false)
		}), false)
	}
	if groups := spec.relatedGroups(); len(groups) > 0 {
		content.Append(p.place(func(box *widget.Box) {
			if related, ok := relatedSection(k, groups); ok {
				box.Append(related, false)
			}
		}), false)
	}
	if landing == landWhole {
		p.landAll()
		p.finish()
	}
	p.Scroll = k.pageScroll(content)
	return p
}

// sectionPlan is what a section is built from: its page's spec and its
// own, the backend its rows read and write, and what a change of one
// runs.
type sectionPlan struct {
	page        pageSpec
	section     sectionSpec
	be          backend
	conditional func()
}

// placeSection holds a section out of the tree until the layout reaches
// it.
func (p *settingsPage) placeSection(plan sectionPlan) *pagePlace {
	return p.place(func(box *widget.Box) {
		if section := p.buildSection(plan, box); section != nil {
			box.Append(section, false)
		}
	})
}

// buildSection builds the section into the page at box, its place in it,
// and returns the widget showing it; a section with no row left to show
// after its links is none. A folded section's rows take their places in
// the page's targets now and build the first time its disclosure opens,
// so the frame that shows the page pays for its header alone.
func (p *settingsPage) buildSection(plan sectionPlan, box shownBox) *widget.Box {
	k, s := p.k, plan.section
	rows := widget.NewItemGroup()
	rows.SetWidths(p.widths)
	rows.SetLazy(true)
	var section, group *widget.Box
	var fold *disclosure
	if s.advanced {
		section, group, fold = collapsibleSection(k, s.title, rows)
	} else {
		section, group = newSectionParts(k, s.title, rows)
	}
	if s.preview != nil {
		section.InsertAt(len(section.Children())-1, p.own(p.extra(func() widget.Widget { return s.preview(k) })), false)
	}
	if s.lead != nil {
		rows.Append(p.own(p.extra(func() widget.Widget { return s.lead(k).widget() })))
	}
	linked := 0
	for _, l := range s.links {
		if row, ok := k.pageLinkRow(l); ok {
			rows.Append(row.widget())
			linked++
		}
	}
	if len(s.rows) == 0 && linked == 0 {
		return nil
	}
	if s.hardware != "" && p.pointers == nil {
		log.Panicf("settings: section %q of %q follows lys-wm's devices, but the page is not lys-wm's", s.title, plan.page.id)
	}
	first := len(p.targets)
	p.targets = append(p.targets, make([]*fieldRow, sectionTargets(s.rows))...)
	late := fold != nil && p.landing == landAcrossFrames
	built := false
	build := func() {
		if built {
			return
		}
		built = true
		if late {
			p.held--
		}
		p.buildRows(plan, rows, first)
		if late {
			p.governDependents()
			p.showSections()
		}
	}
	if late {
		p.held++
		for i := first; i < len(p.targets); i++ {
			p.hold(i, func() *fieldRow {
				build()
				return p.targets[i]
			})
		}
		shown := fold.shows
		fold.shows = func(open bool) {
			if open {
				build()
			}
			shown(open)
		}
	} else {
		build()
	}
	if s.when != nil || s.hardware != "" {
		p.sections = append(p.sections, &sectionCondition{box: box, when: s.when, hardware: s.hardware, first: first, n: len(p.targets) - first})
	}
	if fold != nil {
		p.advanced = append(p.advanced, &foldedSection{disclosure: fold, group: group, first: first, n: len(p.targets) - first})
	}
	return section
}

// buildRows builds a section's rows into its group, filling the places the
// page reserved for them from first: the frame that first opens a folded
// section builds them, and a jump or a reveal into one of them builds them
// before it lands.
func (p *settingsPage) buildRows(plan sectionPlan, rows *widget.ItemGroup, first int) {
	k, s := p.k, plan.section
	defer k.buildingOn(p.spins)()
	defer buildingPage(k, p)()
	outer, outerAt, outerEnd := p.placing, p.at, p.end
	p.placing, p.at, p.end = true, first, first+sectionTargets(s.rows)
	defer func() { p.placing, p.at, p.end = outer, outerAt, outerEnd }()
	var wmMissing *cardState
	for _, rs := range s.rows {
		var rowBackend backend = notifyingBackend{plan.be, plan.conditional}
		if rs.wm && !plan.page.wm {
			w, err := k.wmBackend()
			if err != nil {
				if wmMissing == nil {
					wmMissing = k.wmMissing(err)
					rows.Append(wmMissing.widget())
				}
				p.takeTargets(len(rs.flat()))
				continue
			}
			rowBackend = notifyingBackend{w, plan.conditional}
		}
		read := reads{}
		var row *fieldRow
		k.store.log.during(read, func() { row = newFieldRow(k, rowBackend, rs) })
		row.reads = read
		p.follow(row, rowBackend, rs.enabledWhen, unmetDisables)
		p.follow(row, rowBackend, rs.shownWhen, unmetHides)
		p.own(row.ctl.widget())
		rows.Append(row.widget())
		p.rows = append(p.rows, row)
		p.addTarget(row)
	}
	if p.at != p.end {
		log.Panicf("settings: the rows of the section %q took %d of the %d places the page reserved for them", s.title, p.at-first, p.end-first)
	}
}

// pageExtra is a part of the page beside its rows that follows the config,
// and what it read of it.
type pageExtra struct {
	configWatcher
	reads reads
}

func (p *settingsPage) extra(build func() widget.Widget) widget.Widget {
	read := reads{}
	var w widget.Widget
	p.k.store.log.during(read, func() { w = build() })
	if r, ok := partAt[configWatcher](w); ok {
		p.extras = append(p.extras, pageExtra{r, read})
	}
	return w
}

// refresh shows what changed in the configs since the page last did: the
// rows and the extras that read none of it stay as they are.
func (p *settingsPage) refresh() {
	var changed changes
	for file := range p.followed {
		changed[file] = p.followed[file].Next()
	}
	if changed[shellConfig].Touch(wallpaperPath) {
		p.k.previewBackdrop().replaced()
	}
	log := p.k.store.log
	for _, r := range p.rows {
		if r.reads.touchedBy(changed) {
			log.during(r.reads, r.refresh)
		}
	}
	for _, e := range p.extras {
		if e.reads.touchedBy(changed) {
			log.during(e.reads, e.configChanged)
		}
	}
	p.showSections()
	if p.status != nil {
		p.status.refresh()
	}
}

// pageMaxWidth caps a page's column at the unscaled styling: wider
// windows centre it instead of stretching rows apart from their controls.
const pageMaxWidth = 760

// pageScroll scrolls a page's content up and down in its column, the
// scrollbar's gutter kept whether or not the page overflows, so the
// column stands at one x on every page.
func (k *kit) pageScroll(content widget.Widget) *widget.Scroll {
	s := widget.NewScroll(k.pageColumn(content))
	s.AddClass("settings-page-scroll")
	s.VerticalOnly, s.ShowBars, s.FillY = true, true, true
	return s
}

// pageColumn centres a page's content at its capped width.
func (k *kit) pageColumn(content widget.Widget) widget.Widget {
	return widget.NewClamp(int(math.Round(pageMaxWidth*float64(k.store.config(stylingScalePath).Styling.Scale))), content)
}

// Arrange lays the page out, then brings a pending reveal into view.
func (p *settingsPage) Arrange(r render.Rect) {
	p.Scroll.Arrange(r)
	if row := p.revealing; row != nil {
		p.revealing = nil
		widget.RevealRect(row.widget(), row.root.Bounds())
		p.Scroll.Arrange(r)
	}
	if give := p.focusing; give != nil {
		p.focusing = nil
		give()
	}
}

// pageScrollStep is how far an arrow key scrolls a page.
const pageScrollStep = 48

// KeyAction scrolls the page under the keys: the arrows a step, Page Up
// and Page Down a screen less a step, Home and End to its ends. Taking
// keys makes the page itself a focus stop, where the focus lands when
// the window switches to it.
func (p *settingsPage) KeyAction(a widget.KeyAction, _ widget.Mods) {
	r := p.AxisRange(widget.Column)
	at := r.Offset
	switch a {
	case widget.KeyUp:
		at -= pageScrollStep
	case widget.KeyDown:
		at += pageScrollStep
	case widget.KeyPriorPage:
		at -= max(r.Page-pageScrollStep, pageScrollStep)
	case widget.KeyNextPage:
		at += max(r.Page-pageScrollStep, pageScrollStep)
	case widget.KeyHome:
		at = 0
	case widget.KeyEnd:
		at = r.Max()
	default:
		return
	}
	p.SetAxisOffset(widget.Column, min(max(at, 0), r.Max()))
}

// keyedRow is the path of the innermost of the page's rows holding the
// keyboard focus, "" when none does.
func (p *settingsPage) keyedRow() string {
	for _, r := range slices.Backward(p.targets) {
		if r != nil && focusShownIn(r.widget()) {
			return r.path
		}
	}
	return ""
}

// focusShownIn reports whether w or a widget in it holds the keyboard
// focus as the keys moved it there.
func focusShownIn(w widget.Widget) bool {
	if widget.FocusVisible(w) {
		return true
	}
	c, ok := w.(interface{ Children() []widget.Widget })
	return ok && slices.ContainsFunc(c.Children(), focusShownIn)
}

// quietHidden is a widget whose close stops only what costs nothing
// while its page is hidden: a feed of the displays, which change
// seldom, or a guard on work it started once.
type quietHidden interface{ quietHidden() }

// own takes on w's close, run when the page is dropped.
func (p *settingsPage) own(w widget.Widget) widget.Widget {
	if c, ok := partAt[interface{ close() }](w); ok {
		p.releases = append(p.releases, c.close)
		if _, quiet := partAt[quietHidden](w); !quiet {
			p.live = true
		}
	}
	return w
}

func (p *settingsPage) close() {
	p.closed = true
	for _, release := range p.releases {
		release()
	}
	p.releases = nil
}

// buildingPage makes p the page the work off the loop begun now belongs
// to until the returned restore, so that its release stops the work from
// writing into it.
func buildingPage(k *kit, p *settingsPage) (restore func()) {
	prev := k.page
	k.page = p
	return func() { k.page = prev }
}
