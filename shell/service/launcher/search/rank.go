package search

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/launchermatch"
	"github.com/stubbedev/lys/lib/intconv"
)

const (
	// subtitlePenalty ranks a match beside a row's title, in its alert, its
	// subtitle or its keywords, below the same match in its title.
	subtitlePenalty = 24
	// acrossMost is the most that a match across the folder and the name is worth,
	// less than any other, whatever is added to it, and acrossStep what one of its
	// points takes.
	acrossMost = 8
	acrossStep = 32
	// sectionStickiness is how far a section must overtake another
	// before they swap, so sections do not trade places on every
	// keystroke.
	sectionStickiness = 12
	// flatRowCap bounds a flat list: past this nobody is reading, they
	// type another letter.
	flatRowCap = 200
	// recentRows is how many rows an empty query suggests.
	recentRows = 8
	// answerScore puts a provider's answers above its searched rows.
	answerScore = 1 << 20
	// queriedScore is a Querier's first row's score before its weight,
	// each later row one less, so they keep the order they came in.
	queriedScore = 64
)

// hit is one matched entry of a corpus.
type hit struct {
	index int32
	match match
}

// corpus is one provider's rows matched against the query, on the engine
// goroutine. The matcher reads them as they were published, so a list kept
// between sessions costs the next one nothing.
type corpus struct {
	prov    Provider
	spec    Spec
	entries []Entry
	// hits are every match of lastQuery with its match score, so a query
	// extending it rescans only them. Scores carry no query boost, so
	// they stay valid while the query narrows.
	hits      []hit
	lastQuery string
	scanned   bool
	// tested counts the rows matched against, the work a query costs.
	tested uint64
	// asked is the query a Querier was last asked while asking, ask
	// numbers it, and stop cancels it.
	asked  string
	asking bool
	ask    uint64
	stop   context.CancelFunc
	// outOfScope is a provider the level's scope leaves out.
	outOfScope bool
}

func newCorpus(p Provider) *corpus { return &corpus{prov: p, spec: p.Spec()} }

// forget stops a Querier's question and drops its rows; publishes of
// the question it stopped no longer land.
func (c *corpus) forget() {
	if c.stop != nil {
		c.stop()
		c.stop = nil
	}
	c.asked, c.asking = "", false
	c.ask++
	c.entries = nil
	c.scanned, c.lastQuery = false, ""
}

// set replaces the rows.
func (c *corpus) set(entries []Entry) {
	c.entries = entries
	c.scanned, c.lastQuery = false, ""
}

// matcher matches rows against a query, over memory reused from one to
// the next.
type matcher struct {
	query         launchermatch.FuzzyQuery
	title, beside []rune
}

// match matches e.
func (m *matcher) match(e *Entry) (match, bool) {
	m.beside = m.beside[:0]
	if e.SubtitleFit == launchermatch.FitFolder {
		if m.query.Misses(nil, e.Subtitle, "/", e.Title) {
			return match{}, false
		}
		m.beside = launchermatch.AppendHaystack(m.beside, e.Subtitle)
	} else {
		if m.query.Misses(nil, e.Title, e.Alert, e.Subtitle, e.Keywords) {
			return match{}, false
		}
		for _, more := range [...]string{e.Alert, e.Subtitle, e.Keywords} {
			if more != "" {
				m.beside = launchermatch.AppendHaystack(append(m.beside, ' '), more)
			}
		}
	}
	m.title = launchermatch.AppendHaystack(m.title[:0], e.Title)
	return scoreRow(&m.query, m.title, m.beside, e.SubtitleFit)
}

// scoreRow matches a row by its title, and by what it has beside it.
func scoreRow(q *launchermatch.FuzzyQuery, title, other []rune, fit launchermatch.Fit) (match, bool) {
	score, place, ok := q.ScoreBeside(title, other, fit)
	return match{score: intconv.Clamp[int32](score), place: place}, ok
}

// match is how well a row matches, and where.
type match struct {
	score int32
	place launchermatch.Place
}

// worth is the score of a row that matches so, with lift for what else speaks for
// it: less where a word is only beside its title, and least where one goes across
// both.
func (m match) worth(lift int32) int32 {
	switch m.place {
	case launchermatch.Across:
		return min(max((m.score+lift)/acrossStep, 1), acrossMost)
	case launchermatch.Beside:
		return max(m.score-subtitlePenalty, acrossMost+1) + lift
	case launchermatch.InTitle:
	}
	return m.score + lift
}

