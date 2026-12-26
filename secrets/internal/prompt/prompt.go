// Package prompt asks the user for lys-secrets' passwords through the
// shell's dialog host (dev.stubbe.lys.PortalDialogs1), so the prompts
// look like every other lys dialog and lys-secrets draws no UI itself.
package prompt

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/portaldialogs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/internal/attempt"
	"github.com/stubbedev/lys/secrets/internal/keyring"
	"github.com/stubbedev/lys/secrets/internal/locale"
	"github.com/stubbedev/lys/secrets/internal/pinentry"
	"github.com/stubbedev/lys/secrets/internal/service"
	"github.com/stubbedev/lys/secrets/internal/sshagent"
)

// Dialogs is a service.Prompter, an sshagent.Prompter and a pinentry.UI over
// the shell's dialogs.
type Dialogs struct {
	conn    *dbus.Conn
	client  *portaldialogs.Client
	handles *portaldialogs.Handles
	logf    func(format string, args ...any)
}

// promptHandles is where the prompts' handles are named.
const promptHandles = "/dev/stubbe/lys/secrets/prompt"

const dismissTimeout = 5 * time.Second

// New prompts through the dialog host on conn.
func New(conn *dbus.Conn, logf func(format string, args ...any)) *Dialogs {
	return &Dialogs{conn: conn, client: portaldialogs.NewClient(conn), handles: portaldialogs.NewHandles(conn, promptHandles), logf: logf}
}

// caller is a new prompt's caller, taken down with ctx.
func (d *Dialogs) caller(ctx context.Context) (portaldialogs.Caller, func()) {
	caller := portaldialogs.Caller{Handle: d.handles.Next()}
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			d.dismiss(context.WithoutCancel(ctx), caller.Handle)
		case <-done:
		}
	}()
	return caller, func() { close(done) }
}

// dismiss takes the dialog at handle down; one whose host is gone went with it.
func (d *Dialogs) dismiss(ctx context.Context, handle string) {
	ctx, cancel := context.WithTimeout(ctx, dismissTimeout)
	defer cancel()
	if err := d.client.Dismiss(ctx, handle); err != nil && !dbusx.Gone(err) {
		d.logf("prompt: a dialog nobody waits for stays up: %v", err)
	}
}

func (d *Dialogs) ask(ctx context.Context, r portaldialogs.PasswordRequest) ([]byte, bool, error) {
	password, _, ok, err := d.askChoosing(ctx, r)
	return password, ok, err
}

// askChoosing asks for a password and the request's choices.
func (d *Dialogs) askChoosing(ctx context.Context, r portaldialogs.PasswordRequest) ([]byte, []portaldialogs.Selection, bool, error) {
	caller, done := d.caller(ctx)
	defer done()
	ok, password, picked, err := d.client.Password(ctx, caller, r)
	if err != nil {
		return nil, nil, false, fmt.Errorf("ask through %s: %w", portaldialogs.Interface, err)
	}
	if !ok {
		return nil, nil, false, nil
	}
	return []byte(password), picked, true, nil
}

// rememberID is rememberChoice's.
const rememberID = "remember"

// rememberChoice is the checkbox that keeps a passphrase in the login
// collection.
func rememberChoice() portaldialogs.Choice {
	return portaldialogs.Choice{ID: rememberID, Label: locale.T().Get("secrets-remember"), Options: []portaldialogs.Option{}, Initial: "true"}
}

// remembered reports whether the user left rememberChoice ticked.
func remembered(picked []portaldialogs.Selection) bool {
	return slices.Contains(picked, portaldialogs.Selection{ID: rememberID, Value: "true"})
}

// KeyPassphrase asks for an SSH key's passphrase, and whether to remember it.
func (d *Dialogs) KeyPassphrase(ctx context.Context, k sshagent.Key, try attempt.Attempt) ([]byte, bool, bool, error) {
	tr := locale.T()
	passphrase, picked, ok, err := d.askChoosing(ctx, portaldialogs.PasswordRequest{
		Title:       tr.Get("secrets-ssh-unlock-title"),
		Body:        tr.Get("secrets-ssh-unlock-body", i18n.Str("key", cmp.Or(k.Comment, k.Path)), i18n.Str("fingerprint", k.Fingerprint)),
		Retry:       try == attempt.Retry,
		AcceptLabel: tr.Get("secrets-ssh-unlock"),
		Choices:     []portaldialogs.Choice{rememberChoice()},
	})
	return passphrase, remembered(picked), ok, err
}

