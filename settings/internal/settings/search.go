package settings

import (
	"cmp"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/render"
	libtext "github.com/stubbedev/lys/lib/text"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	searchLimit       = 50
	searchPage        = "search"
	searchLabelWeight = 1 << 30
	searchPlaceWeight = 1 << 29
	searchDescWeight  = 1 << 28
)

// settingEntry is one row of the layout as the search finds it: the page
// it is on, its place among that page's rows, and its localized texts.
type settingEntry struct {
	page        string
	row         int
	path        string
	label       string
	description string
	keywords    []string
	section     string
	place       string
	order       int
}

const wmSettingPrefix = "wm:"

func settingPath(p pageSpec, r rowSpec) string {
	if p.wm || r.wm {
		return wmSettingPrefix + r.path
	}
	return r.path
}

func keywords(key string) []string {
	t := locale.T()
	if !t.HasAttr(key, "keywords") {
		return nil
	}
	var out []string
	for w := range strings.SplitSeq(t.Attr(key, "keywords"), ",") {
		if w = strings.TrimSpace(w); w != "" {
			out = append(out, w)
		}
	}
	return out
}

func findSetting(index []settingEntry, path string) (settingEntry, bool) {
	if i := slices.IndexFunc(index, func(e settingEntry) bool { return e.path == path }); i >= 0 {
		return index[i], true
	}
	if strings.HasPrefix(path, wmSettingPrefix) {
		return settingEntry{}, false
	}
	return findSetting(index, wmSettingPrefix+path)
}

type searchHit struct {
	entry settingEntry
	score int
}

// settingIndex lists every row of every page, in sidebar order.
func settingIndex(sections []navSection) []settingEntry {
	t := locale.T()
	var out []settingEntry
	for _, sec := range sections {
		group := t.Get(sec.key)
		for _, p := range sec.pages {
			place := widget.PrefsPath(group, t.Get(p.navKey))
			row := 0
			for _, s := range p.sections {
				for _, r := range s.flatRows() {
					key := r.labelKey()
					section := t.Get(s.title)
					out = append(out, settingEntry{
						page: p.id, row: row, path: settingPath(p, r), label: t.Get(key), description: description(key), keywords: keywords(key),
						section: section, place: widget.PrefsPath(place, section), order: len(out),
					})
					for _, also := range r.also {
						out = append(out, settingEntry{
							page: p.id, row: row, path: also, label: t.Get(key), description: description(key), keywords: keywords(key),
							section: section, place: widget.PrefsPath(place, section), order: len(out),
						})
					}
					row++
				}
			}
			for _, ps := range p.panel {
				section := t.Get(ps.section)
				out = append(out, settingEntry{
					page: p.id, row: -1, path: ps.path, label: t.Get(ps.key), description: description(ps.key), keywords: keywords(ps.key),
					section: section, place: widget.PrefsPath(place, section), order: len(out),
				})
			}
		}
	}
	return out
}

type wordFilter []string

func newWordFilter(query string) wordFilter { return strings.Fields(strings.ToLower(query)) }

func (f wordFilter) matches(texts ...string) bool {
	text := strings.ToLower(strings.Join(texts, "\n"))
	return !slices.ContainsFunc(f, func(w string) bool { return !strings.Contains(text, w) })
}

// settingSearch searches an index as a query is typed: each entry's
// texts lowered once, and a query that only narrows the last one (a word
// grown at its end, a word added) looked for among the last one's
// matches alone.
type settingSearch struct {
	index []settingEntry
	lower []loweredEntry
	words wordFilter
	// matched are the indexes of the entries the last query matched, all
	// of them, not only those shown.
	matched []int
	hits    []searchHit
}

// loweredEntry is an entry's place, description and keywords lowered.
type loweredEntry struct {
	place, description string
	keywords           []string
}

func newSettingSearch(index []settingEntry) *settingSearch {
	s := &settingSearch{index: index, lower: make([]loweredEntry, len(index))}
	for i, e := range index {
		l := loweredEntry{place: strings.ToLower(e.place), description: strings.ToLower(e.description), keywords: make([]string, len(e.keywords))}
		for j, k := range e.keywords {
			l.keywords[j] = strings.ToLower(k)
		}
		s.lower[i] = l
	}
	return s
}

