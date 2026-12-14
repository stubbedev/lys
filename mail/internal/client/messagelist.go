package client

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/mailto"
)

const (
	threadedIcon = "ld-list-ordered-symbolic"
	flatIcon     = "ld-list-symbolic"
	syncIcon     = "ld-refresh-cw-symbolic"
	archiveIcon  = "ld-file-archive-symbolic"
	trashIcon    = "ld-trash-2-symbolic"
	readIcon     = "ld-mail-symbolic"
	flagIcon     = "ld-bookmark-symbolic"
	moveIcon     = "ld-folder-open-symbolic"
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
	c       *Client
	root    *widget.Box
	list    *widget.List
	scroll  *widget.Scroll
	empty   *widget.Box
	toggle  *widget.Button
	search  *widget.SearchEntry
	icon    *widget.Icon
	cur     *listing
	view    View
	rows    []msgRow
	state   listState
	loading bool
	gen     int
	want    int64
}

type msgModel struct{ m *messageList }

func (m msgModel) Len() int { return len(m.m.rows) }

func (m msgModel) Row(i int) widget.Widget {
	m.m.ahead(i)
	return m.m.row(m.m.rows[i])
}

func newMessageList(c *Client) *messageList {
	m := &messageList{c: c, cur: newListing(Unified()), view: Threaded}
	th := widget.Current()
	m.list = widget.NewList(msgModel{m: m}, 0)
	m.list.AddClass("mail-messages")
	m.list.SetAccessibleName(locale.T().Get("mail-messages"))
	m.list.SetSelectionMode(widget.SelectionBrowse)
	m.list.OnSelect = m.selected
	m.list.OnActivate = m.activated
	m.scroll = widget.NewScroll(m.list)
	m.scroll.VerticalOnly = true
	m.scroll.FillY = true
	m.empty = widget.NewBox(widget.Column, 0, 0)
	bar := widget.NewBox(widget.Row, th.Spacing, th.Padding)
	bar.AddClass("mail-list-bar", css.Toolbar)
	m.search = widget.NewSearchEntry(widget.TextFace{Font: c.cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, locale.T().Get("mail-search"))
	m.search.AddClass("mail-search")
	m.search.SetAccessibleName(locale.T().Get("mail-search"))
	m.search.OnSearchChanged = c.search
	bar.AppendAligned(m.search, true, widget.AlignCenter)
	for _, a := range []struct {
		icon, key string
		do        func()
	}{
		{archiveIcon, "mail-archive", c.archive},
		{trashIcon, "mail-trash", c.trash},
		{readIcon, "mail-toggle-read", c.toggleRead},
		{flagIcon, "mail-toggle-flag", c.toggleFlag},
		{moveIcon, "mail-move", c.moveTo},
		{composeIcon, "mail-compose-new", func() { c.compose(NewMessage(mailto.Mail{})) }},
	} {
		b := widget.NewButton(widget.NewThemeIcon(a.icon, iconPx), 0, 0)
		b.AddClass(css.Ghost, css.Icon, css.Small)
		b.SetTooltip(locale.T().Get(a.key))
		b.SetAccessibleName(locale.T().Get(a.key))
		b.OnClick = a.do
		bar.AppendAligned(b, false, widget.AlignCenter)
	}
	m.icon = widget.NewThemeIcon(threadedIcon, iconPx)
	m.toggle = widget.NewButton(m.icon, 0, 0)
	m.toggle.AddClass(css.Ghost, css.Icon, css.Small)
	m.toggle.OnClick = m.flip
	sync := widget.NewButton(widget.NewThemeIcon(syncIcon, iconPx), 0, 0)
	sync.AddClass(css.Ghost, css.Icon, css.Small)
	sync.SetTooltip(locale.T().Get("mail-sync"))
	sync.SetAccessibleName(locale.T().Get("mail-sync"))
	sync.OnClick = c.sync
	bar.AppendAligned(m.toggle, false, widget.AlignCenter)
	bar.AppendAligned(sync, false, widget.AlignCenter)
	m.root = widget.NewBox(widget.Column, 0, 0)
	m.root.AddClass("mail-list")
	m.root.SetSizeRequest(listW/2, 0)
	m.root.Append(bar, false)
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
	m.toggle.SetTooltip(locale.T().Get(key))
	m.toggle.SetAccessibleName(locale.T().Get(key))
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
	m.empty.Append(widgets.EmptyState(widget.TextFace{Font: m.c.cfg.Font, Px: widgets.TextPx(styling.Body, 1)}, "ld-mail-symbolic", title, detail), true)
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
	m.cur = newListing(s)
	m.rows = nil
	m.loading = false
	m.state = listLoading
	m.list.Reset()
	m.settle()
	m.more()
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
		return mail.Search(ctx, terms, l.before(), pageSize)
	}
	if l.source.Unified() {
		return mail.Inboxes(ctx, l.cursor(), pageSize)
	}
	return mail.Page(ctx, l.source.Account(), l.source.Folder(), l.cursor(), pageSize)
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
			if mailapi.NotSynced(err) && len(l.items) == 0 {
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
	if m.want != 0 {
		keep = m.want
	}
	m.rows = m.cur.rows(m.view)
	m.list.Refresh()
	m.settle()
	if at := slices.IndexFunc(m.rows, func(r msgRow) bool { return r.ID == keep }); at >= 0 {
		m.want = 0
		if at != m.list.Selected() {
			m.list.Select(at)
		}
	}
}

func (m *messageList) selected(i int) {
	if i < 0 || i >= len(m.rows) {
		return
	}
	r := m.rows[i]
	m.want = 0
	m.c.reader.later(r.ID, r.Subject)
}

func (m *messageList) away(ids []int64) {
	at := m.list.Selected()
	m.cur.drop(ids)
	m.rows = m.cur.rows(m.view)
	m.list.Refresh()
	m.settle()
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
	m.view = 1 - m.view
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

func (m *messageList) when(unix int64) string {
	t := time.Unix(unix, 0).In(m.c.cfg.Zone)
	now := m.c.cfg.Now().In(m.c.cfg.Zone)
	if y, mo, d := t.Date(); y == now.Year() && mo == now.Month() && d == now.Day() {
		return i18n.Shell().Time(t)
	}
	return i18n.Shell().Date(t)
}

func (m *messageList) row(r msgRow) widget.Widget {
	font, body, small := m.c.cfg.Font, widgets.TextPx(styling.Body, 1), widgets.TextPx(styling.Caption, 1)
	th := widget.Current()
	left := th.Padding
	if r.child {
		left = 3 * th.Padding
	}
	who, what, when := sender(r.Summary), subject(r.Subject), m.when(r.Date)
	top := widget.NewBox(widget.Row, th.Spacing, 0)
	from := widget.NewLabel(widget.TextFace{Font: font, Px: body}, who, 0)
	from.SetEllipsize(widget.EllipsizeEnd)
	date := widget.NewLabel(widget.TextFace{Font: font, Px: small}, when, 0)
	date.AddClass(css.Caption, css.DimLabel, css.Numeric)
	top.AppendAligned(from, true, widget.AlignCenter)
	parts := []string{who, what, when}
	if r.thread() && !r.child {
		count := widget.NewLabel(widget.TextFace{Font: font, Px: small}, i18n.Shell().Integer(int64(r.count)), 0)
		count.AddClass("mail-thread-count", css.Caption, css.Numeric)
		top.AppendAligned(count, false, widget.AlignCenter)
		parts = append(parts, locale.T().Get("mail-thread-count", i18n.Int("count", int64(r.count))))
	}
	top.AppendAligned(date, false, widget.AlignCenter)
	subj := widget.NewLabel(widget.TextFace{Font: font, Px: body}, what, 0)
	subj.SetEllipsize(widget.EllipsizeEnd)
	snippet := widget.NewLabel(widget.TextFace{Font: font, Px: small}, r.Snippet, 0)
	snippet.SetEllipsize(widget.EllipsizeEnd)
	snippet.AddClass(css.Caption, css.DimLabel)
	box := widget.NewBox(widget.Column, th.Spacing/4, 0)
	box.SetPadding(render.Insets{Top: th.Padding / 2, Right: th.Padding, Bottom: th.Padding / 2, Left: left})
	box.AddClass("mail-message")
	if r.unread {
		box.AddClass("unread")
		from.AddClass(css.Heading)
		subj.AddClass(css.Heading)
		parts = append(parts, locale.T().Get("mail-unread"))
	}
	if slices.Contains(r.Flags, mailapi.FlagFlagged) {
		box.AddClass("flagged")
		parts = append(parts, locale.T().Get("mail-flagged"))
	}
	box.Append(top, false)
	box.Append(subj, false)
	box.Append(snippet, false)
	box.SetAccessibleName(joinA11y(parts))
	return box
}
