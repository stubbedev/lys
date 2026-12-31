package bar

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/desktop/shell/widgets"
	"github.com/stubbedev/lys/desktop/styling"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const (
	mailMarkReadIcon = symbolic.Check
	mailArchiveIcon  = symbolic.FileArchive
	mailLookIcon     = symbolic.Eye

	mailFailureClass = "mail-section-failure"
)

// mailView is the mail dropdown: an accordion of the counted accounts,
// each header the account's icon, name and unread count, each section
// the newest unread messages the service peeks at.
type mailView struct {
	ctx  ModuleContext
	font render.Font
	px   float64

	*widget.Box
	pages     *widget.Stack
	card      *widget.Box
	accordion *widget.Accordion
	sections  []*mailSection
	open      map[string]bool
	errorText *widget.Label

	*openFollow
	popoverHook
}

// mailSection is one account's accordion item and what its body shows.
type mailSection struct {
	id     string
	item   *widget.AccordionItem
	icon   *widget.Icon
	status *widget.Box
	signIn *widget.Label
	count  *widget.Badge
	state  *widget.Label
	body   *widget.Box
	// failure says that the account, and unread that its peek, cannot be read.
	failure, unread *widget.Alert
	none            *widget.Label
	messages        *widget.ItemGroup
	rows            *widgets.KeptRows[mailRowKey, peekedMessage]
}

// peekedMessage is a message of a peek, the one at at.
type peekedMessage struct {
	mailapi.Summary
	peek []mailapi.Summary
	at   int
}

// mailRowKey is what makes a row its message's, quoted one with a line of its text.
type mailRowKey struct {
	id     int64
	quoted bool
}

func peekedMessages(peek []mailapi.Summary) []peekedMessage {
	out := make([]peekedMessage, len(peek))
	for i, m := range peek {
		out[i] = peekedMessage{Summary: m, peek: peek, at: i}
	}
	return out
}

func mailDropdown(ctx ModuleContext) widget.Widget {
	font, px := dropdownFont(ctx)
	v := &mailView{ctx: ctx, font: font, px: px, open: map[string]bool{}}
	v.openFollow = newOpenFollow(ctx, v.follow)
	v.Box = widget.NewBox(widget.Column, 0, 0)
	v.AddClass("dropdown", "mail-dropdown")
	v.Append(dropdownHeader(font, symbolic.Mail, shelllocale.T("dropdown-mail-title")), false)
	v.card = widget.NewBox(widget.Column, 0, 0)
	v.card.AddClass(css.Card, "mail-dropdown-list")
	v.card.SetPadding(render.Insets{Left: dropdownInset(), Right: dropdownInset()})
	v.pages = pageStack()
	v.pages.Add("accounts", growingScroll(scrolledCard(v.card, "")))
	v.pages.Add("error", v.errorPage())
	empty := widgets.EmptyState(widget.TextFace{Font: font, Px: px}, symbolic.Mail, shelllocale.T("dropdown-mail-empty-title"), shelllocale.T("dropdown-mail-empty-description"))
	empty.AddClass("mail-dropdown-empty")
	v.pages.Add("empty", empty)
	content := dropdownContent()
	content.Append(v.pages, true)
	v.Append(content, true)
	return v
}

func (v *mailView) errorPage() widget.Widget {
	page := widgets.EmptyState(widget.TextFace{Font: v.font, Px: v.px}, symbolic.Mail, shelllocale.T("dropdown-mail-error-title"), "")
	page.AddClass("mail-dropdown-error")
	v.errorText = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	v.errorText.AddClass("error-text", css.DimLabel)
	v.errorText.SetAlignment(render.AlignCenter)
	v.errorText.SetWrap(true)
	page.SetChild(v.errorText)
	return page
}

func mailFailure(st mail.State) error {
	if len(st.Accounts) == 0 {
		return st.Err
	}
	errs := make([]error, 0, len(st.Accounts))
	for _, a := range st.Accounts {
		if a.Err == nil {
			return nil
		}
		errs = append(errs, a.Err)
	}
	return errors.Join(errs...)
}

