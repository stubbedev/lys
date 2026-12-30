package bar

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n/shelllocale"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/shell/treetest"
	"github.com/stubbedev/lys/lib/evdev"
	"github.com/stubbedev/lys/lib/fdnotify"
	"github.com/stubbedev/lys/lib/render"
	"github.com/stubbedev/lys/lib/testbuild"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/waittest"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/service/notificationsipc"
	"github.com/stubbedev/lys/shell/shell/quicklook"
	"github.com/stubbedev/lys/ui/widget"
)

func peekMessage(id, date int64, from, subject, snippet string) mailapi.Summary {
	return mailapi.Summary{ID: id, Thread: id * 10, Date: date, FromName: from, Subject: subject, Snippet: snippet}
}

// peekedMail is Work with three unread messages and Home with none.
func peekedMail(now time.Time) staticMail {
	st := workAndHome(3)
	st.newest = map[string][]mailapi.Summary{
		"work/INBOX": {
			peekMessage(1, now.Unix(), "Ada", "Lunch", "Shall we meet at noon?"),
			{ID: 2, Thread: 20, Date: now.Add(-time.Minute).Unix(), FromAddr: "bob@example.org", Snippet: "no subject here"},
			peekMessage(3, now.AddDate(0, 0, -3).Unix(), "Cy", "Report", ""),
		},
	}
	return st
}

// mailContext is a module context whose mail service runs over the
// backend fill makes at the context's clock's now.
func mailContext(t *testing.T, fill func(now time.Time) staticMail) (ModuleContext, *liveMail) {
	t.Helper()
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	svc, backend := liveMailService(t, cfg.Mail, fill(ctx.Clock.Now()))
	ctx.Mail = svc
	return ctx, backend
}

func fixedMail(st staticMail) func(time.Time) staticMail {
	return func(time.Time) staticMail { return st }
}

func sectionNamed(t *testing.T, v *mailView, name string) *widget.AccordionItem {
	t.Helper()
	for _, it := range mailRows(v) {
		if it.Title() == name {
			return it
		}
	}
	t.Fatalf("no section %q among %d", name, len(mailRows(v)))
	return nil
}

func messageRows(it *widget.AccordionItem) []*widget.Item {
	var out []*widget.Item
	for _, w := range treetest.WithClass(it, "mail-message") {
		out = append(out, w.(*widget.Item))
	}
	return out
}

func messageTitles(it *widget.AccordionItem) []string {
	rows := messageRows(it)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Title()
	}
	return out
}

func toggle(ctx ModuleContext, it *widget.AccordionItem) {
	doOnLoopOf(ctx, func() { treetest.WithClass(it, "trigger")[0].(*widget.Button).OnClick() })
}

func pressMail(ctx ModuleContext, row *widget.Item, class string) {
	doOnLoopOf(ctx, func() { treetest.WithClass(row, class)[0].(*widget.Button).OnClick() })
}

func actionsEnabled(ctx ModuleContext, row *widget.Item) bool {
	return onLoopOf(ctx, func() bool {
		return widget.IsEnabled(treetest.WithClass(row, "mail-mark-read")[0]) && widget.IsEnabled(treetest.WithClass(row, "mail-archive")[0])
	})
}

