package bar

import (
	"context"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/mailapi"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/desktopnotify"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/service/notifications"
	"github.com/stubbedev/lys/shell/shell/notifyui"
	"github.com/stubbedev/lys/shell/shell/quicklook"
)

func startMail(ctx *ModuleContext, conn *dbus.Conn) func() {
	if conn == nil {
		return func() {}
	}
	bus := mail.NewBus(conn)
	var svc *mail.Service
	var names mail.Contacts
	if ctx.Contacts != nil {
		names = ctx.Contacts
	}
	svc = mail.New(ctx.Config.Mail, bus, mailNotifier(ctx.Notifications, desktopnotify.NewSender(conn), func(ref, key, token string) { svc.Pressed(ref, key, token) }), names)
	ctx.Mail = svc
	runCtx, cancel := context.WithCancel(context.Background())
	go svc.Run(runCtx)
	box, err := openMailbox(bus, conn)
	if err != nil {
		log.Printf("mail: %v: the launcher and Quick Look show no messages", err)
		return cancel
	}
	ctx.Mailbox = box
	return func() {
		cancel()
		if err := box.close(); err != nil {
			log.Printf("mail: %v", err)
		}
	}
}

// mailNotifier posts mail notifications through sender, their presses
// reaching pressed: from notifs, lys-shell's own notification daemon,
// however late; without it, from the waiter another daemon needs.
func mailNotifier(notifs *notifications.Service, sender *desktopnotify.Sender, pressed notifications.RefAnswer) mail.Notifier {
	posting := mail.DesktopNotifier{Sender: sender}
	if notifs == nil {
		return mail.WaitingNotifier{DesktopNotifier: posting, Pressed: pressed}
	}
	notifs.AnswerRefsWith(pressed)
	return posting
}

// mailbox is lys-mail and lys-mail-client with a shelf of the shell's
// own, where the messages and attachments it shows are kept as files.
type mailbox struct {
	bus     mail.Bus
	app     mailapi.App
	shelf   *shelf.Shelf
	shelver mail.Shelver
}

// mailShelfDir is the shelf's parent under the shell's runtime directory.
const mailShelfDir = "mail"

func openMailbox(bus mail.Bus, conn *dbus.Conn) (*mailbox, error) {
	dir, ok := xdg.OS.RuntimeDir(identity.Name)
	if !ok {
		return nil, errors.New("XDG_RUNTIME_DIR is not an absolute path")
	}
	s, err := shelf.Open(filepath.Join(dir, mailShelfDir))
	if err != nil {
		return nil, err
	}
	return &mailbox{bus: bus, app: mailapi.NewApp(conn), shelf: s, shelver: mail.NewShelver(bus, s)}, nil
}

// launcherMailClient is the launcher's view of lys-mail-client over bus
// and app: files keep their compose, and text goes as a body.
type launcherMailClient struct {
	bus mail.Bus
	app mailapi.App
}

func (c launcherMailClient) Open(ctx context.Context, id int64, token string) error {
	return c.bus.Open(ctx, id, token)
}

func (c launcherMailClient) Answer(ctx context.Context, how mailapi.Answer, id int64, token string) error {
	return c.bus.Answer(ctx, how, id, token)
}

func (c launcherMailClient) Compose(ctx context.Context, to, paths []string, token string) error {
	return c.bus.Compose(ctx, to, paths, token)
}

func (c launcherMailClient) ComposeText(ctx context.Context, to []string, body, token string) error {
	if err := c.app.ComposeWithBody(ctx, to, body, nil, token); err != nil {
		if dbusx.Unowned(err) {
			return fmt.Errorf("%w: %w", mail.ErrNoClient, err)
		}
		return err
	}
	return nil
}

func (m *mailbox) close() error { return m.shelf.Close() }

// mailToastLife is how long a mail toast with Undo stays.
const mailToastLife = 5 * time.Second

// launcherMail is the launcher's mail over m, raised and toasted
// through ctx's application.
func (m *mailbox) launcherMail(ctx ModuleContext) *search.Mail {
	return &search.Mail{
		Store: m.bus, Client: launcherMailClient{bus: m.bus, app: m.app}, Shelf: m.shelver, Zone: time.Local, Settle: search.MailSettle, After: search.Wait,
		Raise: func(call func(context.Context, string) error) {
			notifyui.WithActivationToken(notifyui.Minter(ctx.App), func(token string) {
				ctx.Go(func() {
					if err := call(ctx.Life(), token); err != nil {
						ctx.Invoke(func() { toastFailure(ctx.Toast, "mail", search.MailFailure(err), err) })
					}
				})
			})
		},
		Toast: func(text string, undo func()) {
			ctx.Invoke(func() { mailToast(ctx.App, text, undo) })
		},
	}
}

