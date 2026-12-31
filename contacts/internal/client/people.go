package client

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/contacts/contactsapi"
	"github.com/stubbedev/lys/contacts/internal/client/locale"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/listrows"
	"github.com/stubbedev/lys/desktop/shell/panes"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

// entry is a row of the list: one person, or two who may be the same.
type entry struct {
	key    string
	who    []contactsapi.Summary
	title  string
	detail string
	// section is the letter or the month that the row is under, "" for none.
	section string
	// leads is that it is the first of its section, which it then names.
	leads bool
}

func (e entry) ids() []contactsapi.CardID {
	out := make([]contactsapi.CardID, len(e.who))
	for i, w := range e.who {
		out[i] = w.ID
	}
	return out
}

func keysOf(entries []entry) []string {
	out := make([]string, len(entries))
	for i, e := range entries {
		out[i] = e.key
	}
	return out
}

func personEntry(s contactsapi.Summary) entry {
	name := cmp.Or(s.Name, locale.T().Get("contacts-nameless"))
	detail := s.Organization
	if detail == "" || detail == name {
		detail = cmp.Or(s.Email, s.Phone)
	}
	if detail == name {
		detail = ""
	}
	return entry{key: string(s.ID), who: []contactsapi.Summary{s}, title: name, detail: detail}
}

// answer are the rows of a query, and what was searched for instead of its
// words, "" for nothing else.
type answer struct {
	rows    []entry
	instead string
}

func answerTo(ctx context.Context, q listrows.Query[Place], service Service, now time.Time, months [12]string) (answer, error) {
	if q.Words != "" {
		found, err := service.Find(ctx, q.Words, contactsapi.MaxFound)
		return answer{rows: entriesOf(found.People), instead: found.Instead}, err
	}
	rows, err := q.Place.read(ctx, service, now, months)
	for i := range rows {
		rows[i].leads = rows[i].section != "" && (i == 0 || rows[i-1].section != rows[i].section)
	}
	return answer{rows: rows}, err
}

// read are the rows of p.
func (p Place) read(ctx context.Context, service Service, now time.Time, months [12]string) ([]entry, error) {
	switch p.Kind {
	case PlaceDays:
		return daysToCome(ctx, service, now, months)
	case PlaceDuplicates:
		return pairsToSettle(ctx, service)
	default:
		all, err := service.AllPeople(ctx, p.filter())
		out := entriesOf(all)
		for i, s := range all {
			out[i].section = s.Section()
		}
		return out, err
	}
}

func entriesOf(people []contactsapi.Summary) []entry {
	out := make([]entry, len(people))
	for i, s := range people {
		out[i] = personEntry(s)
	}
	return out
}

func daysToCome(ctx context.Context, service Service, now time.Time, months [12]string) ([]entry, error) {
	days, err := service.Days(ctx)
	if err != nil {
		return nil, err
	}
	all, err := service.AllPeople(ctx, contactsapi.Filter{})
	if err != nil {
		return nil, err
	}
	known := make(map[contactsapi.CardID]contactsapi.Summary, len(all))
	for _, s := range all {
		known[s.ID] = s
	}
	type coming struct {
		contactsapi.Day
		at    time.Time
		years int
	}
	next := make([]coming, len(days))
	for i, d := range days {
		next[i].Day = d
		next[i].at, next[i].years = d.Next(now)
	}
	slices.SortStableFunc(next, func(a, b coming) int { return a.at.Compare(b.at) })
	out := make([]entry, len(next))
	for i, d := range next {
		who := known[d.Person]
		out[i] = entry{
			key: string(d.Person) + "/" + string(d.Occasion), who: []contactsapi.Summary{who}, title: d.Name,
			detail: dayComing(d.Occasion, d.at, d.years, now), section: months[d.at.Month()-1],
		}
	}
	return out, nil
}

var occasionMessages = map[contactsapi.Occasion]string{contactsapi.Birthday: "contacts-turns", contactsapi.Anniversary: "contacts-years-ago"}

