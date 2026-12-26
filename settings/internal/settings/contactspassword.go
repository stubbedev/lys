package settings

import (
	"context"
	"fmt"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/settings/internal/locale"
	"github.com/stubbedev/lys/shell/service/contacts"
	"github.com/stubbedev/lys/ui/widget"
)

const (
	carddavURLPath      = "launcher.search.contacts.carddav-url"
	carddavUsernamePath = "launcher.search.contacts.carddav-username"
	carddavPasswordKey  = "settings-launcher-contacts-carddav-password"
)

// carddavPasswordRow keeps the CardDAV password in the Secret Service,
// where lys-shell reads it, under the address book and user name in
// force: shown while there is an address book, open while there is a
// user name.
func carddavPasswordRow() rowSpec {
	return field(carddavUsernamePath, withKey(carddavPasswordKey), shownWhen(carddavURLPath, valueNot("")), enabledWhile(carddavUsernamePath, valueNot("")), func(r *rowSpec) {
		r.action = true
		r.editor = func(k *kit, _ valuePlace, _ config.FieldMeta) control { return newCarddavPassword(k) }
	})
}

type carddavPassword struct {
	onBox
	k        *kit
	password *widget.Entry
	button   *widget.Button
	outcome  *inlineState
}

func newCarddavPassword(k *kit) *carddavPassword {
	c := &carddavPassword{k: k, password: k.passwordEntry(carddavPasswordKey), outcome: k.inlineState()}
	c.root = rootBox{gapBox(widget.Row), owned{c}}
	c.button = k.primaryButton(locale.T().Get(carddavPasswordKey+"-button"), c.save)
	c.root.AppendAligned(c.password, true, widget.AlignCenter)
	c.root.AppendAligned(c.button, false, widget.AlignCenter)
	c.root.Append(c.outcome.widget(), true)
	return c
}

func (c *carddavPassword) refresh() {}

func (c *carddavPassword) save() {
	t := locale.T()
	password := []byte(c.password.Text())
	if len(password) == 0 {
		c.outcome.Error(t.Get(carddavPasswordKey+"-empty"), nil, nil)
		return
	}
	url := slotAt[string](c.k.store, carddavURLPath).shown()
	username := slotAt[string](c.k.store, carddavUsernamePath).shown()
	c.button.SetEnabled(false)
	async(c.k, func() error {
		defer clear(password)
		return c.k.storeCarddavPassword(url, username, password)
	}, func(err error) {
		c.button.SetEnabled(true)
		if err != nil {
			c.outcome.Error(t.Get(carddavPasswordKey+"-failed"), err, nil)
			return
		}
		c.password.SetText("")
		c.outcome.Empty("", t.Get(carddavPasswordKey+"-done"))
	})
}

// storeCarddavPassword keeps password for username at the address book
// url, replacing the one kept before.
func (k *kit) storeCarddavPassword(url, username string, password []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), dbusx.AnswerTimeout)
	defer cancel()
	c, release, err := k.keyring(ctx)
	if err != nil {
		return err
	}
	defer release()
	if err := c.Store(ctx, fmt.Sprintf("lys-shell CardDAV %s %s", username, url), contacts.Attributes(url, username), password); err != nil {
		return fmt.Errorf("address book %s: store the password of %s: %w", url, username, err)
	}
	return nil
}
