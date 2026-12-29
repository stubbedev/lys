package client

import (
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/keymap"
	"github.com/stubbedev/lys/desktop/shell/places"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/desktop/tokens"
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
)

// accountState is what is the matter with an account: its name, and what is said
// where its mail would be, nothing while it may still come. What signs is mended
// by a sign-in, the others by trying again.
type accountState struct {
	name, icon, empty string
	signs             bool
}

var accountStates = map[mailapi.State]accountState{
	mailapi.StateOffline: {"mail-account-offline", symbolic.CloudOff, "mail-empty-offline", false},
	mailapi.StateSyncing: {"mail-account-syncing", symbolic.LoaderCircle, "", false},
	mailapi.StateFailed:  {"mail-account-failed", symbolic.Failed, "mail-empty-failed", false},
	mailapi.StateSignIn:  {"mail-account-sign-in", symbolic.KeyRound, "mail-empty-sign-in", true},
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
	*places.Places[Source]
	c         *Client
	rows      []sideRow
	cur       Source
	folded    map[string]bool
	explained map[string]bool
	// headed are the accounts as the headings have them.
	headed []heading
}

// heading is what stands over the folders of an account.
type heading struct {
	account           mailapi.Account
	folded, explained bool
}

func newSidebar(c *Client, folded []string) *sidebar {
	s := &sidebar{c: c, folded: make(map[string]bool, len(folded)), explained: map[string]bool{}}
	for _, account := range folded {
		s.folded[account] = true
	}
	s.Places = places.New(places.Config[Source]{
		Metrics: c.cfg.Metrics, Name: locale.T().Get("mail-folders"),
		Show: func(src Source) {
			if src != s.cur {
				s.cur = src
				c.open(src)
			}
		},
		Activate: func() { c.panes.close() },
		Head:     s.head,
		Menu: func(at widget.Widget) []widget.MenuItem {
			return keymap.Items(locale.T(), c, at, []action{syncAction, composeAction}, []action{showFoldersAction, hideFoldersAction}, []action{accountsAction})
		},
		Takes: c.takes,
		Drop:  func(src Source, _ string, _ []byte) { c.dropped(src) },
	})
	s.Root.AddClass("sidebar-pane", "mail-sidebar")
	s.Root.SetSizeRequest(c.cfg.Px(sidebarW/2), 0)
	return s
}

func (s *sidebar) label(row sideRow) (text, icon string) {
	if row.kind == sideUnified {
		return locale.T().Get("mail-unified-inbox"), unifiedIcon
	}
	if r, ok := roleOf(row.folder.Role); ok {
		return folderName(row.folder), r.icon
	}
	return row.leaf, folderIcon
}

// title is what a place is called away from the sidebar: with its account, where
// there are several.
func (s *sidebar) title(src Source) string {
	at := rowOf(s.rows, src)
	if at < 0 {
		return locale.T().Get("mail-title")
	}
	text, _ := s.label(s.rows[at])
	if row := s.rows[at]; row.kind != sideUnified && len(s.c.accounts) > 1 {
		return text + " · " + s.called(row.account)
	}
	return text
}

func (s *sidebar) place(row sideRow) places.Row[Source] {
	text, icon := s.label(row)
	p := places.Row[Source]{Key: row.src, Icon: icon, Title: text, Depth: row.depth}
	if row.kind != sideUnified {
		p.Heading = s.called(row.account)
	}
	if row.unread > 0 {
		p.Count = shelllocale.Desktop().Integer(int64(row.unread))
		p.Said = locale.T().Get("mail-unread-count", i18n.Int("count", int64(row.unread)))
	}
	return p
}

// called is what an account goes by, with its address where another has the same
// name.
func (s *sidebar) called(a mailapi.Account) string {
	name := accountName(a)
	if slices.ContainsFunc(s.c.accounts, func(o mailapi.Account) bool { return o.ID != a.ID && accountName(o) == name }) {
		return name + " · " + a.Address
	}
	return name
}