func TestMailAccordionHeadsEachAccountAndPeeksAtItsNewestUnread(t *testing.T) {
	ctx, _ := mailContext(t, peekedMail)
	now := ctx.Clock.Now()
	v := openView(t, ctx, mailDropdown).(*mailView)
	work, home := sectionNamed(t, v, "Work"), sectionNamed(t, v, "Home")
	if len(mailRows(v)) != 2 || mailRows(v)[0] != work {
		t.Fatalf("sections %d, want Work then Home", len(mailRows(v)))
	}
	icon := treetest.First[*widget.Icon](t, work)
	if icon.Name() != ctx.Config.Mail.IconName {
		t.Errorf("the header icon is %q, want the account's %q", icon.Name(), ctx.Config.Mail.IconName)
	}
	if count := treetest.First[*widget.Badge](t, work); count.Text() != "3" {
		t.Errorf("the header count reads %q, want 3", count.Text())
	}
	if work.Open() || home.Open() {
		t.Error("a section starts open")
	}
	rows := messageRows(work)
	if got := messageTitles(work); !slices.Equal(got, []string{"Ada", "bob@example.org", "Cy"}) {
		t.Fatalf("the peek lists %v, want the senders newest first, the address without a name", got)
	}
	if rows[0].Description() != "Lunch" || rows[1].Description() != shelllocale.T("dropdown-mail-no-subject") {
		t.Errorf("subjects %q, %q, want the subject and the no-subject fallback", rows[0].Description(), rows[1].Description())
	}
	if got := itemText(rows[0], "mail-message-snippet"); got != "Shall we meet at noon?" {
		t.Errorf("snippet %q", got)
	}
	if got := treetest.WithClass(rows[2], "mail-message-snippet"); len(got) != 0 {
		t.Error("a message without text shows an empty snippet line")
	}
	clock := shellClock(ctx.Config)
	if got, want := itemText(rows[0], "mail-message-time"), clockText(now, clock, shelllocale.ClockNames()); got != want {
		t.Errorf("today's message reads %q, want the time %q", got, want)
	}
	if got, want := itemText(rows[2], "mail-message-time"), mailTime(now.AddDate(0, 0, -3), now, clock); got != want {
		t.Errorf("an older message reads %q, want %q", got, want)
	}
	if len(messageRows(home)) != 0 {
		t.Error("Home lists messages it has none of")
	}
}

func TestMailPeekIsBounded(t *testing.T) {
	st := workAndHome(9)
	for i := range int64(9) {
		st.newest = map[string][]mailapi.Summary{"work/INBOX": append(st.newest["work/INBOX"], peekMessage(i+1, 100-i, "S"+string(rune('a'+i)), "x", ""))}
	}
	ctx, _ := mailContext(t, fixedMail(st))
	v := openView(t, ctx, mailDropdown).(*mailView)
	if got := messageTitles(sectionNamed(t, v, "Work")); !slices.Equal(got, []string{"Sa", "Sb", "Sc", "Sd", "Se"}) {
		t.Errorf("nine unread peek as %v, want the newest five", got)
	}
}

func TestMailMessageTime(t *testing.T) {
	zone := time.FixedZone("x", 2*3600)
	now := time.Date(2026, 12, 13, 0, 30, 0, 0, zone)
	if got, want := mailTime(now.Add(-10*time.Minute).UTC(), now, clock24h), clockText(time.Date(2026, 12, 13, 0, 20, 0, 0, zone), clock24h, shelllocale.ClockNames()); got != want {
		t.Errorf("a message 10 min ago, today in the clock's zone though yesterday in UTC, reads %q, want %q", got, want)
	}
	if got, want := mailTime(now.Add(-time.Hour), now, clock24h), shelllocale.Desktop().Weekday(now.Add(-time.Hour)); got != want {
		t.Errorf("a message of yesterday reads %q, want its weekday %q", got, want)
	}
	sixDays := now.AddDate(0, 0, -6)
	if got, want := mailTime(sixDays, now, clock24h), shelllocale.Desktop().Weekday(sixDays); got != want {
		t.Errorf("a message of six days ago reads %q, want its weekday %q", got, want)
	}
	week := now.AddDate(0, 0, -7)
	if got, want := mailTime(week, now, clock24h), shelllocale.Desktop().Date(week); got != want {
		t.Errorf("a message of a week ago reads %q, want its date %q: a weekday would read as this week's", got, want)
	}
	future := now.AddDate(0, 0, 2)
	if got, want := mailTime(future, now, clock24h), shelllocale.Desktop().Date(future); got != want {
		t.Errorf("a message dated ahead reads %q, want its date %q", got, want)
	}
}