// ConfirmUse asks whether an SSH key added with ssh-add -c may sign.
func (d *Dialogs) ConfirmUse(ctx context.Context, k sshagent.Key) (bool, error) {
	caller, done := d.caller(ctx)
	defer done()
	tr := locale.T()
	granted, _, err := d.client.Access(ctx, caller, portaldialogs.AccessRequest{
		Title:      tr.Get("secrets-ssh-use-title"),
		Subtitle:   tr.Get("secrets-ssh-use-asks", i18n.Str("key", cmp.Or(k.Comment, k.Fingerprint))),
		Body:       tr.Get("secrets-ssh-fingerprint", i18n.Str("fingerprint", k.Fingerprint)),
		GrantLabel: tr.Get("secrets-allow"),
		DenyLabel:  tr.Get("secrets-deny"),
		Icon:       "dialog-password",
	})
	if err != nil {
		return false, fmt.Errorf("ask through %s: %w", portaldialogs.Interface, err)
	}
	return granted, nil
}

// Password asks for an existing collection's password.
func (d *Dialogs) Password(ctx context.Context, collection string, try attempt.Attempt) ([]byte, bool, error) {
	return d.ask(ctx, portaldialogs.PasswordRequest{
		Title: locale.T().Get("secrets-keyring-unlock-title"),
		Body:  locale.T().Get("secrets-keyring-unlock-body", i18n.Str("keyring", collection)),
		Retry: try == attempt.Retry,
	})
}

// NewPassword asks for a new collection's password, twice.
func (d *Dialogs) NewPassword(ctx context.Context, collection string) ([]byte, bool, error) {
	return d.ask(ctx, portaldialogs.PasswordRequest{
		Title:   locale.T().Get("secrets-keyring-new-title"),
		Body:    locale.T().Get("secrets-keyring-new-body", i18n.Str("keyring", collection)),
		Confirm: true,
	})
}

// MasterPassword asks for the Bitwarden vault's master password.
func (d *Dialogs) MasterPassword(ctx context.Context, try attempt.Attempt) ([]byte, bool, error) {
	return d.ask(ctx, portaldialogs.PasswordRequest{
		Title: locale.T().Get("secrets-vault-unlock-title"),
		Body:  locale.T().Get("secrets-vault-unlock-body"),
		Retry: try == attempt.Retry,
	})
}

// PreviousLoginPassword asks for the login password from before it changed.
func (d *Dialogs) PreviousLoginPassword(ctx context.Context, try attempt.Attempt) ([]byte, bool, error) {
	tr := locale.T()
	return d.ask(ctx, portaldialogs.PasswordRequest{
		Title:       tr.Get("secrets-login-changed-title"),
		Body:        tr.Get("secrets-login-changed-body"),
		Retry:       try == attempt.Retry,
		AcceptLabel: tr.Get("secrets-login-changed-update"),
		CancelLabel: tr.Get("secrets-login-changed-keep"),
	})
}

// alwaysChoice is ConfirmRead's choice to make the program an owner.
const alwaysChoice = "always"

// ConfirmRead asks whether a program may read an item it does not own.
func (d *Dialogs) ConfirmRead(ctx context.Context, r service.ReadRequest) (service.Access, error) {
	caller, done := d.caller(ctx)
	defer done()
	tr := locale.T()
	who, details := tr.Get("secrets-read-unknown-program"), tr.Get("secrets-read-process", i18n.Str("pid", strconv.FormatUint(uint64(r.PID), 10)))
	var choices []portaldialogs.Choice
	if r.Program != "" {
		who = programName(r.Program)
		details = tr.Get("secrets-read-program", i18n.Str("path", string(r.Program)))
		choices = []portaldialogs.Choice{{ID: alwaysChoice, Label: tr.Get("secrets-read-always", i18n.Str("program", who)), Options: []portaldialogs.Option{}}}
	}
	stored := make([]string, len(r.Owners))
	for i, o := range r.Owners {
		stored[i] = string(o)
	}
	granted, picked, err := d.client.Access(ctx, caller, portaldialogs.AccessRequest{
		Title:      tr.Get("secrets-read-title"),
		Subtitle:   tr.Get("secrets-read-asks", i18n.Str("program", who), i18n.Str("item", r.Item), i18n.Str("keyring", r.Collection)),
		Body:       details + "\n" + tr.Get("secrets-read-owners", i18n.Str("owners", strings.Join(stored, ", "))),
		GrantLabel: tr.Get("secrets-allow"),
		DenyLabel:  tr.Get("secrets-deny"),
		Icon:       "dialog-password",
		Choices:    choices,
	})
	if err != nil {
		return service.Denied, fmt.Errorf("ask through %s: %w", portaldialogs.Interface, err)
	}
	if !granted {
		return service.Denied, nil
	}
	if slices.Contains(picked, portaldialogs.Selection{ID: alwaysChoice, Value: "true"}) {
		return service.AllowedAlways, nil
	}
	return service.AllowedOnce, nil
}

