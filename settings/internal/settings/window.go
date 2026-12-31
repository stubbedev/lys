package settings

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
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
	// aheadDwell is how long the pointer rests on a sidebar row, or a
	// search on its hits, before the page a pick there opens is built,
	// ahead of the pick.
	aheadDwell = 80 * time.Millisecond
	// aheadIdle is how long after a switch's cleanup, and between the
	// two, the pages beside the open one in the sidebar are built, once
	// the window is idle.
	aheadIdle = 250 * time.Millisecond
	// warmStep is how long apart the window warms the pages it has not
	// built, one page a step: three frames at 120 Hz, the first laying
	// the page out hidden, the two after it left idle.
	warmStep = 25 * time.Millisecond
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
	// are the ids of those shown, the open one last. ahead are the pages
	// built before they show, one for each likely next pick; live are the
	// pages that hold what runs while they show (a feed, a device), which
	// no page but the open one keeps, nor holds built ahead; cold are
	// the listed pages the window has yet to warm, in sidebar order.
	pages       map[string]*builtPage
	shown       []string
	ahead       [aheadSlots]string
	highlighted string
	live        map[string]bool
	cold        []string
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
	// replay is the launch opened onto a page waiting for lys-wm's
	// config, opened again once it lands.
	replay launch
}

func newWindow(k *kit, cfg *config.Config, after func(time.Duration, func())) *window {
	w := &window{k: k, sections: layout(cfg, k.parts), after: after, pages: map[string]*builtPage{}, live: map[string]bool{}}
	k.nav, k.openPage, k.onWMOpened = w.sections, w.openPage, w.wmOpened
	w.index = settingIndex(w.sections)
	w.finder = newSettingSearch(w.index)
	w.stack = widget.NewStack()
	w.stack.SetTransition(widget.StackCrossfade, pageTransition)
	w.stack.SetHomogeneous(false)
	w.results = newSearchResults(k, w.jump)
	w.stack.Add(searchPage, w.results)
	first := firstPage(w.sections)

	t := locale.T()
	w.search = widget.NewSearchEntry(widget.TextFace{Font: k.face, Px: k.textPx()}, t.Get("settings-search-placeholder"))
	w.search.AddClass("settings-search")
	w.search.SetDelay(0)
	w.search.OnSearchChanged = w.filter
	w.search.OnActivate = func(string) {
		if hit, ok := w.results.first(); ok {
			w.jump(hit)
		}
	}
	closeBtn := k.iconButton(symbolic.Close, "settings-close", func() {
		if w.onClose != nil {
			w.onClose()
		}
	})
	th := widget.Current()
	closeBtn.SetMargin(render.Insets{Top: 2 * th.Padding, Right: 2 * th.Padding})
	content := widget.NewOverlay().Append(w.stack).AppendAligned(closeBtn, widget.AlignEnd, widget.AlignStart)

	w.sidebar = w.newSidebar(first, content)
	w.sidebar.SetWidth(k.px(defaultSidebarWidth))
	w.sidebar.SetResizable(k.px(minSidebarWidth), w.sidebarLimit())
	w.sidebar.SetEdgeName(t.Get("settings-sidebar-width"))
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
	return w.k.px(int(maxSidebarRem * basePxPerRem))
}

// builtPage is a page the window keeps, with what it was built for.
type builtPage struct {
	onOwn[*settingsPage]
	// scale is the styling scale the page was built at, which sizes its
	// column and its text.
	scale config.ScaleFactor
	// stale says the config changed since the page last read it.
	stale bool
}

// aheadSlot is a likely next pick a page is built ahead for.
type aheadSlot uint8

const (
	// aheadPointed is the sidebar row the pointer or the keys rest on.
	aheadPointed aheadSlot = iota
	// aheadSearched is the first hit of the search shown, which Enter
	// opens.
	aheadSearched
	// aheadSearchedBefore is the first hit's page before that one, which a
	// query typed further often leads back to.
	aheadSearchedBefore
	// aheadNext and aheadPrevious are the pages below and above the open
	// one in the sidebar, a key step away.
	aheadNext
	aheadPrevious
	aheadSlots
)