// dayComing says when a day is and how many years it is then.
func dayComing(o contactsapi.Occasion, at time.Time, years int, now time.Time) string {
	when := shelllocale.Desktop().Date(at)
	today, _ := i18n.RecentDays(now)
	switch {
	case at.Equal(today):
		when = locale.T().Get("contacts-today")
	case at.Equal(today.AddDate(0, 0, 1)):
		when = locale.T().Get("contacts-tomorrow")
	}
	if years == 0 {
		return when
	}
	return locale.T().Get(occasionMessages[o], i18n.Str("when", when), i18n.Int("years", int64(years)))
}

var likenesses = map[contactsapi.Likeness]string{
	contactsapi.SameName: "contacts-same-name", contactsapi.SameEmail: "contacts-same-email", contactsapi.SamePhone: "contacts-same-phone",
}

func pairsToSettle(ctx context.Context, service Service) ([]entry, error) {
	pairs, err := service.Duplicates(ctx, pairsLimit)
	out := make([]entry, len(pairs))
	for i, p := range pairs {
		out[i] = pairEntry(p)
	}
	return out, err
}

func pairEntry(p contactsapi.Pair) entry {
	title := p.A.Name
	if p.B.Name != p.A.Name {
		title = locale.T().Get("contacts-two", i18n.Str("one", p.A.Name), i18n.Str("other", p.B.Name))
	}
	return entry{
		key: string(p.A.ID) + "/" + string(p.B.ID), who: []contactsapi.Summary{p.A, p.B},
		title: title, detail: locale.T().Get(likenesses[p.Why]),
	}
}

// people is the list of them.
type people struct {
	c       *Client
	root    *widget.Box
	pane    *listPane
	list    *widget.List
	rows    *listrows.Rows[Place, entry, string]
	shows   *widget.Box
	letters *letters
	empty   *widget.Box
	title   *widget.Label
	search  *widget.SearchEntry
	instead *widgets.Instead
	side    *widget.Button
	add     *widget.Button

	// at is what was asked for last. The list shows the last answer until there
	// is one to it.
	at listrows.Query[Place]
	// gen counts the queries, so that an answer to one that was left is dropped.
	gen int
	// known is that the list shows an answer to at, and unread why there was none.
	known  bool
	unread error
	// reading is that the people are being read, and again that they changed
	// meanwhile.
	reading, again bool
	// says is what stands in the place of an empty list.
	says emptiness
	// left is where the row was that is being taken away, for the one after it to
	// be shown, and -1 for none.
	left int
	// telling is set while the list is told what is selected, rather than tells
	// it.
	telling bool
}

func newPeople(c *Client) *people {
	cfg, t := c.cfg, locale.T()
	l := &people{c: c, left: -1}
	l.rows, l.list = listrows.New[Place](keysOf, l.row)
	l.list.SetVariedHeights(true)
	l.list.AddClass("contacts-list")
	l.list.SetAccessibleName(t.Get("contacts-list"))
	l.list.SetSelectionMode(widget.SelectionMultiple)
	l.list.SetModifierClicks(true)
	l.list.OnSelectionChanged = func([]int) {
		if !l.telling {
			c.page.showEntries(l.chosen())
		}
		l.markLetter()
	}
	l.list.OnActivate = func(i int) {
		if e, ok := l.rows.At(i); ok {
			l.list.Select(i)
			c.page.showEntries([]entry{e})
			c.panes.TurnTo(panes.Page)
			c.page.takeKeyboard()
		}
	}
	l.list.OnPointer = func(row int, e widget.PointerEvent) bool {
		if e.Button != evdev.BTNRight {
			return false
		}
		if row >= 0 && !slices.Contains(l.list.Selection(), row) {
			l.list.Select(row)
		}
		return row < 0
	}
	l.list.DragContent = l.drag
	l.letters = newLetters(cfg, l.jump)
	scroll := widgets.ScrolledList(l.list, widget.NewContextMenu(cfg.Font, l.list, keymap.Items(t, c, l.list, c.actions.people...)...))
	l.shows = widget.NewBox(widget.Row, 0, 0)
	l.shows.Append(scroll, true)
	l.shows.Append(l.letters.root, false)
	l.empty = widget.NewBox(widget.Column, 0, 0)

	l.side = c.iconButton(c.actions.sidebar)
	l.title = widget.NewLabel(cfg.Face(styling.Title), "", 0)
	l.title.AddClass("pane-title")
	l.title.SetEllipsize(widget.EllipsizeEnd)
	bar := c.toolbar()
	bar.AppendAligned(l.side, false, widget.AlignCenter)
	bar.AppendAligned(l.title, true, widget.AlignCenter)
	l.add = c.iconButton(c.actions.begin)
	bar.AppendAligned(l.add, false, widget.AlignCenter)
	l.search = widget.NewSearchEntry(cfg.Face(styling.Body), t.Get("contacts-search"))
	l.search.SetAccessibleName(t.Get("contacts-search"))
	l.search.SetTooltip(c.actions.search.Tooltip(t))
	l.search.OnSearchChanged = l.find
	field := &searchField{Box: widget.NewBox(widget.Row, 0, 0).Append(l.search, true), l: l}
	pad := cfg.Space(tokens.SpaceSM)
	field.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: cfg.Space(tokens.SpaceXS), Left: pad})
	l.instead = widgets.NewInstead(cfg.Metrics)
	l.root = widget.NewBox(widget.Column, 0, 0)
	l.root.AddClass("contacts-list-pane")
	l.root.Append(bar, false)
	l.root.Append(field, false)
	l.root.Append(l.instead, false)
	l.pane = newListPane(c)
	l.pane.Append(l.shows, true)
	l.pane.Append(l.empty, true)
	l.root.Append(l.pane, true)
	l.settle()
	return l
}