// rebuild shows the service's state: the error or empty page, or the
// accordion, its sections rebuilt when the accounts changed.
func (v *mailView) rebuild() {
	if v.ctx.Mail == nil {
		return
	}
	st := v.ctx.Mail.State()
	if err := mailFailure(st); err != nil {
		showFailureDetail(v.errorText, err)
		v.pages.Show("error")
		return
	}
	if len(st.Accounts) == 0 {
		v.pages.Show("empty")
		return
	}
	if !v.sameAccounts(st.Accounts) {
		v.buildSections(st.Accounts)
	}
	for i, a := range st.Accounts {
		v.sections[i].show(a)
	}
	v.pages.Show("accounts")
}

func (v *mailView) sameAccounts(accounts []mail.AccountUnread) bool {
	return slices.EqualFunc(v.sections, accounts, func(s *mailSection, a mail.AccountUnread) bool { return s.id == a.ID })
}

// buildSections replaces the accordion with one section per account,
// each open as it was left.
func (v *mailView) buildSections(accounts []mail.AccountUnread) {
	if v.accordion != nil {
		v.card.Remove(v.accordion)
	}
	v.accordion = widget.NewAccordion(widget.AccordionMultiple)
	v.accordion.AddClass("mail-accounts")
	v.sections = make([]*mailSection, len(accounts))
	for i, a := range accounts {
		v.sections[i] = v.newSection(a.ID)
		v.accordion.Append(v.sections[i].item)
	}
	v.card.Append(v.accordion, false)
}

func (v *mailView) newSection(id string) *mailSection {
	s := &mailSection{id: id, body: widget.NewBox(widget.Column, 0, 0)}
	s.body.AddClass("mail-section-body")
	s.item = widget.NewAccordionItem(v.font, "", s.body)
	s.item.AddClass("mail-section", "mail-dropdown-row")
	s.item.SetDuration(v.ctx.Config.Animations.InteractionTime())
	s.icon = widget.NewThemeIcon("", itemIconPx)
	s.item.SetLeading(s.icon)
	s.count = widget.NewBadge(v.font, "")
	s.count.AddClass("mail-account-count")
	s.state = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-mail-account-error"), 0)
	s.state.AddClass("error-text", css.Caption)
	s.signIn = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-mail-sign-in"), 0)
	s.signIn.AddClass("mail-sign-in", css.Caption, css.DimLabel)
	s.status = widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	for _, w := range []interface{ SetVAlign(widget.Align) }{s.count, s.state, s.signIn} {
		w.SetVAlign(widget.AlignCenter)
	}
	s.item.SetTrailing(s.status)
	s.failure, s.unread = writeAlert(v.font, mailFailureClass), writeAlert(v.font, mailFailureClass)
	s.none = widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, shelllocale.T("dropdown-mail-no-unread"), 0)
	s.none.AddClass("mail-section-empty", css.DimLabel)
	s.none.SetWrap(true)
	s.messages = widget.NewItemGroup()
	s.messages.AddClass("mail-messages")
	s.rows = widgets.NewKeptRows(func(m peekedMessage) mailRowKey { return mailRowKey{id: m.ID, quoted: m.Snippet != ""} }, v.messageRow)
	if v.open[id] {
		s.item.SetOpen(true)
		s.item.Finish()
	}
	s.item.OnToggled = func(open bool) {
		if open {
			v.open[id] = true
		} else {
			delete(v.open, id)
		}
	}
	return s
}

// show puts a on the section's header, its sign-in wait beside its
// count or failure, and on its body.
func (s *mailSection) show(a mail.AccountUnread) {
	s.item.SetTitle(a.Name)
	s.icon.SetThemeName(a.Icon)
	s.item.SetClass("failed", a.Err != nil)
	s.item.SetClass("sign-in", a.SignIn)
	s.count.SetText(strconv.FormatUint(uint64(a.Count), 10))
	s.count.SetVariant(mailCountVariant(a.Count))
	var status []widget.Widget
	if a.SignIn {
		status = append(status, s.signIn)
	}
	if a.Err != nil {
		status = append(status, s.state)
	} else {
		status = append(status, s.count)
	}
	s.status.SetChildren(status...)
	s.body.SetChildren(s.parts(a)...)
}