// show cross-fades to the page (show_page): the one kept or built
// ahead, read again when the config changed meanwhile, else built now.
// Once the transition ended the pages past keeping are dropped, and
// once the window is idle the pages beside it in the sidebar are built
// ahead.
func (w *window) show(id string) {
	if id == w.pageID {
		return
	}
	p, ok := w.built(id)
	if !ok {
		return
	}
	if p.stale {
		p.root.refresh()
		p.stale = false
	}
	w.page, w.pageID = p.root, id
	w.shown = append(slices.DeleteFunc(w.shown, func(s string) bool { return s == id }), id)
	w.stack.Show(id)
	w.after(pageCleanup, func() {
		w.dropPastKeeping()
		w.buildNeighbours(id)
	})
}

// buildNeighbours builds the pages beside the open page id in the
// sidebar ahead, one an idle step after the other, while id stays open.
func (w *window) buildNeighbours(id string) {
	previous, next := neighbours(w.sections, id)
	w.after(aheadIdle, func() {
		if w.pageID != id {
			return
		}
		w.buildAhead(aheadNext, next)
		w.after(aheadIdle, func() {
			if w.pageID == id {
				w.buildAhead(aheadPrevious, previous)
			}
		})
	})
}

// listedPages are the ids of the pages the sidebar lists, in its order,
// and of also, an unlisted page standing among them; "" adds none.
func listedPages(sections []navSection, also string) []string {
	var listed []string
	for _, s := range sections {
		for _, p := range s.pages {
			if !p.unlisted || p.id == also {
				listed = append(listed, p.id)
			}
		}
	}
	return listed
}

// neighbours are the listed pages above and below id in the sidebar,
// "" past either end.
func neighbours(sections []navSection, id string) (previous, next string) {
	listed := listedPages(sections, id)
	i := slices.Index(listed, id)
	if i < 0 {
		return "", ""
	}
	if i > 0 {
		previous = listed[i-1]
	}
	if i+1 < len(listed) {
		next = listed[i+1]
	}
	return previous, next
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
	if p.root.live {
		w.live[id] = true
	}
	w.pages[id] = p
	w.stack.Add(id, p.widget())
	return p, true
}

// build builds the page at the styling scale in use, its sections across
// the frames the window draws when a host shows its tree, so a switch to
// a page the window does not keep shows its first view in the frame that
// picks it.
func (w *window) build(spec pageSpec) *builtPage {
	landing := landWhole
	if widget.Hosted(w.root) {
		landing = landAcrossFrames
	}
	page := buildPageIn(w.k, spec, landing)
	built := &builtPage{scale: w.k.store.svc.Config().Styling.Scale}
	built.setRoot(page, built)
	return built
}

// dropPastKeeping drops every page but the open one, the pages built
// ahead and the keptPages - 1 shown before, and the pages live among
// those but the one a running switch is leaving, which a later cleanup
// drops.
func (w *window) dropPastKeeping() {
	kept := slices.Clone(w.shown[max(len(w.shown)-keptPages, 0):])
	leaving := ""
	if n := len(kept); n > 1 && w.stack.Switching() {
		leaving = kept[n-2]
	}
	for _, id := range slices.Sorted(maps.Keys(w.pages)) {
		if id == w.pageID || id == leaving || slices.Contains(w.ahead[:], id) || slices.Contains(kept, id) && !w.isLive(id) {
			continue
		}
		w.drop(id)
	}
}

// isLive reports whether the page id holds what runs while it shows,
// which no page but the open one keeps, nor holds built ahead.
func (w *window) isLive(id string) bool {
	if p, ok := w.pages[id]; ok {
		return p.root.live
	}
	return w.live[id]
}

// drop removes the page from the stack and from the pages shown and
// built ahead, and closes it.
func (w *window) drop(id string) {
	p, ok := w.pages[id]
	if !ok {
		return
	}
	w.stack.Remove(id)
	p.root.close()
	delete(w.pages, id)
	w.shown = slices.DeleteFunc(w.shown, func(s string) bool { return s == id })
	for i, a := range w.ahead {
		if a == id {
			w.ahead[i] = ""
		}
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
			w.buildAhead(aheadPointed, id)
		}
	})
}

