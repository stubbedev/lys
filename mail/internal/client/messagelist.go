package client

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/listrows"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	syncIcon     = symbolic.RefreshCw
	settingsIcon = symbolic.Settings
	archiveIcon  = symbolic.Archive
	flagIcon     = symbolic.Flag
	moveIcon     = symbolic.FolderOpen
)

type listState uint8

const (
	listLoading listState = iota
	listReady
	listSyncing
	listFailed
	listUnavailable
)

type messageList struct {
	c      *Client
	root   *widget.Box
	list   *widget.List
	scroll *widget.Overlay
	empty  *widgets.EmptyPage[step]
	// bar is the bar over the list, and picks the one in its place while several
	// messages are picked.
	bar, picks *widget.Box
	// title says what is listed, and counted how many are picked.
	title, counted *widget.Label
	// sidebarToggle shows and hides the folders sidebar.
	sidebarToggle *widget.Button
	search        *widget.SearchEntry
	instead       *widgets.Instead
	narrow        *narrowing
	// question is what the list shows the answer to, and asked what it is to show
	// once that is answered, nil for nothing.
	question
	asked *question
	// unask ends the reading of the answer to asked.
	unask context.CancelFunc
	// place is the folder that is listed or that a search was begun in.
	place   Source
	view    View
	rows    *listrows.Rows[Source, msgRow, rowKey]
	state   listState
	loading bool
	gen     int
	want    int64
	// refreshing is that a refresh runs, and again how many messages the one
	// asked for meanwhile covers, notAgain for none.
	refreshing bool
	again      int
	// following is that the selection follows its row, which nobody picked.
	following bool
	// changing is set while the rows become others, which the selection is then
	// told of once.
	changing bool
	// hovered is the row under the pointer, and keyed that the list was last
	// used by the keyboard.
	hovered rowID
	keyed   bool
	can     offers
	// aim is the row an action of its own is done to, nil for those selected.
	aim *msgRow
}

// question is what a list is asked for, and the messages it has of it.
type question struct {
	cur *listing
	of  listrows.Query[Source]
}

// covering is how many messages the answer to q takes in at once for the list
// to stay in place: as many as are listed where one search becomes another, for
// each may be in both, and a page elsewhere, which starts at its top.
func (q question) covering(listed question) int {
	if q.of.Place != listed.of.Place || q.of.Words == "" || listed.of.Words == "" {
		return 0
	}
	return len(listed.cur.items)
}

// cutShort is a client whose work ends with ctx.
type cutShort struct {
	*Client
	ctx context.Context
}

func (c cutShort) life() context.Context { return c.ctx }

const notAgain = -1

func newMessageList(c *Client, view View, filter listFilter) *messageList {
	cfg, t := c.cfg, locale.T()
	m := &messageList{c: c, cur: newListing(Unified(), mailapi.Filter{}), view: view, again: notAgain, can: everyOffer(), unask: func() {}}
	m.listRows()
	m.list.AddClass("mail-messages")
	m.list.SetAccessibleName(t.Get("mail-messages"))
	m.list.SetSelectionMode(widget.SelectionMultiple)
	m.list.SetModifierClicks(true)
	m.list.SetRowControls(true)
	m.list.OnSelectionChanged = func([]int) { m.selected() }
	m.list.OnActivate = m.activated
	m.list.OnPointer = m.pointed
	m.list.DragContent = func([]int) *widget.DragContent { return c.drag() }
	m.list.SetOnFocusChanged(func(focused bool) {
		if !focused {
			m.keyed = false
			m.offer()
		}
	})
	m.scroll = widgets.ScrolledList(m.list, widget.NewContextMenuFunc(cfg.Font, m.list, m.menu))
	m.empty = widgets.NewEmptyPage(cfg.Face(styling.Body), m.stepButton)

	m.sidebarToggle = keymap.Button(cfg.Metrics, t, c, sidebarAction)
	m.title = widget.NewLabel(cfg.Face(styling.Title), "", 0)
	m.bar = c.toolbar(m.sidebarToggle, m.title, keymap.Button(cfg.Metrics, t, c, syncAction), keymap.Button(cfg.Metrics, t, c, composeAction))
	m.picks, m.counted = widget.NewBox(widget.Column, 0, 0), widget.NewLabel(cfg.Face(styling.Title), "", 0)
	m.picks.SetVisible(false)

	m.search = widget.NewSearchEntry(cfg.Face(styling.Body), t.Get("mail-search"))
	m.search.AddClass("mail-search")
	m.search.SetAccessibleName(searchAction.Tooltip(t))
	m.search.SetTooltip(searchAction.Tooltip(t))
	m.search.OnSearchChanged = c.search
	m.narrow = newNarrowing(m, filter)
	pad := cfg.Space(tokens.SpaceSM)
	find := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	find.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: cfg.Space(tokens.SpaceXS), Left: pad})
	find.Append(m.search, true)
	find.AppendAligned(m.narrow.button, false, widget.AlignCenter)

	m.instead = widgets.NewInstead(cfg.Metrics)
	m.root = widget.NewBox(widget.Column, 0, 0)
	m.root.AddClass("mail-list")
	m.root.SetSizeRequest(cfg.Px(listW/2), 0)
	m.root.Append(m.bar, false)
	m.root.Append(m.picks, false)
	m.root.Append(find, false)
	m.root.Append(m.instead, false)
	m.root.Append(m.narrow.line, false)
	m.root.Append(m.scroll, true)
	m.root.Append(m.empty, true)
	m.narrow.tell()
	m.settle()
	return m
}