// head is the name of an account with what is the matter with it, and the button
// that folds its folders away. The whole line folds them too.
func (s *sidebar) head(inbox Source, line *widget.Box) widget.Widget {
	at := slices.IndexFunc(s.headed, func(h heading) bool { return h.account.ID == inbox.Account() })
	if at < 0 {
		return line
	}
	h, cfg := s.headed[at], s.c.cfg
	id := h.account.ID
	line.AddClass("mail-account")
	fold, opens := hideFoldersAction, widget.ExpansionExpanded
	if h.folded {
		fold, opens = showFoldersAction, widget.ExpansionCollapsed
	}
	flip := func() { s.fold(id, !h.folded) }
	line.SetOnClickWithin(flip)
	state, troubled := accountStates[h.account.State]
	quiet := troubled && h.account.State != mailapi.StateFailed && h.account.State != mailapi.StateSignIn
	if quiet {
		mark := cfg.Icon(state.icon)
		mark.AddClass("mail-account-state")
		mark.SetTooltip(locale.T().Get(state.name))
		mark.SetAccessibleName(joinA11y([]string{accountName(h.account), locale.T().Get(state.name)}))
		line.AppendAligned(mark, false, widget.AlignCenter)
	}
	b := iconButton(cfg.Icon(fold.Icon), fold.Title(locale.T()), flip)
	b.AddClass("mail-account-fold")
	b.SetAccessibleName(joinA11y([]string{accountName(h.account), fold.Title(locale.T())}))
	b.SetAccessibleExpansion(opens)
	line.AppendAligned(b, false, widget.AlignCenter)
	if !troubled || quiet {
		return line
	}
	return widget.NewBox(widget.Column, 0, 0).Append(line, false).Append(s.trouble(h, state), false)
}

// trouble says what is the matter with an account, and why once it is clicked.
func (s *sidebar) trouble(h heading, state accountState) widget.Widget {
	cfg, says := s.c.cfg, locale.T().Get(state.name)
	words := widget.NewLabel(cfg.Face(styling.Caption), says, 0)
	words.SetEllipsize(widget.EllipsizeEnd)
	what := widget.NewBox(widget.Row, cfg.Space(tokens.SpaceSM), 0)
	what.AppendAligned(cfg.Icon(state.icon), false, widget.AlignCenter)
	what.AppendAligned(words, true, widget.AlignCenter)
	b := quietButton(what, h.account.Error, func() { s.explain(h.account.ID) })
	b.AddClass("mail-account-trouble")
	reads := []string{accountName(h.account), says}
	if h.account.Error != "" {
		reads = append(reads, h.account.Error)
	}
	b.SetAccessibleName(joinA11y(reads))
	box := widget.NewBox(widget.Column, 0, 0)
	box.Append(b, false)
	if h.account.Error == "" {
		return box
	}
	b.SetAccessibleExpansion(widget.ExpansionCollapsed)
	if h.explained {
		b.SetAccessibleExpansion(widget.ExpansionExpanded)
		reason := widget.NewLabel(cfg.Face(styling.Caption), h.account.Error, 0)
		reason.SetWrap(true)
		reason.AddClass(css.Caption, css.DimLabel, "mail-account-reason")
		box.Append(reason, false)
	}
	return box
}

func (s *sidebar) picked() (sideRow, bool) {
	i := s.List.Selected()
	if i < 0 || i >= len(s.rows) {
		return sideRow{}, false
	}
	return s.rows[i], true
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

// unfold opens or folds the account whose inbox is picked.
func (s *sidebar) unfold(open bool) {
	if row, ok := s.picked(); ok && row.kind == sideInbox {
		s.fold(row.account.ID, !open)
	}
}

// foldPicked opens or folds the account of the folder picked.
func (s *sidebar) foldPicked(folded bool) {
	if row, ok := s.picked(); ok {
		s.fold(row.account.ID, folded)
	}
}

func joinA11y(parts []string) string { return strings.Join(parts, ", ") }

func (s *sidebar) refresh() {
	s.rows = sideRows(s.c.accounts, s.c.folders, s.folded)
	headed := make([]heading, len(s.c.accounts))
	for i, a := range s.c.accounts {
		headed[i] = heading{account: a, folded: s.folded[a.ID], explained: s.explained[a.ID]}
	}
	others := !slices.Equal(headed, s.headed)
	s.headed = headed
	now := make([]places.Row[Source], len(s.rows))
	for i, r := range s.rows {
		now[i] = s.place(r)
	}
	if !s.Become(now) && others {
		s.List.InvalidateHeaders()
	}
	if len(s.c.accounts) > 0 && !s.Mark(s.cur) {
		s.choose(Unified())
	}
}

func (s *sidebar) choose(src Source) bool {
	if !s.Mark(src) {
		return false
	}
	s.cur = src
	s.c.open(src)
	return true
}