// buildAhead builds the page id for the pick slot stands for, laid out
// hidden with the next frame, so the pick only switches to it. The page
// slot held before is dropped unless the window keeps it otherwise; a
// live page is not built ahead, nor kept for it. "" builds nothing.
func (w *window) buildAhead(slot aheadSlot, id string) {
	w.ahead[slot] = ""
	if id != "" && !w.isLive(id) {
		if p, ok := w.built(id); ok && !p.root.live {
			w.ahead[slot] = id
		}
	}
	w.dropPastKeeping()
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
		w.ahead[aheadSearched], w.ahead[aheadSearchedBefore] = "", ""
		w.results.close()
		if w.pageID != "" {
			w.stack.Show(w.pageID)
		}
		return
	}
	w.results.show(w.finder.find(query))
	w.stack.Show(searchPage)
	w.after(aheadDwell, func() {
		if hit, ok := w.results.first(); ok && w.search.Text() == query && w.ahead[aheadSearched] != hit.page {
			w.ahead[aheadSearchedBefore] = w.ahead[aheadSearched]
			w.buildAhead(aheadSearched, hit.page)
		}
	})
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
		row.root.SetTitleClass(css.Accent, true)
		w.after(revealHighlight, func() { row.root.SetTitleClass(css.Accent, false) })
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
	w.sidebar.SetResizable(w.k.px(minSidebarWidth), limit)
	if w.sidebar.Width() > limit {
		w.sidebar.SetWidth(limit)
	}
	scale := w.k.store.svc.Config().Styling.Scale
	for id, p := range w.pages {
		switch {
		case id == w.pageID && p.scale != scale:
			w.rebuildOpen()
		case id == w.pageID:
			p.root.refresh()
		case p.scale != scale:
			w.drop(id)
		default:
			p.stale = true
		}
	}
}

// wmOpened builds again the pages built while lys-wm's config was being
// opened: the open one in place, the rest when next shown.
func (w *window) wmOpened() {
	for _, id := range slices.Sorted(maps.Keys(w.pages)) {
		switch {
		case !w.pages[id].root.awaitsWM:
		case id == w.pageID:
			w.rebuildOpen()
		default:
			w.drop(id)
		}
	}
	if l := w.replay; l != (launch{}) {
		w.open(l)
	}
}

// rebuildOpen builds the open page again in place of the one shown,
// handing the keys to the row of the same setting when a row of the old
// page held them.
func (w *window) rebuildOpen() {
	old := w.pages[w.pageID]
	keyed := old.root.keyedRow()
	spec, _ := pageByID(w.sections, w.pageID)
	p := w.build(spec)
	w.stack.Add(w.pageID, p.widget())
	old.root.close()
	w.pages[w.pageID], w.page = p, p.root
	if keyed == "" {
		return
	}
	if i := slices.IndexFunc(p.root.targets, func(r *fieldRow) bool { return r != nil && r.path == keyed }); i >= 0 {
		p.root.reveal(i, w.focus)
	}
}

func (w *window) open(l launch) {
	if l.setting != "" {
		w.openSetting(l.setting)
	} else {
		w.openPage(l.page)
	}
	w.replay = launch{}
	if w.page != nil && w.page.awaitsWM {
		w.replay = l
	}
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

// presentedFirst opens the launch the window was asked for before it
// showed, and once that page settled and its neighbours were built,
// begins warming the pages it has not built.
func (w *window) presentedFirst() {
	if w.presented {
		return
	}
	w.presented = true
	w.open(w.pending)
	if !widget.Hosted(w.root) {
		return
	}
	w.cold = listedPages(w.sections, "")
	w.after(pageCleanup+2*aheadIdle+warmStep, w.warmNext)
}

// warmNext drops the page the step before warmed and builds the next
// cold one, laid out hidden with the next frame: a first switch to a
// page in a new window cascades its widgets' styles anew where a window
// that showed it before shares those its classes kept, and shapes its
// text anew. Warming is idle work, one page a step and none while a
// switch runs; a page built already and one live (live pages hold what
// runs while they show) is skipped.
func (w *window) warmNext() {
	if w.stack.Switching() {
		w.after(warmStep, w.warmNext)
		return
	}
	w.dropPastKeeping()
	for len(w.cold) > 0 {
		id := w.cold[0]
		w.cold = w.cold[1:]
		if _, built := w.pages[id]; built || w.isLive(id) {
			continue
		}
		w.built(id)
		w.after(warmStep, w.warmNext)
		return
	}
}