func (m *messageList) listRows() {
	m.rows, m.list = listrows.New[Source](rowKeys, func(r msgRow) widget.Widget { return m.row(r) })
	m.rows.ReadOn(pageAhead, func() { m.c.cfg.Host.Invoke(m.more) })
}

// latest is the listing that was asked for last.
func (m *messageList) latest() *listing {
	if m.asked != nil {
		return m.asked.cur
	}
	return m.cur
}

func (m *messageList) source() Source { return m.latest().source }

func (m *messageList) settle() {
	shows := m.state == listReady && len(m.rows.All()) > 0
	m.scroll.SetVisible(shows)
	m.empty.SetVisible(!shows)
	m.instead.Tell(m.cur.next.Instead)
	if !shows {
		m.empty.Say(m.nothing())
	}
}

// step is what there is to do where no message is listed.
type step uint8

const (
	noStep step = iota
	loadAgain
	startAgain
	syncAgain
	openAccounts
	listAll
)

// stepButton is the button that takes a step.
func (m *messageList) stepButton(next step) widget.Widget {
	icon, words, do := syncIcon, locale.T().Get("mail-try-again"), m.c.sync
	switch next {
	case loadAgain:
		do = m.reload
	case startAgain:
		do = m.c.Start
	case openAccounts:
		icon, words, do = settingsIcon, locale.T().Get("mail-open-settings"), m.c.openAccounts
	case listAll:
		icon, words, do = clearAction.Icon, clearAction.Title(locale.T()), func() { m.narrow.set(listFilter{}) }
	case noStep, syncAgain:
	}
	b := widgets.WordedButton(m.c.cfg.Face(styling.Body), icon, words, do)
	b.AddClass(css.Outline, css.Small)
	return b
}

// nothing is what stands where the messages would: what is so, and what to do
// about it.
func (m *messageList) nothing() widgets.Emptiness[step] {
	t := locale.T()
	says := func(title, detail string, next step) widgets.Emptiness[step] {
		return widgets.Emptiness[step]{Icon: symbolic.Mail, Title: title, Detail: detail, Next: next}
	}
	terms, searched := m.cur.source.Terms()
	switch {
	case m.state == listLoading:
		return says(t.Get("mail-loading"), "", noStep)
	case m.state == listSyncing:
		return says(t.Get("mail-folder-syncing"), t.Get("mail-folder-syncing-detail"), noStep)
	case m.state == listFailed:
		return says(t.Get("mail-load-failed"), t.Get("mail-load-failed-detail"), loadAgain)
	case m.state == listUnavailable:
		return says(t.Get("mail-unavailable"), t.Get("mail-unavailable-detail"), startAgain)
	case len(m.c.accounts) == 0:
		return says(t.Get("mail-no-accounts"), t.Get("mail-no-accounts-detail"), openAccounts)
	case m.cur.only != mailapi.Filter{}:
		return says(t.Get("mail-filter-empty"), t.Get("mail-filter-empty-detail"), listAll)
	case searched:
		return says(t.Get("mail-search-empty", i18n.Str("terms", terms)), t.Get("mail-search-empty-detail"), noStep)
	}
	if a, ok := m.unreached(); ok {
		state, next := accountStates[a.State], syncAgain
		if state.signs {
			next = openAccounts
		}
		return says(t.Get("mail-empty-folder"), t.Get(state.empty, i18n.Str("account", accountName(a))), next)
	}
	return says(t.Get("mail-empty-folder"), t.Get("mail-empty-folder-detail"), noStep)
}

