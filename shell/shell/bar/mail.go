package bar

import (
	"context"
	"errors"
	"log"
	"path/filepath"
	"strconv"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/identity"
	"github.com/stubbedev/lys/desktop/jinja"
	"github.com/stubbedev/lys/desktop/shell/barview"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mail/shelf"
	"github.com/stubbedev/lys/ui/app"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/internal/desktopnotify"
	"github.com/stubbedev/lys/shell/service/launcher/search"
	"github.com/stubbedev/lys/shell/service/mail"
	"github.com/stubbedev/lys/shell/shell/notifyui"
)

func startMail(ctx *ModuleContext, conn *dbus.Conn) func() {
	if conn == nil {
		return func() {}
	}
	bus := mail.NewBus(conn)
	svc := mail.New(ctx.Config.Mail, bus, mail.DesktopNotifier{Sender: desktopnotify.NewSender(conn)})
	ctx.Mail = svc
	runCtx, cancel := context.WithCancel(context.Background())
	go svc.Run(runCtx)
	box, err := openMailbox(bus)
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

// mailbox is lys-mail and lys-mail-client with a shelf of the shell's
// own, where the messages and attachments it shows are kept as files.
type mailbox struct {
	bus     mail.Bus
	shelf   *shelf.Shelf
	shelver mail.Shelver
}

// mailShelfDir is the shelf's parent under the shell's runtime directory.
const mailShelfDir = "mail"

func openMailbox(bus mail.Bus) (*mailbox, error) {
	dir, ok := xdg.OS.RuntimeDir(identity.Name)
	if !ok {
		return nil, errors.New("XDG_RUNTIME_DIR is not an absolute path")
	}
	s, err := shelf.Open(filepath.Join(dir, mailShelfDir))
	if err != nil {
		return nil, err
	}
	return &mailbox{bus: bus, shelf: s, shelver: mail.NewShelver(bus, s)}, nil
}

func (m *mailbox) close() error { return m.shelf.Close() }

// mailToastLife is how long a mail toast with Undo stays.
const mailToastLife = 5 * time.Second

// launcherMail is the launcher's mail over m, raised and toasted
// through ctx's application.
func (m *mailbox) launcherMail(ctx ModuleContext) *search.Mail {
	return &search.Mail{
		Store: m.bus, Client: m.bus, Shelf: m.shelver, Zone: time.Local, Settle: search.MailSettle, After: search.Wait,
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
