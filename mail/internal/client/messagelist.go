package client

import (
	"context"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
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
	threadedIcon = symbolic.ListOrdered
	flatIcon     = symbolic.List
	syncIcon     = symbolic.RefreshCw
	archiveIcon  = symbolic.FileArchive
	readIcon     = symbolic.Mail
	flagIcon     = symbolic.Bookmark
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
	scroll *widget.Box
	empty  *widget.Box
	toggle *widget.Button
	// sidebarToggle shows and hides the folders sidebar.
	sidebarToggle *widget.Button
	search        *widget.SearchEntry
	compose       *widget.Button
	icon          *widget.Icon
	filters       *filterBar
	cur           *listing
	view          View
	rows          []msgRow
	// listed are the rows the list knows of: rows, or while one listing
	// becomes another, as many of its changes as the list was told.
	listed  splitRows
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
}

const notAgain = -1

type msgModel struct{ m *messageList }

func (m msgModel) Len() int { return m.m.listed.len() }

func (m msgModel) Row(i int) widget.Widget {
	m.m.ahead(i)
	return m.m.row(m.m.listed.at(i))
}

// splitRows are rows in two runs, the first of tail after the last of head.
type splitRows struct{ head, tail []msgRow }

func (r splitRows) len() int { return len(r.head) + len(r.tail) }

func (r splitRows) at(i int) msgRow {
	if i < len(r.head) {
		return r.head[i]
	}
	return r.tail[i-len(r.head)]
}

func newMessageList(c *Client, view View, filter listFilter) *messageList {
	m := &messageList{c: c, cur: newListing(Unified(), mailapi.Filter{}), view: view, again: notAgain}
	m.filters = newFilterBar(c, filter, func(f listFilter) {
		c.remembered.Change(func(r *Remembered) { r.Filter = f })
		m.reload()
	})
	m.list = widget.NewList(msgModel{m: m}, 0)
	m.list.AddClass("mail-messages")
	m.list.SetAccessibleName(locale.T().Get("mail-messages"))
	m.list.SetSelectionMode(widget.SelectionBrowse)
	m.list.OnSelect = m.selected
	m.list.OnActivate = m.activated
	m.scroll = widgets.ScrolledList(m.list, c.rowMenu(m.list,
		[]action{showAction, replyAction, replyAllAction, forwardAction},
		[]action{readAction, flagAction},
		[]action{moveAction, archiveAction, trashAction, deleteAction},
	))
	m.empty = widget.NewBox(widget.Column, 0, 0)
	m.search = widget.NewSearchEntry(c.cfg.Face(styling.Body), locale.T().Get("mail-search"))
	m.search.AddClass("mail-search")
	m.search.SetAccessibleName(searchAction.Tooltip(locale.T()))
	m.search.SetTooltip(searchAction.Tooltip(locale.T()))
	m.search.OnSearchChanged = c.search
	m.icon = c.cfg.Icon(threadedIcon)
	m.toggle = c.iconButton(viewAction, m.icon)
	m.sidebarToggle = c.actionButton(sidebarAction)
	m.compose = c.actionButton(composeAction)
	m.compose.SetAccessibleName(composeAction.Title(locale.T()))
	searchRow := widget.NewBox(widget.Row, c.cfg.Space(tokens.SpaceSM), 0)
	searchRow.AddClass("mail-search-row")
	searchRow.SetPadding(render.Insets{Top: c.cfg.Space(tokens.SpaceSM), Right: c.cfg.Space(tokens.SpaceSM), Bottom: c.cfg.Space(tokens.SpaceXS), Left: c.cfg.Space(tokens.SpaceSM)})
	searchRow.Append(m.search, true)
	searchRow.AppendAligned(m.compose, false, widget.AlignCenter)
	m.root = widget.NewBox(widget.Column, 0, 0)
	m.root.AddClass("mail-list")
	m.root.SetSizeRequest(c.cfg.Px(listW/2), 0)
	m.root.Append(c.toolbar(
		[]*widget.Button{m.sidebarToggle},
		[]*widget.Button{c.actionButton(archiveAction), c.actionButton(trashAction), c.actionButton(moveAction)},
		[]*widget.Button{c.actionButton(readAction), c.actionButton(flagAction)},
		[]*widget.Button{m.toggle, c.actionButton(syncAction)},
	), false)
	m.root.Append(searchRow, false)
	m.root.Append(m.filters.root, false)
	m.root.Append(widget.NewSeparator(widget.Horizontal), false)
	m.root.Append(m.scroll, true)
	m.root.Append(m.empty, true)
	m.labelToggle()
	m.settle()
	return m
}