// unreached is the first account whose mail is listed that gets no new mail.
func (m *messageList) unreached() (mailapi.Account, bool) {
	at := slices.IndexFunc(m.c.accounts, func(a mailapi.Account) bool {
		return accountStates[a.State].empty != "" && (m.cur.source.Unified() || a.ID == m.cur.source.Account())
	})
	if at < 0 {
		return mailapi.Account{}, false
	}
	return m.c.accounts[at], true
}

func (m *messageList) unavailable() {
	m.state = listUnavailable
	m.settle()
}

// load asks for the messages of s. Those of the last answer stay until there is
// another.
func (m *messageList) load(s Source) {
	m.gen++
	terms, searched := s.Terms()
	if !searched {
		m.place = s
	}
	m.asked = &question{cur: newListing(s, m.only()), of: listrows.Query[Source]{Place: m.place, Words: terms}}
	m.refreshing, m.again = false, notAgain
	m.title.SetText(m.c.titleOf(s))
	if m.state != listReady {
		m.state = listLoading
		m.settle()
	}
	m.ask()
}

// ask reads what the list is to show next, and reads no more of what was asked
// for before.
func (m *messageList) ask() {
	m.unask()
	ctx, cancel := context.WithCancel(m.c.life())
	m.unask = cancel
	m.loading = true
	gen, l, covering := m.gen, m.asked.cur, m.asked.covering(m.question)
	off(cutShort{m.c, ctx}, func(ctx context.Context) (struct{}, error) { return struct{}{}, m.fill(ctx, l, covering, nil) },
		func(_ struct{}, err error) {
			if gen == m.gen {
				m.read(l, err)
			}
		})
}

// read ends the reading of l, which err cut short.
func (m *messageList) read(l *listing, err error) {
	m.loading = false
	switch {
	case err == nil:
		m.answered(listReady)
		return
	case len(l.items) > 0:
		if m.asked != nil {
			m.answered(listReady)
		}
	case errors.Is(err, mailapi.ErrNotSynced):
		m.answered(listSyncing)
		return
	default:
		m.answered(listFailed)
	}
	m.c.fail(locale.T().Get("mail-load-failed"), err)
}

// answered has the list show what was asked for last, which came to s.
func (m *messageList) answered(s listState) {
	if m.asked != nil {
		m.question, m.asked = *m.asked, nil
	}
	m.state = s
	m.relist()
	if m.anchor() < 0 {
		m.c.reader.stop()
	}
}

func (m *messageList) only() mailapi.Filter {
	return m.narrow.cur.at(m.c.cfg.Now().In(m.c.cfg.Zone))
}

// refresh brings the first covering messages up to date, a page at least, and
// leaves the view and the selection where they are.
func (m *messageList) refresh(covering int) {
	if m.asked != nil || m.state != listReady || m.only() != m.cur.only {
		m.reload()
		return
	}
	if m.refreshing {
		m.again = max(m.again, covering)
		return
	}
	m.refreshing = true
	gen, top, threads := m.gen, newListing(m.cur.source, m.cur.only), slices.Collect(maps.Keys(m.cur.expanded))
	off(m.c, func(ctx context.Context) (struct{}, error) { return struct{}{}, m.fill(ctx, top, covering, threads) },
		func(_ struct{}, err error) {
			if gen != m.gen {
				return
			}
			m.refreshing = false
			switch {
			case errors.Is(err, mailapi.ErrNotSynced):
				m.reload()
				return
			case err != nil:
				m.c.fail(locale.T().Get("mail-load-failed"), err)
			default:
				m.renewed(top)
			}
			if again := m.again; again != notAgain {
				m.again = notAgain
				m.refresh(again)
			}
		})
}