func mailToast(a *app.Application, text string, undo func()) {
	if a == nil {
		return
	}
	t, err := a.ShowToast(text, mailToastLife, &app.ToastConfig{CloseOnPress: true})
	if err != nil {
		log.Printf("mail: toast %q: %v", text, err)
		return
	}
	if undo != nil {
		t.SetAction(i18n.T("launcher-mail-undo"), undo)
	}
}

// mailLabel: {{ count }} replaced, not a template.
func mailLabel(format string, count uint32) string {
	return jinja.ReplaceVars(format, mailVars(count))
}

func mailVars(count uint32) map[string]string {
	return mailCountVars(strconv.FormatUint(uint64(count), 10))
}

func mailCountVars(count string) map[string]string {
	return map[string]string{"count": count}
}

const (
	mailUnknownCount = "--"
	mailFailedClass  = "mail-failed"
)

func mailStateLabel(format string, st mail.State) string {
	if st.Err != nil {
		return jinja.ReplaceVars(format, mailCountVars(mailUnknownCount))
	}
	return mailLabel(format, st.Total)
}

// mailModule is the module: the shared service's unread total on a bar
// button, the module root hidden at zero under hide-when-zero. A count
// that could not be read shows as unknown, marks the module mail-failed
// and keeps it shown.
type mailModule struct {
	ctx    ModuleContext
	btn    *barButton
	icon   *widget.Icon
	chrome moduleChrome
	state  mail.State
	stop   func()
}

var errMailNoService = errors.New("mail: requires the shared mail service, which needs the session bus")

func newMail(ctx ModuleContext) (Module, error) {
	if ctx.Mail == nil {
		return nil, errMailNoService
	}
	m := &mailModule{ctx: ctx}
	m.icon = barview.Icon(ctx.Config.Mail.Icon())
	m.btn = newBarButton(ctx, m.icon, "")
	m.apply(ctx.Mail.State())
	ticks, unsubscribe := ctx.Mail.Subscribe()
	done := make(chan struct{})
	m.stop = func() {
		unsubscribe()
		close(done)
	}
	go func() {
		for {
			select {
			case <-done:
				return
			case <-ticks:
			}
			st := ctx.Mail.State()
			m.ctx.Invoke(func() { m.apply(st) })
		}
	}()
	return m, nil
}

func (m *mailModule) apply(st mail.State) {
	m.state = st
	m.btn.SetLabel(mailStateLabel(m.ctx.Config.Mail.Format, st))
	detail := ""
	if st.Err != nil {
		detail = i18n.T("dropdown-mail-error-title")
	}
	m.btn.SetDescription(detail)
	m.showChrome()
}

// showChrome hides the module root at zero under hide-when-zero, never
// while a count failed.
func (m *mailModule) showChrome() {
	if m.chrome == nil {
		return
	}
	failed := m.state.Err != nil
	setClass(m.chrome, mailFailedClass, failed)
	m.chrome.SetVisible(failed || m.state.Total > 0 || !m.ctx.Config.Mail.HideWhenZero)
}

func (m *mailModule) setChrome(c moduleChrome) {
	m.chrome = c
	m.showChrome()
}

func (m *mailModule) Root() widget.Widget { return m.btn }

func (m *mailModule) button() *barButton { return m.btn }

// Stop unsubscribes from the service.
func (m *mailModule) Stop() {
	if m.stop != nil {
		m.stop()
		m.stop = nil
	}
}

// quicklookMessages are the messages list sums up, as Quick Look shows
// them.
func quicklookMessages(list []mailapi.Summary) []quicklook.Message {
	out := make([]quicklook.Message, len(list))
	for i, s := range list {
		out[i] = quicklook.MessageOf(s)
	}
	return out
}

// quickLookMail is what Quick Look shows lys-mail's messages and acts
// on them through: m's bus and shelf, reachable while svc reads
// lys-mail, activation tokens minted from a's presses, a's
// toasts with Undo, the mail module's quick-look-marks-read, and saves'
// file chooser for an attachment; the zero MailDeps without m or svc.
func quickLookMail(a *app.Application, m *mailbox, svc *mail.Service, cfg func() *config.Config, saves *saveDialog) quicklook.MailDeps {
	if m == nil || svc == nil {
		return quicklook.MailDeps{}
	}
	return quicklook.MailDeps{
		Box:       mail.NewMailbox(m.bus, m.shelver, svc),
		Token:     func(then func(string)) { notifyui.WithActivationToken(notifyui.Minter(a), then) },
		Toast:     func(text string, undo func()) { mailToast(a, text, undo) },
		MarksRead: func() bool { return cfg().Mail.QuickLookMarksRead },
		SaveAs:    saves.saveAs(a),
	}
}