// programName is how the dialog names a program: a Flatpak app by its id,
// anything else by its executable's name.
func programName(p keyring.Owner) string {
	if app, ok := strings.CutPrefix(string(p), "flatpak:"); ok {
		return app
	}
	return filepath.Base(string(p))
}

// hostTimeout bounds asking the bus whether a dialog host is there.
const hostTimeout = time.Second

// present is pinentry.ErrNoDialogHost unless the shell is running.
// It asks the bus who owns the name rather than calling it, which could wait
// on a host D-Bus would try to start.
func (d *Dialogs) present(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, hostTimeout)
	defer cancel()
	has, err := dbusx.HasOwner(ctx, d.conn, portaldialogs.Address.Name)
	if err != nil {
		return fmt.Errorf("%w: %w", pinentry.ErrNoDialogHost, err)
	}
	if !has {
		return pinentry.ErrNoDialogHost
	}
	return nil
}

// orNoHost is err, and pinentry.ErrNoDialogHost with it when the running
// shell serves no dialogs.
func orNoHost(err error) error {
	if errors.Is(err, dbusx.ErrUnavailable) {
		return fmt.Errorf("%w: %w", pinentry.ErrNoDialogHost, err)
	}
	return err
}

// GetPin asks for a GnuPG passphrase as gpg-agent set the dialog up.
func (d *Dialogs) GetPin(ctx context.Context, r pinentry.Request) ([]byte, bool, bool, error) {
	if err := d.present(ctx); err != nil {
		return nil, false, false, err
	}
	req := portaldialogs.PasswordRequest{
		Title:       cmp.Or(r.Title, locale.T().Get("secrets-gpg-title")),
		Body:        strings.Join(nonEmpty(r.Error, r.Description), "\n\n"),
		Confirm:     r.Repeat,
		Retry:       r.Error != "",
		AcceptLabel: mnemonicFree(r.OK),
		CancelLabel: mnemonicFree(r.Cancel),
	}
	if r.Remember {
		req.Choices = []portaldialogs.Choice{rememberChoice()}
	}
	pin, picked, ok, err := d.askChoosing(ctx, req)
	return pin, remembered(picked), ok, orNoHost(err)
}

// Confirm asks gpg-agent's question.
func (d *Dialogs) Confirm(ctx context.Context, r pinentry.Request) (bool, error) {
	return d.gpgAccess(ctx, r, cmp.Or(mnemonicFree(r.Cancel), locale.T().Get("secrets-cancel")))
}

// Message tells gpg-agent's message; whichever button closes it is the
// same answer.
func (d *Dialogs) Message(ctx context.Context, r pinentry.Request) error {
	_, err := d.gpgAccess(ctx, r, locale.T().Get("secrets-close"))
	return err
}

func (d *Dialogs) gpgAccess(ctx context.Context, r pinentry.Request, deny string) (bool, error) {
	if err := d.present(ctx); err != nil {
		return false, err
	}
	caller, done := d.caller(ctx)
	defer done()
	granted, _, err := d.client.Access(ctx, caller, portaldialogs.AccessRequest{
		Title:      cmp.Or(r.Title, "GnuPG"),
		Body:       strings.Join(nonEmpty(r.Error, r.Description), "\n\n"),
		GrantLabel: cmp.Or(mnemonicFree(r.OK), locale.T().Get("secrets-ok")),
		DenyLabel:  deny,
		Icon:       "dialog-password",
	})
	if err != nil {
		return false, orNoHost(fmt.Errorf("ask through %s: %w", portaldialogs.Interface, err))
	}
	return granted, nil
}

func nonEmpty(parts ...string) []string {
	out := parts[:0:0]
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// mnemonicFree drops GnuPG's mnemonic underscores from a label: "_OK" is
// "OK", and "__" an underscore.
func mnemonicFree(label string) string {
	var b strings.Builder
	for i := 0; i < len(label); i++ {
		if label[i] == '_' {
			if i+1 < len(label) && label[i+1] == '_' {
				b.WriteByte('_')
				i++
			}
			continue
		}
		b.WriteByte(label[i])
	}
	return b.String()
}
