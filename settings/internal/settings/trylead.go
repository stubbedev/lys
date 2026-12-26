package settings

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/lib/fdnotify"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/login/program"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/widgetipc"
	"github.com/stubbedev/lys/ui/widget"
	"github.com/stubbedev/lys/ui/widget/css"
)

const commandTimeout = 5 * time.Second

func checkPAMService(ctx context.Context, service string) error {
	return runCommand(ctx, program.Login, "check-pam", service)
}

func runCommand(ctx context.Context, program string, args ...string) error {
	out, err := exec.CommandContext(ctx, program, args...).CombinedOutput() //nolint:gosec // a lys program with argv the pages build
	if err != nil {
		return fmt.Errorf("%s %s: %w: %s", program, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

const testNotificationIcon = symbolic.Bell

func sendNotification(summary, body string) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return fmt.Errorf("connect to the session bus: %w", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	_, err = fdnotify.Notify(ctx, conn, fdnotify.Message{AppName: notificationSender(), AppIcon: testNotificationIcon, Summary: summary, Body: body})
	return err
}

// toastPresetCommand is the command that shows a toast preset, by its ID.
const toastPresetCommand = "lysctl widget toast --preset "

func showToastOver(dial func() (*dbus.Conn, error), toast widgetipc.Toast) error {
	return askShell(dial, func(ctx context.Context, conn *dbus.Conn) error {
		return widgetipc.NewClient(conn).ShowToast(ctx, toast)
	})
}

type tryButton struct {
	onBox
	button  *widget.Button
	outcome *inlineState
}

func newTryButton(k *kit, labelKey string, try func() error) *tryButton {
	t := locale.T()
	b := &tryButton{outcome: k.inlineState()}
	b.root = rootBox{gapBox(widget.Row), owned{b}}
	run := func() {
		async(k, try, func(err error) { b.outcome.Result(t.Get("settings-try-failed"), err) })
	}
	b.button, _ = k.contentButton(roleSecondary, symbolic.Play, t.Get(labelKey), run)
	b.root.AppendAligned(b.button, false, widget.AlignCenter)
	b.root.Append(b.outcome.widget(), true)
	return b
}

func tryLead(labelKey string, try func(k *kit) error) func(k *kit) widget.Widget {
	return func(k *kit) widget.Widget {
		return newSection(k, "settings-section-try", newInsetRow(newTryButton(k, labelKey, func() error { return try(k) }).widget()).widget())
	}
}

type presetTry struct {
	onBox
	id      slot[string]
	command *widget.Label
}

func newPresetTry(k *kit, id slot[string]) *presetTry {
	p := &presetTry{id: id, command: k.label("", css.Caption, css.DimLabel, css.Monospace)}
	p.root = rootBox{gapBox(widget.Column), owned{p}}
	p.command.SetWrap(true)
	p.root.Append(newTryButton(k, "settings-show-toast", func() error { return k.showToast(widgetipc.Toast{Preset: p.id.shown()}) }).widget(), false)
	p.root.Append(p.command, false)
	p.refresh()
	return p
}

func (p *presetTry) refresh() {
	p.command.SetText(toastPresetCommand + p.id.shown())
}

// notificationSender is the app name lys-settings' notifications carry.
func notificationSender() string { return locale.T().Get("settings-title") }

func testNotification(k *kit) error {
	c := testNotificationContent()
	return k.notify(c.Summary, c.Body)
}

func showOsd(k *kit) error { return k.showToast(osdSampleToast()) }