// returned brings the list up to date with n messages back in it, wherever in
// what it holds they were.
func (m *messageList) returned(n int) { m.refresh(len(m.cur.items) + n) }

// fill fetches the first covering messages of top, and its threads.
func (m *messageList) fill(ctx context.Context, top *listing, covering int, threads []int64) error {
	for more := true; more; more = !top.done && len(top.items) < covering {
		page, err := m.fetch(ctx, top)
		if err != nil {
			return err
		}
		top.add(page)
	}
	for _, thread := range threads {
		list, err := m.c.cfg.Mail.Thread(ctx, thread, threadSize)
		if err != nil {
			return err
		}
		top.expanded[thread] = list
	}
	return nil
}

func (m *messageList) renewed(top *listing) {
	var was mailapi.Summary
	if r, ok := m.rows.At(m.anchor()); ok && m.want == 0 {
		was, m.want = r.Summary, r.ID
	}
	if !m.cur.renew(top) && m.loading {
		m.gen++
		m.loading = false
		defer m.more()
	}
	m.show()
	if at := slices.IndexFunc(m.rows.All(), func(r msgRow) bool { return r.Thread == was.Thread }); at >= 0 && m.want == was.ID && !m.lists(was.ID) {
		m.want = m.rows.All()[at].ID
	}
	m.following = true
	m.pick()
	m.following = false
}

func (m *messageList) lists(id int64) bool {
	return slices.ContainsFunc(m.rows.All(), func(r msgRow) bool { return r.ID == id })
}

func (m *messageList) reload() { m.load(m.source()) }

func (m *messageList) reveal(id int64) { m.want = id }

func (m *messageList) syncing() bool { return m.state == listSyncing }

func (m *messageList) fetch(ctx context.Context, l *listing) (page mailapi.Found, err error) {
	mail := m.c.cfg.Mail
	if terms, ok := l.source.Terms(); ok {
		return mail.Find(ctx, terms, l.only, l.next, pageSize)
	}
	if l.source.Unified() {
		page.Messages, err = mail.Inboxes(ctx, l.only, l.cursor(), pageSize)
	} else {
		page.Messages, err = mail.Page(ctx, l.source.Account(), l.source.Folder(), l.only, l.cursor(), pageSize)
	}
	return page, err
}

func (m *messageList) more() {
	l := m.cur
	if m.loading || l.done {
		return
	}
	m.loading = true
	gen := m.gen
	off(m.c, func(ctx context.Context) (mailapi.Found, error) { return m.fetch(ctx, l) },
		func(page mailapi.Found, err error) {
			if gen != m.gen {
				return
			}
			if err == nil {
				l.add(page)
			}
			m.read(l, err)
		})
}

// anchor is the row the selection is held by, -1 for none.
func (m *messageList) anchor() int {
	rows := m.list.Selection()
	switch at := m.list.Selected(); {
	case len(rows) == 0:
		return -1
	case slices.Contains(rows, at):
		return at
	}
	return rows[0]
}

func (m *messageList) several() bool { return len(m.list.Selection()) > 1 }

// one is the only row selected, false for none or several.
func (m *messageList) one() (msgRow, bool) {
	if m.several() {
		return msgRow{}, false
	}
	return m.rows.At(m.anchor())
}

func (m *messageList) selectedID() int64 {
	r, _ := m.rows.At(m.anchor())
	return r.ID
}

func (m *messageList) relist() {
	keep := m.selectedID()
	if another := m.show(); !another && m.want == 0 && m.lists(keep) {
		m.want = keep
	}
	m.pick()
}

// pick selects the row of the message wanted, once it is listed, and the first
// row where none is. Several that are selected stay so.
func (m *messageList) pick() {
	if m.several() {
		m.want = 0
		return
	}
	at := slices.IndexFunc(m.rows.All(), func(r msgRow) bool { return r.ID == m.want })
	if m.want == 0 && len(m.rows.All()) > 0 {
		at = 0
	}
	if at >= 0 && at < len(m.rows.All()) {
		m.want = 0
		if at != m.anchor() {
			m.choose(at)
		}
	}
}