func (m *messageList) source() Source { return m.cur.source }

func (m *messageList) labelToggle() {
	key, icon := "mail-view-flat", flatIcon
	if m.view == Flat {
		key, icon = "mail-view-threaded", threadedIcon
	}
	m.icon.SetThemeName(icon)
	tip := keymap.Tip(locale.T().Get(key), viewKeys)
	m.toggle.SetTooltip(tip)
	m.toggle.SetAccessibleName(tip)
}

func (m *messageList) settle() {
	shows := m.state == listReady && len(m.rows) > 0
	m.scroll.SetVisible(shows)
	m.empty.SetVisible(!shows)
	if shows {
		return
	}
	title, detail := m.emptyText()
	m.empty.Clear()
	m.empty.Append(widgets.EmptyState(m.c.cfg.Face(styling.Body), symbolic.Mail, title, detail), true)
}

func (m *messageList) emptyText() (title, detail string) {
	t := locale.T()
	switch {
	case m.state == listLoading:
		return t.Get("mail-loading"), ""
	case m.state == listSyncing:
		return t.Get("mail-folder-syncing"), t.Get("mail-folder-syncing-detail")
	case m.state == listFailed:
		return t.Get("mail-load-failed"), t.Get("mail-load-failed-detail")
	case m.state == listUnavailable:
		return t.Get("mail-unavailable"), t.Get("mail-unavailable-detail")
	case len(m.c.accounts) == 0:
		return t.Get("mail-no-accounts"), t.Get("mail-no-accounts-detail")
	case m.filters.cur.on():
		return t.Get("mail-filter-empty"), t.Get("mail-filter-empty-detail")
	default:
		return t.Get("mail-empty-folder"), ""
	}
}

func (m *messageList) unavailable() {
	m.state = listUnavailable
	m.settle()
}

func (m *messageList) load(s Source) {
	m.gen++
	m.cur = newListing(s, m.only())
	m.hold(nil)
	m.loading, m.refreshing, m.again = false, false, notAgain
	m.state = listLoading
	m.list.Reset()
	m.settle()
	m.more()
}

func (m *messageList) only() mailapi.Filter {
	return m.filters.cur.at(m.c.cfg.Now().In(m.c.cfg.Zone))
}