// searchField goes from the search to whom it found by the keys that would.
type searchField struct {
	*widget.Box
	l *people
}

// InterceptKey implements widget.KeyInterceptor.
func (f *searchField) InterceptKey(_ widget.Widget, a widget.KeyAction, _ widget.Mods) bool {
	l := f.l
	if a != widget.KeyDown && a != widget.KeyEnter {
		return false
	}
	if !l.known || len(l.rows.All()) == 0 {
		return true
	}
	switch a {
	case widget.KeyDown:
		if len(l.list.Selection()) == 0 {
			l.list.Select(0)
		}
		l.c.focus(l.list)
	case widget.KeyEnter:
		l.list.OnActivate(max(0, l.list.Selected()))
	}
	return true
}

// typed begins a search with what is typed in the list.
func (l *people) typed(r rune) {
	l.c.panes.ShowList()
	l.search.SetText(string(r))
	l.c.focus(l.search)
	l.find(string(r))
}

// show lists what is in p.
func (l *people) show(p Place) {
	l.search.SetText("")
	l.ask(listrows.Query[Place]{Place: p})
}

func (l *people) find(words string) {
	if words = strings.TrimSpace(words); words != l.at.Words {
		l.ask(listrows.Query[Place]{Place: l.at.Place, Words: words})
	}
}

func (l *people) ask(q listrows.Query[Place]) {
	l.at = q
	l.gen++
	l.known, l.reading, l.again, l.unread = false, false, false, nil
	l.name()
	l.refresh()
}

// name tells what is listed.
func (l *people) name() {
	if l.at.Words != "" {
		l.title.SetText(locale.T().Get("contacts-found"))
		return
	}
	l.title.SetText(l.c.title(l.at.Place))
}

// refresh reads again what is in the list.
func (l *people) refresh() {
	if l.reading {
		l.again = true
		return
	}
	l.reading = true
	gen, q, service, now, months := l.gen, l.at, l.c.cfg.Service, l.c.cfg.now(), l.c.cfg.Clock.Months
	ask(l.c, func(ctx context.Context) (answer, error) { return answerTo(ctx, q, service, now, months) }, func(got answer, err error) {
		if gen != l.gen {
			return
		}
		l.reading, l.unread = false, err
		if err != nil {
			l.c.cfg.Log.Printf("contacts: %v", err)
			if !l.known {
				l.instead.Tell("")
				l.hold(nil)
			}
			l.settle()
			return
		}
		l.known = true
		l.instead.Tell(got.instead)
		l.become(got.rows)
		if l.again {
			l.again = false
			l.refresh()
		}
	})
}