func TestMailAccordionExpandsAndCollapsesAndKeepsWhatWasLeftOpen(t *testing.T) {
	ctx, _ := mailContext(t, peekedMail)
	v := openView(t, ctx, mailDropdown).(*mailView)
	toggle(ctx, sectionNamed(t, v, "Work"))
	if !sectionNamed(t, v, "Work").Open() || sectionNamed(t, v, "Home").Open() {
		t.Fatal("opening Work did not open it alone")
	}
	toggle(ctx, sectionNamed(t, v, "Home"))
	if !sectionNamed(t, v, "Work").Open() || !sectionNamed(t, v, "Home").Open() {
		t.Error("opening Home closed Work: each account opens on its own")
	}
	toggle(ctx, sectionNamed(t, v, "Home"))
	hideView(ctx, v)
	reopenView(ctx, v)
	if !sectionNamed(t, v, "Work").Open() || sectionNamed(t, v, "Home").Open() {
		t.Error("reopened, the sections are not as they were left")
	}
	toggle(ctx, sectionNamed(t, v, "Work"))
	if sectionNamed(t, v, "Work").Open() {
		t.Error("a second click did not collapse Work")
	}
}

func TestMailAccordionFollowsTheServicesSignals(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	now := ctx.Clock.Now()
	v := openView(t, ctx, mailDropdown).(*mailView)
	home := onLoopOf(ctx, func() *widget.AccordionItem { return sectionNamed(t, v, "Home") })
	homeBody := onLoopOf(ctx, func() widget.Widget { return treetest.WithClass(home, "mail-section-empty")[0] })

	backend.set(func(st *staticMail) {
		st.newest["work/INBOX"] = []mailapi.Summary{peekMessage(9, now.Unix(), "Dee", "Fresh", "")}
	})
	backend.send(mail.CountsChanged{Account: "work", Folder: "Lists", Unread: 40})
	backend.send(mail.CountsChanged{Account: "work", Folder: mailapi.Inbox, Unread: 1})
	waittest.Until(t, func() bool {
		return onLoopOf(ctx, func() bool { return slices.Equal(messageTitles(sectionNamed(t, v, "Work")), []string{"Dee"}) })
	}, "the peek following CountsChanged")
	if got := onLoopOf(ctx, func() string { return treetest.First[*widget.Badge](t, sectionNamed(t, v, "Work")).Text() }); got != "1" {
		t.Errorf("the count reads %q, want the inbox's 1 and not the uncounted folder's", got)
	}
	if onLoopOf(ctx, func() bool {
		return sectionNamed(t, v, "Home") != home || treetest.WithClass(home, "mail-section-empty")[0] != homeBody
	}) {
		t.Error("a change to Work rebuilt Home")
	}
}

func TestMailEmptyAccountSaysItHasNoUnreadMail(t *testing.T) {
	ctx, _ := mailContext(t, peekedMail)
	v := openView(t, ctx, mailDropdown).(*mailView)
	home := sectionNamed(t, v, "Home")
	if got := itemText(home, "mail-section-empty"); got != shelllocale.T("dropdown-mail-no-unread") {
		t.Errorf("an account without unread mail says %q", got)
	}
	if count := treetest.First[*widget.Badge](t, home); count.Text() != "0" || count.Variant() != widget.BadgeSecondary {
		t.Errorf("its count = %q variant %v, want the secondary 0", count.Text(), count.Variant())
	}
	if work := sectionNamed(t, v, "Work"); len(treetest.WithClass(work, "mail-section-empty")) != 0 {
		t.Error("an account with unread mail says it has none")
	}
}

func TestMailPeekThatCannotBeReadSaysSoAndKeepsTheCount(t *testing.T) {
	ctx, _ := mailContext(t, func(now time.Time) staticMail {
		st := peekedMail(now)
		st.peekErr = errors.New("store locked")
		return st
	})
	v := openView(t, ctx, mailDropdown).(*mailView)
	work := sectionNamed(t, v, "Work")
	alert := treetest.First[*widget.Alert](t, work)
	if alert.Title() != shelllocale.T("dropdown-mail-peek-error") || alert.Description() != "store locked" || len(messageRows(work)) != 0 {
		t.Errorf("a failed peek alerts %q over %q with %d rows, want the summary over the error", alert.Title(), alert.Description(), len(messageRows(work)))
	}
	if work.HasClass("failed") || treetest.First[*widget.Badge](t, work).Text() != "3" {
		t.Error("a failed peek marked the account failed or lost its count")
	}
	if len(treetest.WithClass(work, "mail-section-empty")) != 0 {
		t.Error("a failed peek claims there is no unread mail")
	}
}