// refresh brings the first covering messages up to date, a page at least, and
// leaves the view and the selection where they are.
func (m *messageList) refresh(covering int) {
	if m.state != listReady || m.only() != m.cur.only {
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
	if i := m.list.Selected(); i >= 0 && i < len(m.rows) && m.want == 0 {
		was, m.want = m.rows[i].Summary, m.rows[i].ID
	}
	if !m.cur.renew(top) && m.loading {
		m.gen++
		m.loading = false
		defer m.more()
	}
	m.show()
	if at := slices.IndexFunc(m.rows, func(r msgRow) bool { return r.Thread == was.Thread }); at >= 0 && m.want == was.ID && !m.lists(was.ID) {
		m.want = m.rows[at].ID
	}
	m.following = true
	m.pick()
	m.following = false
}

func (m *messageList) lists(id int64) bool {
	return slices.ContainsFunc(m.rows, func(r msgRow) bool { return r.ID == id })
}

func (m *messageList) reload() {
	keep := m.selectedID()
	if keep != 0 && m.want == 0 {
		m.want = keep
	}
	m.load(m.cur.source)
}

func (m *messageList) reveal(id int64) { m.want = id }

func (m *messageList) syncing() bool { return m.state == listSyncing }

func (m *messageList) fetch(ctx context.Context, l *listing) ([]mailapi.Summary, error) {
	mail := m.c.cfg.Mail
	if terms, ok := l.source.Terms(); ok {
		return mail.Search(ctx, terms, l.only, l.before(), pageSize)
	}
	if l.source.Unified() {
		return mail.Inboxes(ctx, l.only, l.cursor(), pageSize)
	}
	return mail.Page(ctx, l.source.Account(), l.source.Folder(), l.only, l.cursor(), pageSize)
}

func (m *messageList) more() {
	if m.loading || m.cur.done {
		return
	}
	m.loading = true
	gen, l := m.gen, m.cur
	off(m.c, func(ctx context.Context) ([]mailapi.Summary, error) { return m.fetch(ctx, l) },
		func(page []mailapi.Summary, err error) {
			if gen != m.gen {
				return
			}
			m.loading = false
			if errors.Is(err, mailapi.ErrNotSynced) && len(l.items) == 0 {
				m.state = listSyncing
				m.settle()
				return
			}
			if err != nil {
				if len(l.items) == 0 {
					m.state = listFailed
					m.settle()
				}
				m.c.fail(locale.T().Get("mail-load-failed"), err)
				return
			}
			l.add(page)
			m.state = listReady
			m.relist()
		})
}

func (m *messageList) ahead(i int) {
	if i >= len(m.rows)-pageAhead {
		m.c.cfg.Host.Invoke(m.more)
	}
}

func (m *messageList) selectedID() int64 {
	if i := m.list.Selected(); i >= 0 && i < len(m.rows) {
		return m.rows[i].ID
	}
	return 0
}

func (m *messageList) relist() {
	keep := m.selectedID()
	m.show()
	if m.want == 0 && m.lists(keep) {
		m.want = keep
	}
	m.pick()
}

// pick selects the row of the message wanted, once it is listed, and the first
// row where none is.
func (m *messageList) pick() {
	at := slices.IndexFunc(m.rows, func(r msgRow) bool { return r.ID == m.want })
	if m.want == 0 && len(m.rows) > 0 {
		at = 0
	}
	if at >= 0 && at < len(m.rows) {
		m.want = 0
		if at != m.list.Selected() {
			m.list.Select(at)
		}
	}
}

func (m *messageList) show() {
	rows := m.cur.rows(m.view)
	for i, r := range rows {
		rows[i].FromName = m.c.names.Of(r.FromAddr, r.FromName)
	}
	m.become(rows)
	m.settle()
}

// become has the list hold now: rows that leave and rows that join are told of
// one run at a time, so the others keep their widgets, their place in view and
// their selection.
func (m *messageList) become(now []msgRow) {
	was, are := rowKeys(m.rows), rowKeys(now)
	next := make(map[rowKey]int, len(are))
	for i, k := range are {
		next[k] = i
	}
	stays := make([]bool, len(now))
	kept := make([]msgRow, 0, len(was))
	for i, k := range was {
		if at, held := next[k]; held {
			stays[at] = true
			kept = append(kept, m.rows[i])
		}
	}
	after := len(kept)
	for end := len(was); end > 0; {
		start := end - 1
		if _, held := next[was[start]]; held {
			after--
			end = start
			continue
		}
		for start > 0 {
			if _, held := next[was[start-1]]; held {
				break
			}
			start--
		}
		m.listed = splitRows{head: m.rows[:start], tail: kept[after:]}
		m.list.RowsRemoved(start, end-start)
		end = start
	}
	old := make([]msgRow, 0, max(len(now), len(kept)))
	for start := 0; start < len(now); {
		end := start
		for end < len(now) && !stays[end] {
			end++
		}
		if end > start {
			old = append(old, now[start:end]...)
			m.listed = splitRows{head: old, tail: kept}
			m.list.RowsInserted(start, end-start)
		}
		if end < len(now) {
			old, kept = append(old, kept[0]), kept[1:]
		}
		start = end + 1
	}
	old = append(old, kept...)
	m.hold(now)
	rowsChanged(m.list, old, now)
}

func (m *messageList) hold(rows []msgRow) { m.rows, m.listed = rows, splitRows{head: rows} }

func rowsChanged[R any](l *widget.List, old, now []R) {
	l.RowsChanged(func(i int) bool { return i >= len(old) || i >= len(now) || !reflect.DeepEqual(old[i], now[i]) })
}

func (m *messageList) showFlag(ids []int64, flag mailapi.Flag, set bool) {
	m.cur.setFlag(ids, flag, set)
	m.relist()
}

func (m *messageList) selected(i int) {
	if i < 0 || i >= len(m.rows) {
		return
	}
	r := m.rows[i]
	m.want = 0
	if m.following {
		return
	}
	m.c.reader.later(r.ID, r.Subject)
}

func (m *messageList) away(ids []int64) {
	at := m.list.Selected()
	m.cur.drop(ids)
	m.show()
	if len(m.rows) > 0 {
		m.list.Select(min(max(at, 0), len(m.rows)-1))
	}
}

func (m *messageList) activated(i int) {
	if i < 0 || i >= len(m.rows) {
		return
	}
	r := m.rows[i]
	if slices.Contains(r.Flags, mailapi.FlagDraft) {
		m.c.compose(Resume(r.ID))
		return
	}
	m.c.reader.show(r.ID, r.Subject)
}

func (m *messageList) flip() {
	m.view = m.view.flipped()
	m.c.remembered.Change(func(r *Remembered) { r.View = m.view })
	m.labelToggle()
	m.relist()
}

func (m *messageList) expand(open bool) {
	i := m.list.Selected()
	if m.view != Threaded || i < 0 || i >= len(m.rows) {
		return
	}
	r := m.rows[i]
	if r.child {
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

const (
	weekDays = 7
	dotPx    = 8
)

type days struct{ today, week time.Time }

func daysOf(now time.Time) days {
	y, mo, d := now.Date()
	today := time.Date(y, mo, d, 0, 0, 0, 0, now.Location())
	return days{today: today, week: today.AddDate(0, 0, 1-weekDays)}
}

func when(t, now time.Time) string {
	d := daysOf(now)
	switch {
	case !t.Before(d.today) && t.Before(d.today.AddDate(0, 0, 1)):
		return shelllocale.Desktop().Time(t)
	case !t.Before(d.week) && t.Before(d.today):
		return shelllocale.Desktop().Weekday(t)
	default:
		return shelllocale.Desktop().Date(t)
	}
}

func (m *messageList) when(unix int64) string {
	return when(time.Unix(unix, 0).In(m.c.cfg.Zone), m.c.cfg.Now().In(m.c.cfg.Zone))
}

func (m *messageList) row(r msgRow) widget.Widget {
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
	text := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	text.Append(top, false)
	text.Append(subj, false)
	text.Append(snippet, false)
	dot := widget.NewBox(widget.Row, 0, 0)
	dot.SetSizeRequest(cfg.Px(dotPx), cfg.Px(dotPx))
	if unread {
		dot.AddClass("status-dot", "info")
	}
	pad, indent := cfg.Space(tokens.SpaceSM), 0
	if r.child {
		indent = cfg.Space(tokens.SpaceLG)
	}
	box := widget.NewBox(widget.Row, pad, 0)
	box.SetPadding(render.Insets{Top: pad, Right: cfg.Space(tokens.SpaceMD), Bottom: pad, Left: pad + indent})
	box.AddClass("mail-message")
	if unread {
		box.AddClass("unread")
		from.AddClass(css.Heading)
		subj.AddClass(css.Heading)
	}
	if flagged {
		box.AddClass("flagged")
	}
	box.AppendAligned(dot, false, widget.AlignStart)
	box.Append(text, true)
	box.SetAccessibleName(joinA11y(parts))
	return box
}
