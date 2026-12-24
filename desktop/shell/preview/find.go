package preview

import (
	"strings"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/dochelper/pagetext"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// The find bar's icons, their size, and how wide its field is.
const (
	previousMatchIcon = symbolic.ChevronUp
	nextMatchIcon     = symbolic.ChevronDown
	findIconPx        = 16
	findChars         = 24
)

// searched is what a finder finds words in: how many pages it has, the
// one at the top of the view, scrolling a point of a page into view,
// and what reads its pages off the loop.
type searched interface {
	Pages() int
	topPage() int
	showAt(page int, y float64)
	source() pageSource
}

// finder finds words in the pages of what shows: the bar over them its
// query is typed into, the query, and the match shown, which a step
// moves through the matches of the pages read and on through the pages
// it reads off the loop, round them.
type finder struct {
	r             *reading
	src           searched
	invoke, spawn func(func())
	bar           *widget.Box
	entry         *widget.Entry
	status        *widget.Label
	// typing counts the bar's fields holding the keyboard.
	typing int
	query  string
	// page is the page of the match shown, -1 for none, and match which
	// of its matches it is; seq counts the searches, so one the query,
	// a step or the document overtook gives up.
	page, match int
	seq         atomic.Uint64
}

func newFinder(font render.Font, r *reading, src searched, invoke, spawn func(func())) *finder {
	f := &finder{r: r, src: src, invoke: invoke, spawn: spawn, page: -1}
	th := widget.Current()
	body := widgets.TextPx(styling.Body, 1)
	f.entry = widget.NewEntry(widget.TextFace{Font: font, Px: body}, 0)
	f.entry.SetWidthChars(findChars, findChars)
	f.entry.SetPlaceholder(shelllocale.T("preview-find-placeholder"))
	f.entry.SetAccessibleName(shelllocale.T("preview-find"))
	f.entry.OnChanged = f.searchFor
	f.entry.OnActivate = func(string) { f.next(1) }
	f.entry.SetOnFocusChanged(func(focused bool) {
		if focused {
			f.typing++
		} else {
			f.typing = max(f.typing-1, 0)
		}
	})
	f.status = widget.NewLabel(widget.TextFace{Font: font, Px: body}, "", 0)
	f.status.AddClass(css.DimLabel)
	f.bar = widget.NewBox(widget.Row, th.Spacing, th.Padding)
	f.bar.AddClass(css.Toolbar, "preview-find")
	f.bar.Append(f.entry, true)
	f.bar.Append(f.status, false)
	f.bar.Append(f.button(previousMatchIcon, "preview-find-previous", func() { f.next(-1) }), false)
	f.bar.Append(f.button(nextMatchIcon, "preview-find-next", func() { f.next(1) }), false)
	f.bar.Append(f.button(symbolic.Close, "preview-find-close", func() { f.end() }), false)
	f.bar.SetVisible(false)
	return f
}

func (f *finder) button(icon, id string, click func()) *widget.Button {
	b := widget.NewButton(widget.NewThemeIcon(icon, findIconPx), 0, 0)
	text := shelllocale.T(id)
	b.AddClass(css.Flat)
	b.SetTooltip(text)
	b.SetAccessibleName(text)
	b.OnClick = click
	return b
}

// open shows the bar over the pages shown and is its field, for the
// keyboard; nil while no pages show.
func (f *finder) open() *widget.Entry {
	if f.src.Pages() == 0 {
		return nil
	}
	f.bar.SetVisible(true)
	return f.entry
}

// end hides the bar, forgetting the query, its matches and the search
// running, and reports whether it showed.
func (f *finder) end() bool {
	f.seq.Add(1)
	shown := f.bar.Visible()
	f.bar.SetVisible(false)
	if f.entry.Text() != "" {
		f.entry.SetText("")
	}
	f.searchFor("")
	return shown
}

// searchFor finds query on the pages read, the match shown forgotten.
func (f *finder) searchFor(query string) {
	f.seq.Add(1)
	f.query = strings.TrimSpace(query)
	f.page, f.match = -1, -1
	for i, pr := range f.r.read {
		pr.matches = pr.text.Find(f.query)
		f.r.read[i] = pr
		f.r.invalidate(i)
	}
	f.status.SetText("")
}

// marks are the matches marked over page.
func (f *finder) marks(page int) pagetext.Marks {
	m := pagetext.Marks{Matches: f.r.read[page].matches, Current: -1}
	if page == f.page {
		m.Current = f.match
	}
	return m
}

// next shows the match after the one shown for a positive dir, before
// it for a negative one: the next on its page, else the first (or
// last) on the nearest page round them that has one, read off the
// loop. Without a match shown it starts from the page at the top of
// the viewport. It reports whether there is a query to find.
func (f *finder) next(dir int) bool {
	read := f.r.read
	if f.query == "" || f.src.Pages() == 0 {
		return false
	}
	from := f.page
	if from >= 0 {
		if n := f.match + dir; n >= 0 && n < len(read[from].matches) {
			f.match = n
			f.show()
			return true
		}
	} else {
		from = f.src.topPage()
		if ms := read[from].matches; len(ms) > 0 {
			f.land(from, dir)
			return true
		}
	}
	seq := f.seq.Add(1)
	src, pages, query := f.src.source(), f.src.Pages(), f.query
	f.status.SetText(shelllocale.T("preview-find-searching"))
	f.spawn(func() {
		for i := 1; i <= pages; i++ {
			if f.seq.Load() != seq {
				return
			}
			page := ((from+dir*i)%pages + pages) % pages
			text := src.text(page)
			if len(text.Find(query)) == 0 {
				continue
			}
			pr := pageRead{text: text, links: src.links(page)}
			f.invoke(func() { f.found(seq, page, dir, &pr) })
			return
		}
		f.invoke(func() { f.found(seq, -1, dir, nil) })
	})
	return true
}

// found shows the first match (the last, for a negative dir) on page,
// whose text and links pr holds, unless the search moved on, as it does
// when what shows goes (end); -1 is a search round the pages that found
// nothing.
func (f *finder) found(seq uint64, page, dir int, pr *pageRead) {
	if seq != f.seq.Load() {
		return
	}
	if page < 0 {
		f.status.SetText(shelllocale.T("preview-find-none"))
		return
	}
	f.r.keepRead(page, *pr)
	f.land(page, dir)
}

// land shows the first match on page for a positive dir, the last for
// a negative one.
func (f *finder) land(page, dir int) {
	if old := f.page; old >= 0 && old != page {
		f.r.invalidate(old)
	}
	f.page, f.match = page, 0
	if dir < 0 {
		f.match = len(f.r.read[page].matches) - 1
	}
	f.show()
}

// show scrolls the match shown into view and says which of its page's
// it is.
func (f *finder) show() {
	pr := f.r.read[f.page]
	f.src.showAt(f.page, pr.text.Bounds(pr.matches[f.match]).Y0)
	f.r.invalidate(f.page)
	f.status.SetText(shelllocale.T("preview-find-match", i18n.Int("match", int64(f.match+1)), i18n.Int("matches", int64(len(pr.matches)))))
}