func TestMailMessageActionsGoThroughTheService(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	toasts := make(chan string, 2)
	ctx.Toast = func(label, _ string) { toasts <- label }
	v := openView(t, ctx, mailDropdown).(*mailView)
	rows := messageRows(sectionNamed(t, v, "Work"))
	reply := make(chan struct{})
	backend.set(func(st *staticMail) { st.actHold = reply })
	pressMail(ctx, rows[0], "mail-mark-read")
	if got := waittest.For(t, backend.acted, "mark read"); got != "read [1]" {
		t.Errorf("mark read asked lys-mail %q, want message 1", got)
	}
	if actionsEnabled(ctx, rows[0]) {
		t.Error("the row's actions are enabled while its mark read runs")
	}
	pressMail(ctx, rows[0], "mail-archive")
	backend.set(func(st *staticMail) { st.actHold = nil })
	reply <- struct{}{}
	waittest.Until(t, func() bool { return actionsEnabled(ctx, rows[0]) }, "the mark read's end")
	pressMail(ctx, rows[1], "mail-archive")
	if got := waittest.For(t, backend.acted, "archive"); got != "archive [2]" {
		t.Errorf("archive asked lys-mail %q, want message 2", got)
	}
	waittest.Until(t, func() bool { return actionsEnabled(ctx, rows[1]) }, "the archive's end")
	select {
	case got := <-toasts:
		t.Errorf("a successful action toasted %q", got)
	default:
	}

	backend.set(func(st *staticMail) { st.actErr = errors.New("dev.stubbe.lys.Mail1.Error.Offline") })
	pressMail(ctx, rows[0], "mail-mark-read")
	waittest.For(t, backend.acted, "the refused mark read")
	if got := waittest.For(t, toasts, "the mark-read failure"); got != shelllocale.T("dropdown-mail-mark-read-failed") {
		t.Errorf("a refused mark read toasted %q", got)
	}
	pressMail(ctx, rows[0], "mail-archive")
	waittest.For(t, backend.acted, "the refused archive")
	if got := waittest.For(t, toasts, "the archive failure"); got != shelllocale.T("dropdown-mail-archive-failed") {
		t.Errorf("a refused archive toasted %q", got)
	}
	waittest.Until(t, func() bool { return actionsEnabled(ctx, rows[0]) }, "the row's actions enabled again after a refusal")
}

func peekNotice(svc *notifications.Service, id int64) uint32 {
	return svc.Receive(notifications.Request{AppName: identity.Name, Summary: "New mail", Hints: map[string]dbus.Variant{fdnotify.RefHint: dbus.MakeVariant(mail.RefOf(id))}})
}

func noticePresent(svc *notifications.Service, id uint32) bool {
	page, err := svc.Page(nil, notificationsipc.MaxPage)
	if err != nil {
		return false
	}
	return slices.ContainsFunc(page, func(n *notifications.Notification) bool { return n.ID == id })
}

func TestMailMessageActionsDismissTheirNotifications(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	svc := newNotifTestService(t)
	ctx.Notifications = svc
	first, second := peekNotice(svc, 1), peekNotice(svc, 2)
	other := peekNotice(svc, 99)
	looked := make(chan struct{}, 1)
	ctx.MailLook = func([]quicklook.Message, int) { looked <- struct{}{} }
	third := peekNotice(svc, 3)
	v := openView(t, ctx, mailDropdown).(*mailView)
	rows := messageRows(sectionNamed(t, v, "Work"))

	pressMail(ctx, rows[0], "mail-mark-read")
	waittest.For(t, backend.acted, "mark read")
	waittest.Until(t, func() bool { return !noticePresent(svc, first) }, "the mark-read notification dismissed")

	pressMail(ctx, rows[1], "mail-archive")
	waittest.For(t, backend.acted, "archive")
	waittest.Until(t, func() bool { return !noticePresent(svc, second) }, "the archive notification dismissed")

	pressMail(ctx, rows[2], "mail-look")
	waittest.For(t, looked, "Quick Look")
	waittest.Until(t, func() bool { return !noticePresent(svc, third) }, "the Quick Look notification dismissed")
	if !noticePresent(svc, other) {
		t.Error("an unrelated notification was dismissed")
	}
}