// find ranks the entries every word of query matches, the best first.
func (s *settingSearch) find(query string) []settingEntry {
	words := newWordFilter(query)
	if len(words) == 0 {
		s.words, s.matched = nil, s.matched[:0]
		return nil
	}
	narrows := s.words != nil && words.narrows(s.words)
	s.hits = s.hits[:0]
	keep := s.matched[:0]
	look := func(i int) {
		if score, ok := s.score(i, words); ok {
			keep = append(keep, i)
			s.hits = append(s.hits, searchHit{s.index[i], score})
		}
	}
	if narrows {
		for _, i := range s.matched {
			look(i)
		}
	} else {
		for i := range s.index {
			look(i)
		}
	}
	s.words, s.matched = words, keep
	slices.SortStableFunc(s.hits, func(a, b searchHit) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(a.entry.order, b.entry.order))
	})
	out := make([]settingEntry, 0, min(len(s.hits), searchLimit))
	for _, h := range s.hits[:min(len(s.hits), searchLimit)] {
		out = append(out, h.entry)
	}
	return out
}

// narrows reports whether every entry f matches matches prev too: each
// of prev's words begins one of f's, in turn.
func (f wordFilter) narrows(prev wordFilter) bool {
	if len(f) < len(prev) {
		return false
	}
	for i, w := range prev {
		if !strings.HasPrefix(f[i], w) {
			return false
		}
	}
	return true
}

// score is entry i's rank for words: a word matching the label fuzzily
// outranks one found in the page or section name, which outranks one
// found in the description or keywords.
func (s *settingSearch) score(i int, words []string) (int, bool) {
	e, l := s.index[i], s.lower[i]
	total := 0
	for _, w := range words {
		switch sc, ok := libtext.FuzzyScore(w, e.label); {
		case ok:
			total += searchLabelWeight + sc
		case strings.Contains(l.place, w):
			total += searchPlaceWeight
		case strings.Contains(l.description, w), slices.ContainsFunc(l.keywords, func(k string) bool { return strings.Contains(k, w) }):
			total += searchDescWeight
		default:
			return 0, false
		}
	}
	return total, true
}

// searchResults is the page a search shows in the content area: one
// activatable setting row per hit, opening its setting, in an item
// group on a card. Only the rows the view reaches exist: the group
// holds a pool of rows, the first bound to the first hits, and below
// them a stand-in as tall as the rows not bound yet. A key rebinds the
// rows whose hit changed, and a scroll binds the rows it brings into
// view, so the page paints as the whole list would.
type searchResults struct {
	*widget.Scroll
	k     *kit
	list  *widget.Box
	group *widget.ItemGroup
	empty *widget.Label
	open  func(settingEntry)
	hits  []settingEntry
	// pool are the rows in the group, the first bound of them showing
	// the first hits; rest stands in below them for the hits not bound.
	pool  []*resultRow
	bound int
	rest  *widget.DrawingArea
	// built counts the rows built and rebound the rows bound to another
	// hit than they showed.
	built, rebound int
}

// resultRow is a pooled row and what it shows: the hit's setting path,
// "" while it shows none.
type resultRow struct {
	onRow
	detail *widget.Label
	path   string
}

func newSearchResults(k *kit, open func(settingEntry)) *searchResults {
	th := widget.Current()
	r := &searchResults{k: k, open: open, group: widget.NewItemGroup(), rest: widget.NewDrawingArea(0, 0)}
	r.list = sectionGroup(r.group)
	r.list.AddClass("search-results")
	r.empty = k.label(locale.T().Get("settings-search-empty"), "search-empty", css.DimLabel)
	content := widget.NewBox(widget.Column, 3*th.Spacing, 3*th.Padding)
	content.AddClass("settings-page")
	content.Append(k.label(locale.T().Get("settings-search-title"), "settings-page-title", css.H4), false)
	content.Append(r.empty, false)
	content.Append(r.list, false)
	r.Scroll = k.pageScroll(content)
	r.group.SetItems(r.rest)
	return r
}

// show lists hits from the top: the rows bound keep showing the first
// hits, rebound where a hit changed, and the next layout binds as many
// as the view reaches.
func (r *searchResults) show(hits []settingEntry) {
	r.empty.SetVisible(len(hits) == 0)
	r.list.SetVisible(len(hits) > 0)
	if slices.EqualFunc(hits, r.hits, func(a, b settingEntry) bool { return a.path == b.path }) {
		return
	}
	r.hits = hits
	r.bindTo(min(r.bound, len(hits)))
	r.SetOffset(0, 0)
	widget.Rearrange(r)
}

