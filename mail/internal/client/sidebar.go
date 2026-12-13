package client

import (
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"

	"github.com/stubbedev/lys/mail/internal/client/locale"
	"github.com/stubbedev/lys/mail/mailapi"
)

const iconPx = 16

var roleIcons = map[string]string{
	"inbox":   "ld-mail-symbolic",
	"drafts":  "ld-pencil-symbolic",
	"sent":    "ld-send-symbolic",
	"archive": "ld-file-archive-symbolic",
	"junk":    "ld-alert-triangle-symbolic",
	"trash":   "ld-trash-2-symbolic",
}

const (
	folderIcon  = "ld-folder-symbolic"
	unifiedIcon = "ld-layers-symbolic"
)

var roleNames = map[string]string{
	"inbox":   "mail-folder-inbox",
	"drafts":  "mail-folder-drafts",
	"sent":    "mail-folder-sent",
	"archive": "mail-folder-archive",
	"junk":    "mail-folder-junk",
	"trash":   "mail-folder-trash",
}

var stateNames = map[string]string{
	mailapi.StateOffline: "mail-account-offline",
	mailapi.StateSyncing: "mail-account-syncing",
	mailapi.StateFailed:  "mail-account-failed",
	mailapi.StateSignIn:  "mail-account-sign-in",
}

func folderName(f mailapi.Folder) string {
	if key, ok := roleNames[f.Role]; ok {
		return locale.T().Get(key)
	}
	return f.Name
}

func accountName(a mailapi.Account) string {
	if a.Name != "" {
		return a.Name
	}
	return a.ID
}

type sidebar struct {
	c    *Client
	root *widget.Box
	list *widget.List
	rows []sideRow
	cur  Source
}

type sideModel struct{ s *sidebar }

func (m sideModel) Len() int { return len(m.s.rows) }

func (m sideModel) Row(i int) widget.Widget { return m.s.row(m.s.rows[i]) }

func newSidebar(c *Client) *sidebar {
	s := &sidebar{c: c}
	s.list = widget.NewList(sideModel{s: s}, 0)
	s.list.AddClass("mail-folders")
	s.list.SetAccessibleName(locale.T().Get("mail-folders"))
	s.list.SetSelectionMode(widget.SelectionBrowse)
	s.list.OnSelect = func(i int) {
		if i < 0 || i >= len(s.rows) {
			return
		}
		if src := s.rows[i].source(); src != s.cur {
			s.cur = src
			c.open(src)
		}
	}
	scroll := widget.NewScroll(s.list)
	scroll.VerticalOnly = true
	scroll.FillY = true
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.AddClass("mail-sidebar")
	s.root.SetSizeRequest(sidebarW/2, 0)
	s.root.Append(scroll, true)
	return s
}

func (s *sidebar) label(row sideRow) (text, icon string) {
	switch row.kind {
	case sideUnified:
		return locale.T().Get("mail-unified-inbox"), unifiedIcon
	case sideAccount:
		return accountName(row.account), roleIcons["inbox"]
	default:
		if icon, ok := roleIcons[row.folder.Role]; ok {
			return folderName(row.folder), icon
		}
		return folderName(row.folder), folderIcon
	}
}

func (s *sidebar) title(src Source) string {
	if at := rowOf(s.rows, src); at >= 0 {
		text, _ := s.label(s.rows[at])
		return text
	}
	return locale.T().Get("mail-title")
}

func (s *sidebar) row(row sideRow) widget.Widget {
	font, px := s.c.cfg.Font, widgets.TextPx(styling.Body, 1)
	th := widget.Current()
	text, icon := s.label(row)
	box := widget.NewBox(widget.Row, th.Spacing, 0)
	box.SetPadding(render.Insets{Top: th.Padding / 2, Right: th.Padding, Bottom: th.Padding / 2, Left: th.Padding})
	box.AddClass("mail-folder")
	if row.kind == sideFolder {
		box.SetPadding(render.Insets{Top: th.Padding / 2, Right: th.Padding, Bottom: th.Padding / 2, Left: 3 * th.Padding})
	}
	box.AppendAligned(widget.NewThemeIcon(icon, iconPx), false, widget.AlignCenter)
	name := widget.NewLabel(font, px, text, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	if row.kind != sideFolder {
		name.AddClass(css.Heading)
	}
	box.AppendAligned(name, true, widget.AlignCenter)
	parts := []string{text}
	if row.kind == sideAccount {
		if key, ok := stateNames[row.account.State]; ok {
			state := widget.NewLabel(font, widgets.TextPx(styling.Caption, 1), locale.T().Get(key), 0)
			state.AddClass(css.Caption, css.DimLabel)
			if row.account.Error != "" {
				state.SetTooltip(row.account.Error)
			}
			box.AppendAligned(state, false, widget.AlignCenter)
			parts = append(parts, locale.T().Get(key))
		}
	}
	if row.unread > 0 {
		badge := widget.NewLabel(font, widgets.TextPx(styling.Caption, 1), i18n.Shell().Integer(int64(row.unread)), 0)
		badge.AddClass("mail-unread-count", css.Numeric)
		box.AppendAligned(badge, false, widget.AlignCenter)
		parts = append(parts, locale.T().Get("mail-unread-count", i18n.Int("count", int64(row.unread))))
	}
	box.SetAccessibleName(joinA11y(parts))
	return box
}

func joinA11y(parts []string) string { return strings.Join(parts, ", ") }

func (s *sidebar) refresh() {
	s.rows = sideRows(s.c.accounts, s.c.folders)
	s.list.Changed()
	at := rowOf(s.rows, s.cur)
	switch {
	case at < 0 && s.list.Selected() >= 0:
		s.choose(Unified())
	case at >= 0 && at != s.list.Selected():
		s.list.Select(at)
	}
}

func (s *sidebar) choose(src Source) bool {
	at := rowOf(s.rows, src)
	if at < 0 {
		return false
	}
	reload := s.cur == src
	s.list.Select(at)
	if reload || s.cur != src {
		s.cur = src
		s.c.open(src)
	}
	return true
}