func TestARefusedMailActionKeepsItsNotification(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	svc := newNotifTestService(t)
	ctx.Notifications = svc
	toasts := make(chan string, 1)
	ctx.Toast = func(label, _ string) { toasts <- label }
	notice := peekNotice(svc, 1)
	backend.set(func(st *staticMail) { st.actErr = errors.New("dev.stubbe.lys.Mail1.Error.Offline") })
	v := openView(t, ctx, mailDropdown).(*mailView)
	pressMail(ctx, messageRows(sectionNamed(t, v, "Work"))[0], "mail-mark-read")
	waittest.For(t, toasts, "the failure")
	if !noticePresent(svc, notice) {
		t.Error("a refused action dismissed its notification")
	}
}

func TestMailMessageOpensInTheClient(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	toasts := make(chan string, 1)
	ctx.Toast = func(label, _ string) { toasts <- label }
	v := openView(t, ctx, mailDropdown).(*mailView)
	row := messageRows(sectionNamed(t, v, "Work"))[2]
	if !widget.Describe(row).Focusable {
		t.Error("a message that opens does not take focus")
	}
	doOnLoopOf(ctx, func() { row.ClickAt(widget.Point{}) })
	if got := waittest.For(t, backend.acted, "the open"); got != `open 3 ""` {
		t.Errorf("clicking the message asked %q, want message 3 opened", got)
	}
	select {
	case got := <-toasts:
		t.Errorf("a message that opened toasted %q", got)
	default:
	}
}

func TestMailMessageOpenClosesDropdownAndDismissesItsNotification(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	svc := newNotifTestService(t)
	ctx.Notifications = svc
	notice := peekNotice(svc, 3)
	v := openView(t, ctx, mailDropdown).(*mailView)
	pop := &fakePopover{}
	doOnLoopOf(ctx, func() { v.attachPopover(pop) })
	doOnLoopOf(ctx, func() { messageRows(sectionNamed(t, v, "Work"))[2].ClickAt(widget.Point{}) })
	if got := waittest.For(t, backend.acted, "the open"); got != `open 3 ""` {
		t.Errorf("clicking the message asked %q", got)
	}
	waittest.Until(t, func() bool { return !noticePresent(svc, notice) }, "the opened message's notification dismissed")
	if pop.dismissed != 1 {
		t.Errorf("opening a message closed the dropdown %d times, want 1", pop.dismissed)
	}
}

func TestMailMessageThatCannotOpenSaysWhy(t *testing.T) {
	cases := map[string]struct {
		err   error
		toast string
	}{
		"gone":           {fmt.Errorf("%w: dev.stubbe.lys.Mail1.Error.NoSuchMessage", mail.ErrMessageGone), "dropdown-mail-message-gone"},
		"not installed":  {fmt.Errorf("%w: org.freedesktop.DBus.Error.ServiceUnknown", mail.ErrNoClient), "dropdown-mail-client-missing"},
		"failed to open": {errors.New("org.freedesktop.DBus.Error.Spawn.ExecFailed"), "dropdown-mail-open-failed"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			ctx, backend := mailContext(t, peekedMail)
			backend.set(func(st *staticMail) { st.openErr = c.err })
			toasts := make(chan string, 1)
			ctx.Toast = func(label, _ string) { toasts <- label }
			v := openView(t, ctx, mailDropdown).(*mailView)
			doOnLoopOf(ctx, func() { messageRows(sectionNamed(t, v, "Work"))[0].ClickAt(widget.Point{}) })
			if got := waittest.For(t, backend.acted, "the open"); got != `open 1 ""` {
				t.Errorf("clicking the message asked %q, want message 1 opened", got)
			}
			if got := waittest.For(t, toasts, "the failure"); got != shelllocale.T(c.toast) {
				t.Errorf("toasted %q, want %q", got, shelllocale.T(c.toast))
			}
		})
	}
}

func TestMailAccordionGoesWithTheServiceAndReturnsWithIt(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	v := openView(t, ctx, mailDropdown).(*mailView)
	backend.send(mail.Stopped{})
	waittest.Until(t, func() bool { return onLoopOf(ctx, func() bool { return v.pages.Visible() == "error" }) }, "the error page")
	if got := onLoopOf(ctx, v.errorText.Text); !strings.Contains(got, "left the session bus") {
		t.Errorf("the error page says %q, want lys-mail gone", got)
	}
	backend.send(mail.Started{})
	waittest.Until(t, func() bool {
		return onLoopOf(ctx, func() bool {
			return v.pages.Visible() == "accounts" && len(messageTitles(sectionNamed(t, v, "Work"))) == 3
		})
	}, "the accordion read again")
}