// parts are what the body shows of a: why it cannot be read, or its newest
// unread messages, or that it has none, and why those cannot be read.
func (s *mailSection) parts(a mail.AccountUnread) []widget.Widget {
	showFailure(s.failure, shelllocale.T("dropdown-mail-error-title"), a.Err)
	showFailure(s.unread, shelllocale.T("dropdown-mail-peek-error"), a.PeekErr)
	s.messages.SetItems(s.rows.Of(peekedMessages(a.Peek))...)
	switch {
	case a.Err != nil:
		return []widget.Widget{s.failure}
	case len(a.Peek) > 0 && a.PeekErr != nil:
		return []widget.Widget{s.messages, s.unread}
	case a.PeekErr != nil:
		return []widget.Widget{s.unread}
	case len(a.Peek) > 0:
		return []widget.Widget{s.messages}
	}
	return []widget.Widget{s.none}
}

func mailCountVariant(n uint32) widget.BadgeVariant {
	if n == 0 {
		return widget.BadgeSecondary
	}
	return widget.BadgeDefault
}

// messageRow is a peeked message: its sender and time over its subject
// and a line of its text, then a line of labelled actions under the
// text, Quick Look among its peek, mark read and archive; it opens the
// message in lys-mail-client, and its context menu offers that and its
// actions.
func (v *mailView) messageRow(m peekedMessage) widgets.KeptRow[peekedMessage] {
	shown := m
	row := widget.NewItem(v.font, "", "")
	row.SetSmall(true)
	row.SetEllipsize(true)
	row.AddClass("mail-message")
	at := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	at.AddClass("mail-message-time", css.Caption, css.DimLabel, css.Numeric)
	row.AddAction(at)
	snippet := widget.NewLabel(widget.TextFace{Font: v.font, Px: v.px}, "", 0)
	snippet.AddClass("mail-message-snippet", css.Caption, css.DimLabel)
	snippet.SetEllipsize(widget.EllipsizeEnd)
	if m.Snippet != "" {
		row.AddDetail(snippet)
	}
	open := widget.NewAction("mail-open", func() { v.openMessage(m.ID) })
	row.SetOnActivate(open.Activate)
	menu := []widget.MenuItem{widget.ActionItem(shelllocale.T("mail-open"), open)}
	actions := widget.NewBox(widget.Row, widget.Current().Spacing, 0)
	actions.AddClass("mail-message-actions")
	var look func()
	if v.ctx.MailLook != nil {
		look = func() { v.ctx.MailLook(quicklookMessages(shown.peek), shown.at) }
	}
	for _, c := range v.messageCommands(m.ID, look) {
		actions.Append(v.messageButton(c), false)
		menu = append(menu, widget.ActionItem(c.label, c.action))
	}
	row.AddBelow(actions)
	return widgets.KeptRow[peekedMessage]{Root: widget.NewContextMenu(v.font, row, menu...), Show: func(m peekedMessage) {
		shown = m
		row.SetTitle(cmp.Or(m.FromName, m.FromAddr))
		row.SetDescription(cmp.Or(m.Subject, shelllocale.T("dropdown-mail-no-subject")))
		at.SetText(v.messageTime(m.Date))
		snippet.SetText(m.Snippet)
	}}
}

// messageCommand is one of a message row's actions: a button under its
// text, styled as class, and an entry of its context menu, both running
// action, named class.
type messageCommand struct {
	icon, label, class string
	action             *widget.Action
}

func newMessageCommand(icon, label, class string, run func()) messageCommand {
	return messageCommand{icon: icon, label: label, class: class, action: widget.NewAction(class, run)}
}