// become shows entries, with the one that is open selected.
func (l *people) become(entries []entry) {
	l.hold(entries)
	l.settle()
	l.mark()
}

// hold has the rows be entries, the answer to what was asked. What was chosen
// in another place is not shown on.
func (l *people) hold(entries []entry) {
	chosen := len(l.list.Selection()) > 0
	l.telling = true
	another := l.rows.Answer(l.at, entries)
	l.telling = false
	if another && chosen {
		l.c.page.clear()
	}
	l.letters.become(entries)
	l.markLetter()
}

// markLetter shows which letter the row selected is under.
func (l *people) markLetter() {
	if e, any := l.rows.At(l.list.Selected()); any {
		l.letters.mark(e.section)
	}
}

// mark selects what is open. Where nothing is, or it was taken away here, the
// row that is in its place is opened.
func (l *people) mark() {
	chosen := l.chosen()
	if v, many := l.c.page.view.(*several); many && !slices.Equal(keysOf(v.entries), keysOf(chosen)) {
		l.c.page.showEntries(chosen)
	}
	if len(chosen) > 1 {
		return
	}
	rows, open := l.rows.All(), l.c.page.key()
	of := func(e entry) bool {
		return e.key == open || len(e.who) == 1 && slices.Contains(e.ids(), contactsapi.CardID(open))
	}
	at := slices.IndexFunc(rows, of)
	if e, any := l.rows.At(l.list.Selected()); any && of(e) {
		at = l.list.Selected()
	}
	tell := func(do func()) {
		l.telling = true
		do()
		l.telling = false
	}
	switch {
	case at >= 0:
		if !slices.Equal(l.list.Selection(), []int{at}) {
			tell(func() { l.list.Select(at) })
			l.list.Reveal(at)
		}
	case l.left >= 0:
		next := l.left
		l.left = -1
		if len(rows) == 0 {
			l.c.page.clear()
			return
		}
		l.list.Select(min(next, len(rows)-1))
	case l.c.page.vacant() && len(rows) > 0 && l.at.Words == "":
		l.list.Select(0)
	default:
		tell(l.list.UnselectAll)
	}
}

// chosen are the rows that are selected.
func (l *people) chosen() []entry {
	var out []entry
	for _, i := range l.list.Selection() {
		if e, ok := l.rows.At(i); ok {
			out = append(out, e)
		}
	}
	return out
}

// leave has the row after those selected open once they are gone.
func (l *people) leave() {
	if all := l.list.Selection(); len(all) > 0 {
		l.left = all[0]
	}
}

// stay has what was left open, as it is still there.
func (l *people) stay() { l.left = -1 }

// jump goes to the first row of a section.
func (l *people) jump(section string) {
	if at := slices.IndexFunc(l.rows.All(), func(e entry) bool { return e.section == section }); at >= 0 {
		l.list.Select(at)
		l.list.Lead(at)
	}
}

// listPane has the list and its letters, or what stands in the place of an empty
// one. It takes the files of contacts, and the pictures of their codes, that are
// dropped on it, and leaves the window its keys that a list moves by as well.
type listPane struct {
	*widget.Box
	widgets.FileDrop
	c *Client
}

func newListPane(c *Client) *listPane {
	p := &listPane{Box: widget.NewBox(widget.Column, 0, 0), c: c}
	p.FileDrop = widgets.FileDrop{Mark: p.Box, Class: dropping, Dropped: func(paths []string, _ widget.Point) { c.ReadFiles(paths) }}
	return p
}

// DragEnter implements widget.DragEnterer. People who are dragged in the window
// are here already.
func (p *listPane) DragEnter(mimes []string, at widget.Point) string {
	if len(p.c.dragged) > 0 {
		return ""
	}
	return p.FileDrop.DragEnter(mimes, at)
}

// InterceptKey implements widget.KeyInterceptor.
func (*listPane) InterceptKey(_ widget.Widget, a widget.KeyAction, mods widget.Mods) bool {
	return mods&widget.ModAlt != 0 && (a == widget.KeyUp || a == widget.KeyDown)
}