// mailFrameDropdown is the mail dropdown over peekedMail, opened and
// at rest with its accounts shown, at the owner's scale through the
// GPU path's recording.
func mailFrameDropdown(t *testing.T) *frameDropdown {
	t.Helper()
	treetest.PinFrameClock(t)
	ctx := styledContext(t, config.Defaults())
	svc, _ := liveMailService(t, ctx.Config.Mail, peekedMail(ctx.Clock.Now()))
	ctx.Mail = svc
	f := buildFrameDropdown(t, ctx, treetest.DrawRecorded, treetest.ReportSizes[0].Num, config.DropdownMail, mailDropdown)
	f.openUntil(t, func() {
		waittest.Until(t, func() bool {
			f.frame(t)
			return onLoopOf(ctx, func() bool { return len(mailRows(f.view.(*mailView))) == 2 })
		}, "the mail dropdown showing its accounts")
	})
	f.fit(t)
	return f
}

// TestMailAccordionFramesDoBoundedWork gates the accordion's frames as
// TestDropdownFramesDoBoundedWork gates the bar's dropdowns: opening an
// account's section paints at most the card and allocates within the
// dropdowns' budget a frame, and once its reveal ran out the dropdown
// rests painting nothing. It counts work, never time.
func TestMailAccordionFramesDoBoundedWork(t *testing.T) {
	f := mailFrameDropdown(t)
	if !f.idle {
		t.Fatalf("the mail dropdown never came to rest in %d frames", settleLimit)
	}
	work := onLoopOf(f.ctx, func() *widget.AccordionItem { return sectionNamed(t, f.view.(*mailView), "Work") })
	toggle(f.ctx, work)
	expand := treetest.Scenario{Name: "expand"}
	for still := 0; still < 3 && len(expand.Frames) < settleLimit; {
		fr := f.frame(t)
		if fr.Painted > 0 {
			expand.Frames, still = append(expand.Frames, fr), 0
			continue
		}
		still++
	}
	if len(expand.Frames) < 2 {
		t.Fatalf("the expand drew %d frames, want its reveal animated over several", len(expand.Frames))
	}
	f.fit(t)
	card := onLoopOf(f.ctx, func() render.Rect { return f.d.DeviceRect(f.rev.Bounds()) })
	if got, limit := treetest.Median(expand, func(f treetest.FrameStat) int { return f.Painted }), card.W*card.H; got > limit {
		t.Errorf("a frame of the expand paints %d device px at the median, want at most the card's %d", got, limit)
	}
	if got, limit := treetest.Median(expand, func(f treetest.FrameStat) uint64 { return f.Allocs }), uint64(16); testbuild.AllocBudgetsHold && got > limit {
		t.Errorf("a frame of the expand allocates %d times at the median, budget %d", got, limit)
	}
	if !f.idle {
		t.Errorf("the expanded section never came to rest in %d frames", settleLimit)
	}
	rest := treetest.Scenario{Name: "expanded, at rest"}
	for range 30 {
		rest.Frames = append(rest.Frames, f.frame(t))
	}
	if got := treetest.Max(rest, func(f treetest.FrameStat) int { return f.Painted }); got != 0 {
		t.Errorf("expanded at rest a frame painted %d device px, want none", got)
	}
	if !onLoopOf(f.ctx, work.Open) || len(messageRows(work)) != 3 {
		t.Error("the section did not open onto its messages")
	}
}