// messageCommands are message id's actions: Quick Look (look, nil for
// none), mark read and archive, the last two disabled while either
// runs.
func (v *mailView) messageCommands(id int64, look func()) []messageCommand {
	var markRead, archive messageCommand
	act := func(do func(context.Context, int64) error, failed string) func() {
		return func() {
			markRead.action.SetEnabled(false)
			archive.action.SetEnabled(false)
			serviceWrite(v.ctx, func(c context.Context) error { return do(c, id) }, func(err error) {
				markRead.action.SetEnabled(true)
				archive.action.SetEnabled(true)
				if err != nil {
					toastFailure(v.ctx.Toast, "mail", failed, err)
					return
				}
				v.dismissNotice(id)
			})
		}
	}
	markRead = newMessageCommand(mailMarkReadIcon, shelllocale.T("mail-mark-read"), "mail-mark-read", act(v.ctx.Mail.MarkRead, shelllocale.T("dropdown-mail-mark-read-failed")))
	archive = newMessageCommand(mailArchiveIcon, shelllocale.T("mail-archive"), "mail-archive", act(v.ctx.Mail.Archive, shelllocale.T("dropdown-mail-archive-failed")))
	if look == nil {
		return []messageCommand{markRead, archive}
	}
	return []messageCommand{newMessageCommand(mailLookIcon, shelllocale.T("mail-notification-look"), "mail-look", func() {
		v.dismissNotice(id)
		look()
	}), markRead, archive}
}

// messageButton is c's button under a message row's text: a small
// outlined button showing its icon and its label.
func (v *mailView) messageButton(c messageCommand) *widget.Button {
	face := widget.NewButtonContent(widget.TextFace{Font: v.font, Px: v.px * styling.Caption.Ratio()}, c.icon, c.label)
	b := dropdownButton(face, nil, c.class, css.Outline, css.Small)
	b.BindAction(c.action)
	return b
}

// openMessage shows message id in lys-mail-client, raised with a token minted
// from the click, and toasts why it could not.
func (v *mailView) openMessage(id int64) {
	v.popdown()
	notifyui.WithActivationToken(notifyui.Minter(v.ctx.App), func(token string) {
		v.ctx.Go(func() {
			err := v.ctx.Mail.Open(v.ctx.Life(), id, token)
			if err == nil {
				v.ctx.Invoke(func() { v.dismissNotice(id) })
				return
			}
			v.ctx.Invoke(func() { toastFailure(v.ctx.Toast, "mail", openFailure(err), err) })
		})
	})
}

// dismissNotice closes the new-mail notifications about message id, as
// pressing an action on one does.
func (v *mailView) dismissNotice(id int64) {
	if v.ctx.Notifications != nil {
		v.ctx.Notifications.DismissRef(mail.RefOf(id))
	}
}

func openFailure(err error) string {
	switch {
	case errors.Is(err, mail.ErrMessageGone):
		return shelllocale.T("dropdown-mail-message-gone")
	case errors.Is(err, mail.ErrNoClient):
		return shelllocale.T("dropdown-mail-client-missing")
	}
	return shelllocale.T("dropdown-mail-open-failed")
}

// messageTime is when a message came: the time of day for one of
// today in the shell's clock format, the weekday for one of the past
// week, else its date.
func (v *mailView) messageTime(unix int64) string {
	return mailTime(time.Unix(unix, 0), v.ctx.Clock.Now(), shellClock(v.ctx.Config))
}

const mailWeek = 7

func mailTime(at, now time.Time, clock clockTimes) string {
	at = at.In(now.Location())
	day := func(t time.Time) time.Time {
		y, m, d := t.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	days := int(day(now).Sub(day(at)).Hours() / 24)
	switch {
	case days == 0:
		return clockText(at, clock, shelllocale.ClockNames())
	case days > 0 && days < mailWeek:
		return shelllocale.Desktop().Weekday(at)
	default:
		return shelllocale.Desktop().Date(at)
	}
}

func (v *mailView) follow(life context.Context) {
	v.rebuild()
	if v.ctx.Mail == nil {
		return
	}
	ticks, stop := v.ctx.Mail.Subscribe()
	v.ctx.Go(func() {
		defer stop()
		for {
			select {
			case <-life.Done():
				return
			case _, ok := <-ticks:
				if !ok {
					return
				}
				v.ctx.Invoke(v.rebuild)
			}
		}
	})
}