// scan brings hits up to query: only the last query's hits when query
// extends it, a query that narrows matching a subset by construction.
func (c *corpus) scan(m *matcher, query string) {
	narrowed := c.scanned && c.lastQuery != "" && strings.HasPrefix(query, c.lastQuery)
	c.scanned, c.lastQuery = true, query
	if narrowed {
		c.tested += uint64(len(c.hits))
		kept := c.hits[:0]
		for _, h := range c.hits {
			if found, ok := m.match(&c.entries[h.index]); ok {
				kept = append(kept, hit{index: h.index, match: found})
			}
		}
		c.hits = kept
		return
	}
	c.tested += uint64(len(c.entries))
	c.hits = c.hits[:0]
	for i := range c.entries {
		if found, ok := m.match(&c.entries[i]); ok {
			c.hits = append(c.hits, hit{index: intconv.Clamp[int32](i), match: found})
		}
	}
}

// ranked is a candidate row on its way into the list.
type ranked struct {
	corpus *corpus
	index  int32
	score  int32
	// answer is an Answerer's or a Searcher's row, which indexes nothing;
	// found marks the Searcher's.
	answer *Entry
	found  bool
}

// foundRow is a Searcher's row f of c, scored score.
func foundRow(c *corpus, f *Found, score int32) ranked {
	return ranked{corpus: c, answer: &f.Entry, found: true, score: score}
}

func (r ranked) entry() *Entry {
	if r.answer != nil {
		return r.answer
	}
	return &r.corpus.entries[r.index]
}

// better orders candidates: score, then their own order, then the shorter title (a closer
// match of the same letters), then the title, then the id, so equal
// scores order the same on every run.
func better(a, b ranked) int {
	if a.score != b.score {
		return cmp.Compare(b.score, a.score)
	}
	ea, eb := a.entry(), b.entry()
	if c := cmp.Compare(ea.Order, eb.Order); c != 0 {
		return c
	}
	if c := cmp.Compare(len(ea.Title), len(eb.Title)); c != 0 {
		return c
	}
	if c := strings.Compare(ea.Title, eb.Title); c != 0 {
		return c
	}
	return strings.Compare(ea.ID, eb.ID)
}

// insertTop keeps out sorted and at most limit long, cheaper than
// sorting every hit of a large corpus for the few that show.
func insertTop(out []ranked, r ranked, limit int) []ranked {
	if len(out) == limit && better(r, out[len(out)-1]) >= 0 {
		return out
	}
	at, _ := slices.BinarySearchFunc(out, r, better)
	if len(out) == limit {
		copy(out[at+1:], out[at:])
		out[at] = r
		return out
	}
	return slices.Insert(out, at, r)
}

// sectionRows is one section's candidates, best first.
type sectionRows struct {
	section Section
	rows    []ranked
}

// orderSections places sections by their best row, Answer first and Web
// last. A section keeps its place in prev until another beats it by
// sectionStickiness; with pin set (rows that arrived late for a query
// already showing) prev's order stands outright and newcomers go after
// it, so what is on screen does not move.
func orderSections(sections []sectionRows, prev []Section, pin bool) []Section {
	// Insertion sort: a handful of sections, stable, and with no closure
	// to allocate per keystroke.
	for i := 1; i < len(sections); i++ {
		for j := i; j > 0 && sectionBefore(&sections[j], &sections[j-1], prev, pin); j-- {
			sections[j], sections[j-1] = sections[j-1], sections[j]
		}
	}
	out := prev[:0]
	for i := range sections {
		out = append(out, sections[i].section)
	}
	return out
}

func sectionFixed(sec Section) int {
	switch sec {
	case SectionAnswer:
		return -1
	case SectionFallbacks:
		return 1
	}
	return 0
}

// sectionBefore reports a strictly before b.
func sectionBefore(a, b *sectionRows, prev []Section, pin bool) bool {
	if fa, fb := sectionFixed(a.section), sectionFixed(b.section); fa != fb {
		return fa < fb
	}
	pa, pb := slices.Index(prev, a.section), slices.Index(prev, b.section)
	if pin {
		switch {
		case pa >= 0 && pb >= 0:
			return pa < pb
		case pa >= 0:
			return true
		case pb >= 0:
			return false
		}
	}
	diff := int(a.rows[0].score) - int(b.rows[0].score)
	if pa >= 0 && pb >= 0 && diff > -sectionStickiness && diff < sectionStickiness {
		return pa < pb
	}
	if diff != 0 {
		return diff > 0
	}
	return a.section < b.section
}