func TestMailHeaderSaysWhenAnAccountWaitsForSignIn(t *testing.T) {
	ctx, backend := mailContext(t, func(now time.Time) staticMail {
		st := peekedMail(now)
		st.accounts[0].State = mailapi.StateSignIn
		return st
	})
	v := openView(t, ctx, mailDropdown).(*mailView)
	work := sectionNamed(t, v, "Work")
	if got := itemText(work, "mail-sign-in"); got != shelllocale.T("dropdown-mail-sign-in") || !work.HasClass("sign-in") {
		t.Errorf("the header says %q, want that Work waits for sign-in", got)
	}
	if work.HasClass("failed") || treetest.First[*widget.Badge](t, work).Text() != "3" || len(messageRows(work)) != 3 {
		t.Error("waiting for sign-in marked Work failed or hid its count or its mail")
	}
	if home := sectionNamed(t, v, "Home"); len(treetest.WithClass(home, "mail-sign-in")) != 0 || home.HasClass("sign-in") {
		t.Error("an online account says it waits for sign-in")
	}
	backend.send(mail.AccountChanged{Account: "work", State: mailapi.StateOnline})
	waittest.Until(t, func() bool {
		return onLoopOf(ctx, func() bool { return len(treetest.WithClass(sectionNamed(t, v, "Work"), "mail-sign-in")) == 0 })
	}, "the sign-in note gone once Work is online")
	if got := onLoopOf(ctx, func() string { return treetest.First[*widget.Badge](t, sectionNamed(t, v, "Work")).Text() }); got != "3" {
		t.Errorf("the count reads %q after signing in, want 3", got)
	}
}

func TestMailAccordionFollowsAccountsChanged(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	v := openView(t, ctx, mailDropdown).(*mailView)
	backend.send(mail.AccountsChanged{Accounts: []mailapi.Account{{ID: "home", Name: "Home", State: mailapi.StateOnline}}})
	waittest.Until(t, func() bool { return onLoopOf(ctx, func() bool { return len(mailRows(v)) == 1 }) }, "the removed account gone")
	if got := onLoopOf(ctx, func() string { return mailRows(v)[0].Title() }); got != "Home" {
		t.Errorf("the one section left is %q, want Home", got)
	}
}

func TestMailMessageShowsInQuickLookAmongItsAccountsPeek(t *testing.T) {
	ctx, backend := mailContext(t, peekedMail)
	lookInto(&ctx, backend.acted)
	v := openView(t, ctx, mailDropdown).(*mailView)
	pressMail(ctx, messageRows(sectionNamed(t, v, "Work"))[1], "mail-look")
	if got := waittest.For(t, backend.acted, "the Quick Look"); got != "look [1 2 3] at 1" {
		t.Errorf("Quick Look showed %s, want the peek at its second message", got)
	}
}

func TestWithoutQuickLookAMailMessageOffersNone(t *testing.T) {
	ctx, _ := mailContext(t, peekedMail)
	v := openView(t, ctx, mailDropdown).(*mailView)
	if got := onLoopOf(ctx, func() int { return len(treetest.WithClass(messageRows(sectionNamed(t, v, "Work"))[0], "mail-look")) }); got != 0 {
		t.Errorf("%d Quick Look buttons without Quick Look", got)
	}
}

// messageMenus are the context menus of the rows of section it, in the
// rows' order.
func messageMenus(it *widget.AccordionItem) []*widget.ContextMenu {
	return treetest.All[*widget.ContextMenu](it)
}

// menuHost records the menus a tree opens.
type menuHost struct {
	focusHost
	opened [][]widget.MenuItem
}

func (h *menuHost) OpenMenu(_ widget.Boundser, _ widget.TextFace, items []widget.MenuItem, _ widget.MenuOptions) {
	h.opened = append(h.opened, items)
}

// routedMessage lays the message menu wraps out alone, hosted by host,
// for a Router over it: the real input path.
func routedMessage(menu *widget.ContextMenu, host widget.SurfaceHost) *widget.Router {
	widget.SetSurfaceHost(menu, host)
	size := widget.SizeWithin(menu, widget.Size{W: 400, H: 400})
	menu.Arrange(render.Rect{W: size.W, H: size.H})
	return &widget.Router{Root: menu}
}

func clickCenter(router *widget.Router, w widget.Boundser, button uint32) {
	b := w.Bounds()
	p := widget.Point{X: b.X + b.W/2, Y: b.Y + b.H/2}
	router.Move(p)
	router.Press(button, p, 0, widget.NoInputTime)
	router.Release(button, p, widget.NoInputTime)
}

func entryLabels(items []widget.MenuItem) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = it.Label
	}
	return out
}

