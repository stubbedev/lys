package settings

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/settings/internal/locale"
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
			place := group + " › " + t.Get(p.navKey)
			row := 0
			for _, s := range p.sections {
				for _, r := range s.flatRows() {
					key := r.labelKey()
					section := t.Get(s.title)
					out = append(out, settingEntry{
						page: p.id, row: row, path: settingPath(p, r), label: t.Get(key), description: description(key), keywords: keywords(key),
						section: section, place: place + " › " + section, order: len(out),
					})
					for _, also := range r.also {
						out = append(out, settingEntry{
							page: p.id, row: row, path: also, label: t.Get(key), description: description(key), keywords: keywords(key),
							section: section, place: place + " › " + section, order: len(out),
						})
					}
					row++
				}
			}
			for _, ps := range p.panel {
				section := t.Get(ps.section)
				out = append(out, settingEntry{
					page: p.id, row: -1, path: ps.path, label: t.Get(ps.key), description: description(ps.key), keywords: keywords(ps.key),
					section: section, place: place + " › " + section, order: len(out),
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
		switch sc, ok := widget.FuzzyScore(w, e.label); {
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
// activatable row per hit, opening its setting. A hit's row is built
// once and kept while the hits hold it, so a key typed lays out only
// the rows it adds.
type searchResults struct {
	*widget.Scroll
	k     *kit
	list  *widget.Box
	group *widget.ItemGroup
	empty *widget.Label
	open  func(settingEntry)
	hits  []settingEntry
	rows  []*settingRow
	// paths are the settings of the rows listed, in order, byPath the
	// rows of every hit since the search opened, and built counts the
	// rows built.
	paths  []string
	byPath map[string]*settingRow
	built  int
}

func newSearchResults(k *kit, open func(settingEntry)) *searchResults {
	th := widget.Current()
	r := &searchResults{k: k, open: open, group: widget.NewItemGroup(), byPath: map[string]*settingRow{}}
	r.list = sectionGroup(r.group)
	r.list.AddClass("search-results")
	r.empty = k.label(locale.T().Get("settings-search-empty"), "search-empty", css.DimLabel)
	content := widget.NewBox(widget.Column, 3*th.Spacing, 3*th.Padding)
	content.AddClass("settings-page")
	content.Append(k.label(locale.T().Get("settings-search-title"), "settings-page-title", css.H4), false)
	content.Append(r.empty, false)
	content.Append(r.list, false)
	r.Scroll = k.pageScroll(content)
	return r
}

// show lists hits: the rows of hits still listed stay, those of hits
// gone leave the list, and a hit new to the list gets a row unless it
// was listed since the search opened. The rows listed ahead of
// the first one out of place stay put; those after it are lined up
// again, building none that is kept.
func (r *searchResults) show(hits []settingEntry) {
	same := slices.EqualFunc(hits, r.hits, func(a, b settingEntry) bool { return a.path == b.path })
	r.hits = hits
	r.empty.SetVisible(len(hits) == 0)
	r.list.SetVisible(len(hits) > 0)
	if same {
		return
	}
	shown := make(map[string]bool, len(hits))
	for _, h := range hits {
		shown[h.path] = true
	}
	kept := r.paths[:0]
	for _, path := range r.paths {
		if shown[path] {
			kept = append(kept, path)
			continue
		}
		r.group.Remove(r.byPath[path])
	}
	inPlace := 0
	for inPlace < len(kept) && kept[inPlace] == hits[inPlace].path {
		inPlace++
	}
	for _, path := range kept[inPlace:] {
		r.group.Remove(r.byPath[path])
	}
	kept = kept[:inPlace]
	for _, h := range hits[inPlace:] {
		row, ok := r.byPath[h.path]
		if !ok {
			row = r.row(h)
			r.byPath[h.path] = row
		}
		r.group.Append(row)
		kept = append(kept, h.path)
	}
	r.paths = kept
	r.rows = r.rows[:0]
	for _, path := range kept {
		r.rows = append(r.rows, r.byPath[path])
	}
	r.SetOffset(0, 0)
}

// close drops the rows of the hits no longer listed: the search closed.
func (r *searchResults) close() {
	maps.DeleteFunc(r.byPath, func(path string, _ *settingRow) bool { return !slices.Contains(r.paths, path) })
}

// row is the row of a hit.
func (r *searchResults) row(h settingEntry) *settingRow {
	r.built++
	row := r.k.row(h.label, h.place)
	if h.description != "" {
		d := r.k.label(h.description, css.Caption, css.DimLabel)
		d.SetEllipsize(widget.EllipsizeEnd)
		row.AddDetail(d)
	}
	row.SetOnActivate(func() { r.open(h) })
	return row
}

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