// close lets the rows go: the search closed.
func (r *searchResults) close() {
	r.hits = nil
	r.bindTo(0)
}

// Arrange lays the page out, binding rows until one starts past the
// view's bottom, so a key or a scroll shows the rows in view and focus
// has a row to move to below them, then sizes the stand-in below the
// rows for the hits left.
func (r *searchResults) Arrange(rect render.Rect) {
	r.Scroll.Arrange(rect)
	for r.bound < len(r.hits) {
		view := r.Bounds()
		n := r.toReach(view.Y + view.H)
		if n == 0 {
			break
		}
		r.bindTo(r.bound + n)
		r.Scroll.Arrange(rect)
	}
	if h := r.restHeight(); r.rest.Visible() && h != r.rest.Bounds().H {
		r.rest.SetContentSize(0, h)
		r.Scroll.Arrange(rect)
	}
}

// toReach is how many more rows it takes for one to start at y or
// below, by the shortest pitch the rows laid out show: none when one
// does already.
func (r *searchResults) toReach(y int) int {
	if r.bound == 0 {
		return 1
	}
	last := r.pool[r.bound-1].root.Bounds()
	if last.Y >= y {
		return 0
	}
	pitch := last.H
	for i := 1; i < r.bound; i++ {
		pitch = min(pitch, r.pool[i].root.Bounds().Y-r.pool[i-1].root.Bounds().Y)
	}
	return min(len(r.hits)-r.bound, 1+max(0, y-last.Y-last.H)/max(1, pitch))
}

// restHeight is how tall the hits not bound would stand: their count at
// the mean pitch of the rows laid out, less the separator above them,
// which the group draws.
func (r *searchResults) restHeight() int {
	left := len(r.hits) - r.bound
	if left == 0 || r.bound == 0 {
		return 0
	}
	first, last := r.pool[0].root.Bounds(), r.pool[r.bound-1].root.Bounds()
	pitch := (r.rest.Bounds().Y - first.Y) / r.bound
	return max(0, left*pitch-(r.rest.Bounds().Y-last.Y-last.H))
}

// bindTo binds the first n rows to the first n hits and hides the rest,
// growing the pool as it must.
func (r *searchResults) bindTo(n int) {
	if n > len(r.pool) {
		for len(r.pool) < n {
			r.pool = append(r.pool, r.newRow(len(r.pool)))
		}
		items := make([]widget.Widget, 0, len(r.pool)+1)
		for _, row := range r.pool {
			items = append(items, row.root)
		}
		r.group.SetItems(append(items, r.rest)...)
	}
	for i, row := range r.pool {
		if i >= n {
			row.root.SetVisible(false)
			row.path = ""
			continue
		}
		r.bindRow(row, r.hits[i])
		row.root.SetVisible(true)
	}
	r.bound = n
	r.rest.SetVisible(len(r.hits) > n)
}

// bindRow shows h on row, unless it shows h already.
func (r *searchResults) bindRow(row *resultRow, h settingEntry) {
	if row.path == h.path {
		return
	}
	if row.path != "" {
		r.rebound++
	}
	row.path = h.path
	row.root.SetTitle(h.label)
	row.root.SetDescription(h.place)
	row.detail.SetText(h.description)
	row.detail.SetVisible(h.description != "")
}

// newRow is the pool's row i, opening the hit it shows.
func (r *searchResults) newRow(i int) *resultRow {
	r.built++
	row := &resultRow{}
	row.setRoot(r.k.row("", ""), row)
	row.detail = r.k.label("", css.Caption, css.DimLabel)
	row.detail.SetEllipsize(widget.EllipsizeEnd)
	row.root.AddDetail(row.detail)
	row.root.opens(func() { r.open(r.hits[i]) })
	return row
}

// rows are the rows showing hits, in the hits' order.
func (r *searchResults) rows() []*resultRow { return r.pool[:r.bound] }

// first is the best hit, false while there is none.
func (r *searchResults) first() (settingEntry, bool) {
	if len(r.hits) == 0 {
		return settingEntry{}, false
	}
	return r.hits[0], true
}

func (e settingEntry) listedKeywords() []string {
	out := make([]string, 0, len(e.keywords)+2)
	out = append(out, e.section)
	if e.description != "" {
		out = append(out, e.description)
	}
	return append(out, e.keywords...)
}