func (m *messageList) choose(at int) {
	m.list.Select(at)
	m.list.RevealRow(at)
}

// unselect goes back from several messages picked to one of them.
func (m *messageList) unselect() {
	if m.several() {
		m.choose(m.anchor())
	}
}

// show has the rows be those of the listing, and reports whether they are of
// another place than before.
func (m *messageList) show() (another bool) {
	rows := m.cur.rows(m.view)
	for i, r := range rows {
		rows[i].FromName = m.c.names.Of(r.FromAddr, r.FromName)
	}
	m.changing = true
	another = m.rows.Answer(m.of, rows)
	m.changing = false
	m.tell()
	m.settle()
	return another
}

func (m *messageList) showFlag(ids []int64, flag mailapi.Flag, set bool) {
	m.cur.setFlag(ids, flag, set)
	m.relist()
}

func (m *messageList) selected() {
	if m.changing {
		return
	}
	m.tell()
	m.want = 0
	r, one := m.one()
	switch {
	case m.following:
	case one:
		m.c.reader.later(r.ID, r.Subject)
	default:
		m.c.reader.stop()
	}
}

// tell shows what can be done with what is selected now.
func (m *messageList) tell() {
	n := len(m.list.Selection())
	if several := n > 1; several != m.picks.Visible() {
		m.picks.Clear()
		if several {
			m.picks.Append(m.picksBar(), false)
		}
		m.picks.SetVisible(several)
		m.bar.SetVisible(!several)
	}
	words := locale.T().Get("mail-picked", i18n.Int("count", int64(n)))
	told := m.c.reader.tallied && words == m.counted.Text()
	m.counted.SetText(words)
	switch r, one := m.one(); {
	case told && n > 1:
	case n > 1:
		m.c.reader.tally(words)
	case m.c.reader.tallied:
		m.c.reader.untally()
		if one {
			m.c.reader.later(r.ID, r.Subject)
		}
	}
	m.offer()
}

func (m *messageList) away(ids []int64) {
	at := 0
	if rows := m.list.Selection(); len(rows) > 0 {
		at = rows[0]
	}
	m.cur.drop(ids)
	m.show()
	if n := len(m.rows.All()); n > 0 && len(m.list.Selection()) == 0 {
		m.choose(min(at, n-1))
	}
}

// activated opens the message at i, unless several are selected.
func (m *messageList) activated(i int) {
	r, ok := m.rows.At(i)
	if !ok || m.several() {
		return
	}
	if slices.Contains(r.Flags, mailapi.FlagDraft) {
		m.c.compose(Resume(r.ID))
		return
	}
	m.c.reader.show(r.ID, r.Subject)
}

func (m *messageList) flip() {
	m.view = m.view.flipped()
	m.c.remembered.Change(func(r *Remembered) { r.View = m.view })
	m.narrow.tell()
	m.relist()
}

func (m *messageList) expand(open bool) {
	r, ok := m.one()
	if m.view != Threaded || !ok || r.child {
		return
	}
	if !open {
		delete(m.cur.expanded, r.Thread)
		m.relist()
		return
	}
	if _, ok := m.cur.expanded[r.Thread]; ok || !r.thread() {
		return
	}
	gen, l := m.gen, m.cur
	off(m.c, func(ctx context.Context) ([]mailapi.Summary, error) {
		return m.c.cfg.Mail.Thread(ctx, r.Thread, threadSize)
	},
		func(list []mailapi.Summary, err error) {
			if gen != m.gen {
				return
			}
			if err != nil {
				m.c.fail(locale.T().Get("mail-load-failed"), err)
				return
			}
			l.expanded[r.Thread] = list
			m.relist()
		})
}

func sender(s mailapi.Summary) string {
	switch {
	case s.FromName != "":
		return s.FromName
	case s.FromAddr != "":
		return s.FromAddr
	default:
		return locale.T().Get("mail-unknown-sender")
	}
}

func subject(s string) string {
	if strings.TrimSpace(s) == "" {
		return locale.T().Get("mail-no-subject")
	}
	return s
}

const dotPx = 8

func (m *messageList) when(unix int64) string {
	return shelllocale.Desktop().Recent(time.Unix(unix, 0).In(m.c.cfg.Zone), m.c.cfg.Now().In(m.c.cfg.Zone))
}