// nextSection goes by letters from the row selected.
func (l *people) nextSection(by int) {
	sections := l.letters.sections
	if len(sections) == 0 {
		return
	}
	at := -1
	if e, ok := l.rows.At(l.list.Selected()); ok {
		at = slices.Index(sections, e.section)
	}
	l.jump(sections[min(max(at+by, 0), len(sections)-1)])
}

func (l *people) settle() {
	shows := len(l.rows.All()) > 0
	l.shows.SetVisible(shows)
	l.empty.SetVisible(!shows)
	if shows {
		return
	}
	says := l.nothing()
	if says == l.says {
		return
	}
	l.says = says
	l.empty.Clear()
	if says == (emptiness{}) {
		return
	}
	state := widgets.EmptyState(l.c.cfg.Face(styling.Body), says.icon, says.title, says.detail)
	if next := says.next.actions(l.c); len(next) > 0 {
		state.SetChild(l.c.offers(next))
	}
	l.empty.Append(state, true)
}

// emptiness is what an empty list says, and what there is to do about it.
type emptiness struct {
	icon, title, detail string
	next                remedy
}

// remedy is what there is to do about an empty list.
type remedy uint8

const (
	noRemedy remedy = iota
	readAgain
	addPeople
)

func (r remedy) actions(c *Client) []action {
	switch r {
	case readAgain:
		return []action{c.actions.sync}
	case addPeople:
		return []action{c.actions.begin, c.actions.importFiles}
	default:
		return nil
	}
}

func (l *people) nothing() emptiness {
	t, icon := locale.T(), placeLooks[l.at.Place.Kind].icon
	says := func(title string, next remedy) emptiness {
		return emptiness{icon: icon, title: t.Get(title), detail: t.Get(title + "-detail"), next: next}
	}
	switch {
	case l.unread != nil:
		return says("contacts-read-failed", readAgain)
	case !l.known:
		return emptiness{}
	case l.at.Words != "":
		return says("contacts-nobody-found", noRemedy)
	}
	switch l.at.Place.Kind {
	case PlaceDays:
		return says("contacts-no-days", noRemedy)
	case PlaceDuplicates:
		return says("contacts-no-pairs", noRemedy)
	case PlaceGroup:
		return says("contacts-none-in-group", noRemedy)
	default:
		return says("contacts-none", addPeople)
	}
}

func (l *people) row(e entry) widget.Widget {
	cfg := l.c.cfg
	line := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	line.AddClass("contacts-row")
	pad := cfg.Space(tokens.SpaceXS)
	line.SetPadding(render.Insets{Top: pad, Bottom: pad, Left: cfg.Space(tokens.SpaceSM), Right: cfg.Space(tokens.SpaceSM)})
	faces := widget.NewBox(widget.Row, cfg.Space(tokens.Space2XS), 0)
	for _, w := range e.who {
		faces.AppendAligned(l.c.faces.Of(w, rowFace), false, widget.AlignCenter)
	}
	line.AppendAligned(faces, false, widget.AlignCenter)
	name := widget.NewLabel(cfg.Face(styling.Body), e.title, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	text := widget.NewBox(widget.Column, 0, 0)
	text.Append(name, false)
	said := []string{e.title}
	if e.detail != "" {
		detail := widget.NewLabel(cfg.Face(styling.Caption), e.detail, 0)
		detail.AddClass(css.Caption, css.DimLabel)
		detail.SetEllipsize(widget.EllipsizeEnd)
		text.Append(detail, false)
		said = append(said, e.detail)
	}
	line.AppendAligned(text, true, widget.AlignCenter)
	if e.leads {
		section := widget.NewLabel(cfg.Face(styling.Caption), e.section, 0)
		section.AddClass(css.CaptionHeading, css.DimLabel)
		line.AppendAligned(section, false, widget.AlignCenter)
	}
	line.SetAccessibleName(strings.Join(said, ", "))
	return line
}

// anchor is the row that is selected, for a question about it.
func (l *people) anchor() widget.Boundser {
	if at, ok := l.list.ItemBounds(l.list.Selected()); ok && l.c.panes.ListShows() {
		return app.AnchorRect(at)
	}
	return l.add
}
