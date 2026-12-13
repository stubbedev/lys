package preview

import (
	"strings"
	"sync/atomic"

	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/desktop/dochelper/pagetext"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
)

// The find bar's icons, their size, and how wide its field is.
const (
	previousMatchIcon = "ld-chevron-up-symbolic"
	nextMatchIcon     = "ld-chevron-down-symbolic"
	closeFindIcon     = "ld-x-symbolic"
	findIconPx        = 16
	findChars         = 24
)

// finder finds words in a document's pages: the bar over the pages its
// query is typed into, the query, and the match shown, which a step
// moves through the matches of the pages read and on through the pages
// the helper reads for it off the loop, round the document.
type finder struct {
	p      *pages
	bar    *widget.Box
	entry  *widget.Entry
	status *widget.Label
	// typing counts the bar's fields holding the keyboard.
	typing int
	query  string
	// page is the page of the match shown, -1 for none, and match which
	// of its matches it is; seq counts the searches, so one the query,
	// a step or the document overtook gives up.
	page, match int
	seq         atomic.Uint64
}

func newFinder(font render.Font, p *pages) *finder {
	f := &finder{p: p, page: -1}
	th := widget.Current()
	body := widgets.TextPx(styling.Body, 1)
	f.entry = widget.NewEntry(widget.TextFace{Font: font, Px: body}, 0)
	f.entry.SetWidthChars(findChars, findChars)
	f.entry.SetPlaceholder(i18n.T("preview-find-placeholder"))
	f.entry.SetAccessibleName(i18n.T("preview-find"))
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
	f.bar.Append(f.button(closeFindIcon, "preview-find-close", func() { f.end() }), false)
	f.bar.SetVisible(false)
	return f
}

func (f *finder) button(icon, id string, click func()) *widget.Button {
	b := widget.NewButton(widget.NewThemeIcon(icon, findIconPx), 0, 0)
	text := i18n.T(id)
	b.AddClass(css.Flat)
	b.SetTooltip(text)
	b.SetAccessibleName(text)
	b.OnClick = click
	return b
}

// open shows the bar over the pages shown and is its field, for the
// keyboard; nil while no pages show.
func (f *finder) open() *widget.Entry {
	if f.p.Pages() == 0 {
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
	for i, r := range f.p.read {
		r.matches = r.text.Find(f.query)
		f.p.read[i] = r
		f.p.slots[i].Invalidate()
	}
	f.status.SetText("")
}

// marks are the matches marked over page.
func (f *finder) marks(page int) pagetext.Marks {
	m := pagetext.Marks{Matches: f.p.read[page].matches, Current: -1}
	if page == f.page {
		m.Current = f.match
	}
	return m
}

// next shows the match after the one shown for a positive dir, before
// it for a negative one: the next on its page, else the first (or
// last) on the nearest page round the document that has one, which the
// helper reads off the loop. Without a match shown it starts from the
// page at the top of the viewport. It reports whether there is a query
// to find.
func (f *finder) next(dir int) bool {
	p := f.p
	if f.query == "" || p.Pages() == 0 {
		return false
	}
	from := f.page
	if from >= 0 {
		if n := f.match + dir; n >= 0 && n < len(p.read[from].matches) {
			f.match = n
			f.show()
			return true
		}
	} else {
		from = p.topPage()
		if ms := p.read[from].matches; len(ms) > 0 {
			f.land(from, dir)
			return true
		}
	}
	seq := f.seq.Add(1)
	gen, client, pages, query, reach := p.gen, p.doc.client, p.Pages(), f.query, p.reach()
	f.status.SetText(i18n.T("preview-find-searching"))
	p.spawn(func() {
		for i := 1; i <= pages; i++ {
			if f.seq.Load() != seq {
				return
			}
			page := ((from+dir*i)%pages + pages) % pages
			text := readPageText(client, page)
			if len(text.Find(query)) == 0 {
				continue
			}
			r := pageRead{text: text, links: readPageLinks(client, page, reach)}
			p.invoke(func() { f.found(gen, seq, page, dir, &r) })
			return
		}
		p.invoke(func() { f.found(gen, seq, -1, dir, nil) })
	})
	return true
}

// found shows the first match (the last, for a negative dir) on page,
// whose text and links r holds, unless the document or the search
// moved on; -1 is a search round the document that found nothing.
func (f *finder) found(gen, seq uint64, page, dir int, r *pageRead) {
	p := f.p
	if gen != p.gen || seq != f.seq.Load() {
		return
	}
	if page < 0 {
		f.status.SetText(i18n.T("preview-find-none"))
		return
	}
	p.keepRead(page, *r)
	f.land(page, dir)
}

// land shows the first match on page for a positive dir, the last for
// a negative one.
func (f *finder) land(page, dir int) {
	if old := f.page; old >= 0 && old != page {
		f.p.slots[old].Invalidate()
	}
	f.page, f.match = page, 0
	if dir < 0 {
		f.match = len(f.p.read[page].matches) - 1
	}
	f.show()
}

// show scrolls the match shown into view and says which of its page's
// it is.
func (f *finder) show() {
	p := f.p
	r := p.read[f.page]
	p.showAt(f.page, r.text.Bounds(r.matches[f.match]).Y0)
	p.slots[f.page].Invalidate()
	f.status.SetText(i18n.T("preview-find-match", i18n.Int("match", int64(f.match+1)), i18n.Int("matches", int64(len(r.matches)))))
}
