package settings

import (
	"context"
	"strings"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/client"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	genericSchema = "org.freedesktop.Secret.Generic"
	usernameAttr  = "username"
	serviceAttr   = "service"
	itemNoName    = formProblem("settings-passwords-add-no-name")
	itemNoSecret  = formProblem("settings-passwords-add-no-secret")
)

// formProblem is the message key of what a new item lacks, "" for
// nothing.
type formProblem string

func (p formProblem) text() string { return locale.T().Get(string(p)) }

type newKeyringItem struct {
	label  string
	attrs  map[string]string
	secret []byte
}

func parseNewItem(label, username, service string, secret []byte) (newKeyringItem, formProblem) {
	label = strings.TrimSpace(label)
	if label == "" {
		return newKeyringItem{}, itemNoName
	}
	if len(secret) == 0 {
		return newKeyringItem{}, itemNoSecret
	}
	attrs := map[string]string{client.SchemaAttribute: genericSchema}
	for key, value := range map[string]string{usernameAttr: username, serviceAttr: service} {
		if value = strings.TrimSpace(value); value != "" {
			attrs[key] = value
		}
	}
	return newKeyringItem{label: label, attrs: attrs, secret: secret}, ""
}

type keyringItemForm struct {
	onBox
	label, username, service, secret *widget.Entry
	messages                         *inlineState
	busy                             bool
}

func (p *passwordsPanel) newItemForm() *keyringItemForm {
	t := locale.T()
	f := &keyringItemForm{}
	f.root = rootBox{gapBox(widget.Column), owned{f}}
	rows := widget.NewItemGroup()
	text := func(key string) *widget.Entry {
		e := p.k.entry()
		e.SetAccessibleName(t.Get(key))
		rows.Append(p.k.row(t.Get(key), "").withControl(e))
		return e
	}
	f.label = text("settings-passwords-label")
	f.username = text("settings-passwords-add-username")
	f.service = text("settings-passwords-add-service")
	f.secret = p.k.passwordEntry("settings-passwords-secret")
	rows.Append(p.k.row(t.Get("settings-passwords-secret"), "").withControl(f.secret).withTrailing(p.k.revealButton(f.secret)))
	f.root.Append(rows, false)
	f.messages = p.k.inlineState()
	f.root.Append(f.messages.widget(), false)
	return f
}

func (f *keyringItemForm) clear() {
	for _, e := range []*widget.Entry{f.label, f.username, f.service, f.secret} {
		e.SetText("")
	}
}

func (p *passwordsPanel) openAddItem() {
	c, ok := p.current()
	if !ok {
		return
	}
	t := locale.T()
	f := p.newItemForm()
	_, err := p.k.openDialog("add a keyring item", dialogSpec{
		title:    t.Get("settings-passwords-add-title", i18n.Str("collection", collectionTitle(c))),
		width:    passwordDialogWidth,
		content:  f.widget(),
		focus:    f.label,
		apply:    t.Get("settings-passwords-add-confirm"),
		submit:   func(closeDialog func()) { p.addItem(f, c.Path, closeDialog) },
		onClosed: f.clear,
	})
	if err != nil {
		p.fail(err)
	}
}

func (p *passwordsPanel) addItem(f *keyringItemForm, coll dbus.ObjectPath, done func()) {
	if f.busy || p.c == nil {
		return
	}
	item, problem := parseNewItem(f.label.Text(), f.username.Text(), f.service.Text(), []byte(f.secret.Text()))
	if problem != "" {
		f.messages.Error(problem.text(), nil, nil)
		return
	}
	f.busy = true
	c := p.c
	async(p.k, func() error {
		defer clear(item.secret)
		ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
		defer cancel()
		return c.AddItem(ctx, coll, client.NewItem{Label: item.label, Attributes: item.attrs, Value: item.secret})
	}, func(err error) {
		f.busy = false
		if err != nil {
			f.messages.Error(locale.T().Get("settings-passwords-add-failed"), err, nil)
			return
		}
		f.messages.Clear()
		f.clear()
		p.reload()
		done()
	})
}