// lookInto gives ctx a MailLook that says on looked what it was asked
// to show: "look", the messages' ids and the one at.
func lookInto(ctx *ModuleContext, looked chan<- string) {
	ctx.MailLook = func(messages []quicklook.Message, at int) {
		ids := make([]int64, len(messages))
		for i, m := range messages {
			ids[i] = m.ID
		}
		looked <- fmt.Sprintf("look %v at %d", ids, at)
	}
}

func TestMailMessageActionsClickedRunThemselvesNotTheOpen(t *testing.T) {
	for _, tc := range []struct{ class, want string }{
		{"mail-look", "look [1 2 3] at 1"},
		{"mail-mark-read", "read [2]"},
		{"mail-archive", "archive [2]"},
	} {
		t.Run(tc.class, func(t *testing.T) {
			ctx, backend := mailContext(t, peekedMail)
			lookInto(&ctx, backend.acted)
			v := openView(t, ctx, mailDropdown).(*mailView)
			doOnLoopOf(ctx, func() {
				menu := messageMenus(sectionNamed(t, v, "Work"))[1]
				clickCenter(routedMessage(menu, &menuHost{}), treetest.WithClass(menu, tc.class)[0].(*widget.Button), evdev.BTNLeft)
			})
			if got := waittest.For(t, backend.acted, "the click's action"); got != tc.want {
				t.Errorf("clicking %s did %q, want %q", tc.class, got, tc.want)
			}
		})
	}
}

func TestMailMessageContextMenuOffersTheRowsActions(t *testing.T) {
	open, look, markRead, archive := shelllocale.T("mail-open"), shelllocale.T("mail-notification-look"), shelllocale.T("mail-mark-read"), shelllocale.T("mail-archive")
	for name, tc := range map[string]struct {
		quickLook bool
		want      []string
	}{
		"with Quick Look":    {true, []string{open, look, markRead, archive}},
		"without Quick Look": {false, []string{open, markRead, archive}},
	} {
		t.Run(name, func(t *testing.T) {
			ctx, backend := mailContext(t, peekedMail)
			if tc.quickLook {
				lookInto(&ctx, backend.acted)
			}
			v := openView(t, ctx, mailDropdown).(*mailView)
			host := &menuHost{}
			doOnLoopOf(ctx, func() {
				menu := messageMenus(sectionNamed(t, v, "Work"))[1]
				router := routedMessage(menu, host)
				row := messageRows(sectionNamed(t, v, "Work"))[1]
				clickCenter(router, row, evdev.BTNRight)
				if err := router.SetFocus(row); err != nil {
					t.Fatal(err)
				}
				router.KeyAction(widget.KeyContextMenu, 0)
			})
			if len(host.opened) != 2 {
				t.Fatalf("a right click and the Menu key opened %d menus, want 2", len(host.opened))
			}
			for _, items := range host.opened {
				if got := entryLabels(items); !slices.Equal(got, tc.want) {
					t.Errorf("the menu offers %q, want %q", got, tc.want)
				}
			}
			select {
			case got := <-backend.acted:
				t.Errorf("opening the menu asked %q of the service", got)
			default:
			}
		})
	}
}

func TestMailMessageContextMenuEntriesRunTheRowsActions(t *testing.T) {
	for _, tc := range []struct{ entry, want string }{
		{"mail-open", `open 2 ""`},
		{"mail-notification-look", "look [1 2 3] at 1"},
		{"mail-mark-read", "read [2]"},
		{"mail-archive", "archive [2]"},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			ctx, backend := mailContext(t, peekedMail)
			lookInto(&ctx, backend.acted)
			v := openView(t, ctx, mailDropdown).(*mailView)
			doOnLoopOf(ctx, func() {
				items := messageMenus(sectionNamed(t, v, "Work"))[1].Items()
				i := slices.IndexFunc(items, func(it widget.MenuItem) bool { return it.Label == shelllocale.T(tc.entry) })
				if i < 0 {
					t.Fatalf("no %q among %q", shelllocale.T(tc.entry), entryLabels(items))
				}
				items[i].Run()()
			})
			if got := waittest.For(t, backend.acted, "the entry's action"); got != tc.want {
				t.Errorf("choosing %s did %q, want %q", tc.entry, got, tc.want)
			}
		})
	}
}
