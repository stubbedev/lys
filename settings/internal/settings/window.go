package settings

import (
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
)

// Window geometry and the page switch.
const (
	defaultSidebarWidth = 220
	// minSidebarWidth is the narrowest the sidebar drags to.
	minSidebarWidth = 160
	windowWidth     = 900
	windowHeight    = 650
	pageTransition  = 100 * time.Millisecond
	// pageCleanup is how long after a switch the pages past keeping are
	// dropped: the transition plus a buffer (TRANSITION_CLEANUP_BUFFER_MS).
	pageCleanup = pageTransition + 50*time.Millisecond
	// keptPages is how many pages the window keeps built: the open one
	// and those shown last, which show again without being built again.
	keptPages = 4
	// aheadDwell is how long the pointer rests on a sidebar row before
	// the page it opens is built, ahead of the click.
	aheadDwell = 80 * time.Millisecond
	// maxSidebarRem caps the sidebar drag (MAX_SIDEBAR_REM).
	maxSidebarRem   = 25.0
	basePxPerRem    = 16.0
	revealHighlight = 2 * time.Second
)

// window is SettingsApp's widget tree: the sidebar beside the page
// stack, the close button over the pages.
type window struct {
	k        *kit
	root     *widget.Box
	sidebar  *widget.Sidebar
	stack    *widget.Stack
	sections []navSection
	page     *settingsPage
	pageID   string
	// pages are the pages built, each in the stack under its id; shown
	// are the ids of those shown, the open one last. ahead is a page
	// built for the sidebar row highlighted, the one the pointer or the
	// keys rest on, before it shows; live are the pages that hold what
	// runs while they show (a feed, a device), which no page but the
	// open one keeps.
	pages       map[string]*builtPage
	shown       []string
	ahead       string
	highlighted string
	live        map[string]bool
	search      *widget.SearchEntry
	results     *searchResults
	index       []settingEntry
	finder      *settingSearch
	// focus moves the keyboard focus to a widget of the window; nil
	// before the window maps.
	focus func(widget.Widget)
	// after runs fn on the loop once d passed (the cleanup after a
	// switch, the rest on a sidebar row).
	after func(d time.Duration, fn func())
	// onClose closes the window; onResetAll asks before every runtime
	// override is dropped.
	onClose, onResetAll func()
	pending             launch
	presented           bool
}

func newWindow(k *kit, cfg *config.Config, after func(time.Duration, func())) *window {
	w := &window{k: k, sections: layout(cfg, k.parts), after: after, pages: map[string]*builtPage{}, live: map[string]bool{}}
	k.nav, k.openPage = w.sections, w.openPage
	w.index = settingIndex(w.sections)
	w.finder = newSettingSearch(w.index)
	w.stack = widget.NewStack()
	w.stack.SetTransition(widget.StackCrossfade, pageTransition)
	w.results = newSearchResults(k, w.jump)
	w.stack.Add(searchPage, w.results)
	first := firstPage(w.sections)

	t := locale.T()
	w.search = widget.NewSearchEntry(k.face, k.textPx(), t.Get("settings-search-placeholder"))
	w.search.AddClass("settings-search")
	w.search.SetDelay(0)
	w.search.OnSearchChanged = w.filter
	w.search.OnActivate = func(string) {
		if hit, ok := w.results.first(); ok {
			w.jump(hit)
		}
	}
	closeBtn := k.iconButton("ld-x-symbolic", "settings-close", func() {
		if w.onClose != nil {
			w.onClose()
		}
	})
	th := widget.Current()
	closeBtn.SetMargin(render.Insets{Top: 2 * th.Padding, Right: 2 * th.Padding})
	content := widget.NewOverlay().Append(w.stack).AppendAligned(closeBtn, widget.AlignEnd, widget.AlignStart)

	w.sidebar = newSidebar(k, w.sections, first, content, w.search, w.navigate, w.highlight, func() {
		if w.onResetAll != nil {
			w.onResetAll()
		}
	})
	w.sidebar.SetWidth(defaultSidebarWidth)
	w.sidebar.SetResizable(minSidebarWidth, w.sidebarLimit())
	w.root = widget.NewBox(widget.Column, 0, 0)
	w.root.SetElement("window")
	w.root.AddClass("settings-window")
	w.root.Append(w.sidebar, true)
	if first != "" {
		w.show(first)
	}
	return w
}