func (m *messageList) row(r msgRow) *messageRow {
	cfg := m.c.cfg
	who, what, when := sender(r.Summary), subject(r.Subject), m.when(r.Date)
	unread, flagged := r.unread, slices.Contains(r.Flags, mailapi.FlagFlagged)
	top := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	from := widget.NewLabel(cfg.Face(styling.Body), who, 0)
	from.SetEllipsize(widget.EllipsizeEnd)
	from.AddClass("mail-sender")
	top.AppendAligned(from, true, widget.AlignCenter)
	parts := []string{who, what}
	if unread {
		parts = append(parts, locale.T().Get("mail-unread"))
	}
	if flagged {
		flag := cfg.Icon(flagIcon)
		flag.AddClass("mail-flag")
		top.AppendAligned(flag, false, widget.AlignCenter)
		parts = append(parts, locale.T().Get("mail-flagged"))
	}
	if r.Attachments {
		clip := cfg.Icon(attachIcon)
		clip.AddClass("mail-attachments-mark")
		top.AppendAligned(clip, false, widget.AlignCenter)
		parts = append(parts, locale.T().Get("mail-has-attachments"))
	}
	if r.thread() && !r.child {
		count := widget.NewLabel(cfg.Face(styling.Caption), shelllocale.Desktop().Integer(int64(r.count)), 0)
		count.AddClass(css.Caption, css.Numeric)
		badge := widget.NewBox(widget.Row, 0, 0)
		badge.SetPadding(render.Insets{Left: cfg.Space(tokens.SpaceXS), Right: cfg.Space(tokens.SpaceXS)})
		badge.AddClass("mail-thread-count")
		badge.AppendAligned(count, false, widget.AlignCenter)
		top.AppendAligned(badge, false, widget.AlignCenter)
		parts = append(parts, locale.T().Get("mail-thread-count", i18n.Int("count", int64(r.count))))
	}
	date := widget.NewLabel(cfg.Face(styling.Caption), when, 0)
	date.AddClass(css.Caption, css.DimLabel, css.Numeric)
	top.AppendAligned(date, false, widget.AlignCenter)
	parts = append(parts, when)
	subj := widget.NewLabel(cfg.Face(styling.Body), what, 0)
	subj.SetEllipsize(widget.EllipsizeEnd)
	subj.AddClass("mail-subject")
	snippet := widget.NewLabel(cfg.Face(styling.Caption), r.Snippet, 0)
	snippet.SetEllipsize(widget.EllipsizeEnd)
	snippet.AddClass(css.Caption, css.DimLabel)
	lines := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	lines.Append(subj, false)
	lines.Append(snippet, false)
	controls := widget.NewBox(widget.Row, 0, 0)
	controls.SetVisible(false)
	below := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceXS), 0)
	below.Append(lines, true)
	below.AppendAligned(controls, false, widget.AlignCenter)
	text := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	text.Append(top, false)
	text.Append(below, false)
	dot := widget.NewBox(widget.Row, 0, 0)
	dot.SetSizeRequest(cfg.Px(dotPx), cfg.Px(dotPx))
	if unread {
		dot.AddClass("status-dot", "info")
	}
	mark := widget.NewBox(widget.Row, 0, 0)
	mark.SetSizeRequest(0, top.Measure(widget.Column, widget.Unknown).Nat)
	mark.AppendAligned(dot, false, widget.AlignCenter)
	pad, indent := cfg.Space(tokens.SpaceSM), 0
	if r.child {
		indent = cfg.Space(tokens.SpaceLG)
	}
	box := widget.NewBox(widget.Row, pad, 0)
	box.SetPadding(render.Insets{Top: pad, Right: pad, Bottom: pad, Left: pad + indent})
	box.AddClass("mail-message")
	if unread {
		box.AddClass("unread")
		from.AddClass(css.Heading)
		subj.AddClass(css.Heading)
	}
	if flagged {
		box.AddClass("flagged")
	}
	box.AppendAligned(mark, false, widget.AlignStart)
	box.Append(text, true)
	box.SetAccessibleName(joinA11y(parts))
	row := &messageRow{Box: box, m: m, r: r, controls: controls}
	row.offer(r.rowID() == m.offering())
	return row
}
