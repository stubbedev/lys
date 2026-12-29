package client

import (
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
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
	folderIcon  = symbolic.Folder
	unifiedIcon = symbolic.Layers
)

const (
	foldedIcon   = symbolic.ChevronRight
	unfoldedIcon = symbolic.ChevronDown
	countChars   = 4
)

type accountState struct{ name, icon string }

var accountStates = map[mailapi.State]accountState{
	mailapi.StateOffline: {"mail-account-offline", symbolic.CloudOff},
	mailapi.StateSyncing: {"mail-account-syncing", symbolic.LoaderCircle},
	mailapi.StateFailed:  {"mail-account-failed", symbolic.Failed},
	mailapi.StateSignIn:  {"mail-account-sign-in", symbolic.KeyRound},
}

func folderName(f mailapi.Folder) string {
	if r, ok := roleOf(f.Role); ok {
		return locale.T().Get(r.name)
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
	c         *Client
	root      *widget.Box
	list      *widget.List
	rows      []sideRow
	cur       Source
	folded    map[string]bool
	explained map[string]bool
}

type sideModel struct{ s *sidebar }

func (m sideModel) Len() int { return len(m.s.rows) }

func (m sideModel) Row(i int) widget.Widget { return m.s.row(m.s.rows[i]) }

func newSidebar(c *Client, folded []string) *sidebar {
	s := &sidebar{c: c, folded: make(map[string]bool, len(folded)), explained: map[string]bool{}}
	for _, account := range folded {
		s.folded[account] = true
	}
	s.list = widget.NewList(sideModel{s: s}, 0)
	s.list.SetVariedHeights(true)
	s.list.AddClass("mail-folders")
	s.list.SetAccessibleName(locale.T().Get("mail-folders"))
	s.list.SetSelectionMode(widget.SelectionBrowse)
	s.list.SetSingleClickActivate(true)
	s.list.OnActivate = func(int) { c.panes.close() }
	s.list.OnSelect = func(i int) {
		if i < 0 || i >= len(s.rows) {
			return
		}
		if src := s.rows[i].src; src != s.cur {
			s.cur = src
			c.open(src)
		}
	}
	s.root = widget.NewBox(widget.Column, 0, 0)
	s.root.AddClass("mail-sidebar")
	s.root.SetSizeRequest(c.cfg.Px(sidebarW/2), 0)
	s.root.SetPadding(render.Insets{Top: c.cfg.Space(tokens.SpaceXS), Bottom: c.cfg.Space(tokens.SpaceXS)})
	s.root.Append(widgets.ScrolledList(s.list, c.rowMenu(s.list,
		[]action{syncAction, composeAction},
		[]action{showFoldersAction, hideFoldersAction},
	)), true)
	return s
}

func (s *sidebar) label(row sideRow) (text, icon string) {
	switch row.kind {
	case sideUnified:
		return locale.T().Get("mail-unified-inbox"), unifiedIcon
	case sideAccount:
		return accountName(row.account), folderRoles[0].icon
	default:
		if r, ok := roleOf(row.folder.Role); ok {
			return folderName(row.folder), r.icon
		}
		return row.leaf, folderIcon
	}
}

func (s *sidebar) title(src Source) string {
	if at := rowOf(s.rows, src); at >= 0 {
		text, _ := s.label(s.rows[at])
		return text
	}
	return locale.T().Get("mail-title")
}

type sideLine struct {
	*widget.Box
	targets []target
}

type target struct {
	at widget.Boundser
	do func()
}

func (l *sideLine) ClickAt(p widget.Point) {
	for _, t := range l.targets {
		if t.at.Bounds().Contains(p.X, p.Y) {
			t.do()
			return
		}
	}
}

func (s *sidebar) row(row sideRow) widget.Widget {
	cfg := s.c.cfg
	text, icon := s.label(row)
	pad := cfg.Space(tokens.SpaceSM)
	line := widget.NewBox(widget.Row, pad, 0)
	parts := []string{text}
	var targets []target
	switch row.kind {
	case sideAccount:
		fold := s.folder(row)
		line.AppendAligned(fold, false, widget.AlignCenter)
		targets = append(targets, target{at: fold, do: func() { s.fold(row.account.ID, !row.folded) }})
	case sideFolder:
		line.AppendAligned(widget.NewSpacer(row.depth*cfg.Space(tokens.SpaceMD), 0), false, widget.AlignCenter)
		line.AppendAligned(cfg.Icon(icon), false, widget.AlignCenter)
	default:
		line.AppendAligned(cfg.Icon(icon), false, widget.AlignCenter)
	}
	name := widget.NewLabel(cfg.Face(styling.Body), text, 0)
	name.SetEllipsize(widget.EllipsizeEnd)
	line.AppendAligned(name, true, widget.AlignCenter)
	box := widget.NewBox(widget.Column, cfg.Space(tokens.Space2XS), 0)
	box.SetPadding(render.Insets{Top: pad / 2, Right: pad, Bottom: pad / 2, Left: pad})
	box.AddClass("mail-folder")
	box.Append(line, false)
	if row.kind == sideAccount {
		box.InsertAt(0, widget.NewSpacer(0, 0), true)
		box.AddClass("mail-account")
		name.SetSizePx(cfg.Face(styling.Caption).Px)
		name.AddClass(css.CaptionHeading, css.DimLabel)
		if state, ok := accountStates[row.account.State]; ok {
			mark := s.state(row.account, state)
			line.AppendAligned(mark, false, widget.AlignCenter)
			targets = append(targets, target{at: mark, do: func() { s.explain(row.account.ID) }})
			parts = append(parts, locale.T().Get(state.name))
			if row.account.Error != "" {
				parts = append(parts, row.account.Error)
			}
			if row.explained && row.account.Error != "" {
				reason := widget.NewLabel(cfg.Face(styling.Caption), row.account.Error, 0)
				reason.SetWrap(true)
				reason.AddClass(css.Caption, css.DimLabel, "mail-account-reason")
				box.Append(reason, false)
			}
		}
	}
	if row.kind == sideUnified {
		name.AddClass(css.Heading)
	}
	if row.unread > 0 {
		count := widget.NewLabel(cfg.Face(styling.Caption), shelllocale.Desktop().Integer(int64(row.unread)), 0)
		count.SetWidthChars(countChars)
		count.SetAlignment(render.AlignEnd)
		count.AddClass("mail-unread-count", css.Caption, css.Numeric)
		line.AppendAligned(count, false, widget.AlignCenter)
		parts = append(parts, locale.T().Get("mail-unread-count", i18n.Int("count", int64(row.unread))))
	}
	box.SetAccessibleName(joinA11y(parts))
	return &sideLine{Box: box, targets: targets}
}

func (s *sidebar) folder(row sideRow) *widget.Icon {
	a := hideFoldersAction
	if row.folded {
		a = showFoldersAction
	}
	i := s.c.cfg.Icon(a.Icon)
	i.AddClass("mail-account-folder")
	i.SetTooltip(a.Title(locale.T()))
	return i
}

func (s *sidebar) picked() (sideRow, bool) {
	i := s.list.Selected()
	if i < 0 || i >= len(s.rows) {
		return sideRow{}, false
	}
	return s.rows[i], true
}

func (s *sidebar) state(a mailapi.Account, state accountState) *widget.Icon {
	i := s.c.cfg.Icon(state.icon)
	i.AddClass("mail-account-state", string(a.State))
	i.SetTooltip(locale.T().Get(state.name))
	return i
}

func (s *sidebar) explain(account string) {
	s.explained[account] = !s.explained[account]
	s.refresh()
}

func (s *sidebar) fold(account string, folded bool) {
	if s.folded[account] == folded {
		return
	}
	if folded {
		s.folded[account] = true
	} else {
		delete(s.folded, account)
	}
	s.c.remembered.Change(func(r *Remembered) { r.Folded = slices.Sorted(maps.Keys(s.folded)) })
	if folded && s.cur.Account() == account && s.cur != FolderOf(account, mailapi.Inbox) {
		s.cur = FolderOf(account, mailapi.Inbox)
		s.c.open(s.cur)
	}
	s.refresh()
}

func (s *sidebar) unfold(open bool) {
	if row, ok := s.picked(); ok && row.kind == sideAccount {
		s.fold(row.account.ID, !open)
	}
}

func joinA11y(parts []string) string { return strings.Join(parts, ", ") }

func (s *sidebar) refresh() {
	old := s.rows
	s.rows = sideRows(s.c.accounts, s.c.folders, s.folded, s.explained)
	listrows.Changed(s.list, old, s.rows)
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