// sidebarLimit is setup_paned_clamp's bound on the sidebar's width:
// 25rem at the current styling scale.
func (w *window) sidebarLimit() int {
	return int(float64(maxSidebarRem*basePxPerRem*float64(w.k.store.svc.Config().Styling.Scale)) + 0.5)
}

// builtPage is a page the window keeps, with what it was built for.
type builtPage struct {
	*settingsPage
	// scale is the styling scale the page was built at, which sizes its
	// column and its text.
	scale config.ScaleFactor
	// stale says the config changed since the page last read it.
	stale bool
}

// show cross-fades to the page (show_page): the one kept, read again
// when the config changed meanwhile, else built now. The pages past
// keeping are dropped once the transition ended.
func (w *window) show(id string) {
	if id == w.pageID {
		return
	}
	p, ok := w.built(id)
	if !ok {
		return
	}
	if p.stale {
		p.refresh()
		p.stale = false
	}
	if w.ahead == id {
		w.ahead = ""
	}
	w.page, w.pageID = p.settingsPage, id
	w.shown = append(slices.DeleteFunc(w.shown, func(s string) bool { return s == id }), id)
	w.stack.Show(id)
	w.after(pageCleanup, w.dropPastKeeping)
}

// built is the page with this id, built and in the stack, hidden while
// another shows; false for an id the layout does not hold.
func (w *window) built(id string) (*builtPage, bool) {
	if p, ok := w.pages[id]; ok {
		return p, true
	}
	spec, ok := pageByID(w.sections, id)
	if !ok {
		return nil, false
	}
	p := w.build(spec)
	if p.live {
		w.live[id] = true
	}
	w.pages[id] = p
	w.stack.Add(id, p)
	return p, true
}

// build builds the page at the styling scale in use.
func (w *window) build(spec pageSpec) *builtPage {
	return &builtPage{settingsPage: buildPage(w.k, spec), scale: w.k.store.svc.Config().Styling.Scale}
}

// dropPastKeeping drops every page but the open one, the page built
// ahead and the keptPages - 1 shown before, and the pages live among
// those but the one a running switch is leaving, which a later cleanup
// drops.
func (w *window) dropPastKeeping() {
	kept := w.shown[max(len(w.shown)-keptPages, 0):]
	for _, id := range w.shown[:len(w.shown)-len(kept)] {
		w.drop(id)
	}
	leaving := ""
	if n := len(kept); n > 1 && w.stack.Switching() {
		leaving = kept[n-2]
	}
	w.shown = slices.DeleteFunc(slices.Clone(kept), func(id string) bool {
		if id == w.pageID || id == leaving || !w.live[id] {
			return false
		}
		w.drop(id)
		return true
	})
}

// drop removes the page from the stack and closes it.
func (w *window) drop(id string) {
	p, ok := w.pages[id]
	if !ok {
		return
	}
	w.stack.Remove(id)
	p.close()
	delete(w.pages, id)
	if w.ahead == id {
		w.ahead = ""
	}
}

// highlight follows the sidebar row the pointer or the keys are on:
// once one stays highlighted for aheadDwell, the page it opens is built
// and laid out hidden, so the pick only switches to it.
func (w *window) highlight(id string, on bool) {
	if !on {
		if w.highlighted == id {
			w.highlighted = ""
		}
		return
	}
	w.highlighted = id
	w.after(aheadDwell, func() {
		if w.highlighted == id {
			w.buildAhead(id)
		}
	})
}

// buildAhead builds the page ahead of its pick, in place of the page
// built ahead before; a page that is open, kept or live is not.
func (w *window) buildAhead(id string) {
	if _, kept := w.pages[id]; kept || w.live[id] {
		return
	}
	if w.ahead != "" {
		w.drop(w.ahead)
	}
	p, ok := w.built(id)
	if !ok {
		return
	}
	if p.live {
		w.drop(id)
		return
	}
	w.ahead = id
}

// navigate is a sidebar pick: it ends a search and shows the page.
func (w *window) navigate(id string) {
	w.search.SetText("")
	w.show(id)
}

// filter shows the settings matching query in place of the page, and
// the page again once the query is empty.
func (w *window) filter(query string) {
	if strings.TrimSpace(query) == "" {
		w.results.close()
		if w.pageID != "" {
			w.stack.Show(w.pageID)
		}
		return
	}
	w.results.show(w.finder.find(query))
	w.stack.Show(searchPage)
}

// jump opens the page a search hit is on, scrolls its row into view and
// gives its control the keys.
func (w *window) jump(hit settingEntry) {
	w.search.SetText("")
	w.openPage(hit.page)
	if w.pageID != hit.page {
		return
	}
	if row := w.page.reveal(hit.row, w.focus); row != nil {
		row.SetTitleClass(css.Accent, true)
		w.after(revealHighlight, func() { row.SetTitleClass(css.Accent, false) })
	}
}

func (w *window) openSetting(path string) {
	if hit, ok := findSetting(w.index, path); ok {
		w.jump(hit)
	}
}

// focusSearch gives the search field the keys, selecting what it holds.
func (w *window) focusSearch() {
	if w.focus != nil {
		w.focus(w.search)
	}
	w.search.SelectAll()
}

// openPage shows the page with this id and marks it in the sidebar; an
// id the layout does not hold (a forwarded launch from another version)
// changes nothing.
func (w *window) openPage(id string) {
	if _, ok := pageByID(w.sections, id); !ok {
		return
	}
	w.sidebar.SetActive(id)
	w.show(id)
	w.focusPage()
}

// focusPage gives the open page the keys: the focus a page opened from
// within another (a link, a forwarded launch) held falls with the page
// dropped, and lands on the new page, never on the close button, once
// the page is laid out; a row a jump reveals takes them instead. A
// sidebar pick keeps the keys in the sidebar.
func (w *window) focusPage() {
	if w.focus == nil {
		return
	}
	page := w.page
	if page.focusing == nil {
		page.focusing = func() { w.focus(page) }
		page.InvalidateLayout()
	}
}

// refresh re-reads the open page and the sidebar cap after a config
// change. A page built at another styling scale, which sized its column
// and its text, is built again: the open one at once, the keys kept on
// the row that held them, a hidden one once it shows. Any other page
// kept hidden reads the change once it shows again.
func (w *window) refresh() {
	limit := w.sidebarLimit()
	w.sidebar.SetResizable(minSidebarWidth, limit)
	if w.sidebar.Width() > limit {
		w.sidebar.SetWidth(limit)
	}
	scale := w.k.store.svc.Config().Styling.Scale
	for id, p := range w.pages {
		switch {
		case id == w.pageID && p.scale != scale:
			w.rebuildOpen()
		case id == w.pageID:
			p.refresh()
		case p.scale != scale:
			w.drop(id)
			w.shown = slices.DeleteFunc(w.shown, func(s string) bool { return s == id })
		default:
			p.stale = true
		}
	}
}

// rebuildOpen builds the open page again in place of the one shown,
// handing the keys to the row of the same setting when a row of the old
// page held them.
func (w *window) rebuildOpen() {
	old := w.pages[w.pageID]
	keyed := old.keyedRow()
	spec, _ := pageByID(w.sections, w.pageID)
	p := w.build(spec)
	w.stack.Add(w.pageID, p)
	old.close()
	w.pages[w.pageID], w.page = p, p.settingsPage
	if keyed == "" {
		return
	}
	if i := slices.IndexFunc(p.targets, func(r *fieldRow) bool { return r != nil && r.path == keyed }); i >= 0 {
		p.reveal(i, w.focus)
	}
}

func (w *window) open(l launch) {
	if l.setting != "" {
		w.openSetting(l.setting)
		return
	}
	w.openPage(l.page)
}

func (w *window) pageOf(l launch) string {
	if hit, ok := findSetting(w.index, l.setting); ok {
		return hit.page
	}
	return l.page
}

func (w *window) request(l launch) {
	if l == (launch{}) {
		return
	}
	if !w.presented {
		w.pending = l
		w.openPage(w.pageOf(l))
		return
	}
	w.open(l)
}

func (w *window) presentedFirst() {
	if w.presented {
		return
	}
	w.presented = true
	w.open(w.pending)
}
