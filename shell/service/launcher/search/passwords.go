package search

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/desktop/resources/symbolic"
	"github.com/stubbedev/lys/shell/service/launcher"
)

// SecretClipboard puts a secret on the clipboard marked as one, so a
// clipboard history keeps no copy, and clears it after the configured
// time, or after expires when that is sooner (0: no sooner). It reports
// the delay it clears after, 0 for never.
type SecretClipboard interface {
	CopySecret(ctx context.Context, text string, expires time.Duration) (time.Duration, error)
}

// KeyringItem is a login the Secret Service's login collection holds,
// its secret aside: the id it is read by, its label, the account it
// signs in as and the service it signs in to ("" for none).
type KeyringItem struct {
	ID, Label, Account, Service string
}

// Keyring is the Secret Service's login collection, the Passwords page's
// items: Items lists them, Secret reads one's secret through the
// provider's prompt when its collection is locked. An item no longer
// there is ErrKeyringItemGone.
type Keyring interface {
	Items(ctx context.Context) ([]KeyringItem, error)
	Secret(ctx context.Context, id string) ([]byte, error)
}

// ErrKeyringItemGone is an item the keyring no longer holds.
var ErrKeyringItemGone = errors.New("the keyring no longer holds the item")

var iconKeyring launcher.Icon = launcher.IconName(symbolic.KeyRound)

// Passwords offers the logins of the Secret Service's login collection
// from two typed letters: Copy Password, as a secret, and Copy Username.
// It reads their labels and attributes once as the panel opens, never a
// secret until one is copied; a row shows, keeps and learns nothing
// beyond the item's id.
type Passwords struct {
	keyring Keyring
	secrets SecretClipboard
}

// NewPasswords offers keyring's logins, copied through secrets.
func NewPasswords(keyring Keyring, secrets SecretClipboard) *Passwords {
	return &Passwords{keyring: keyring, secrets: secrets}
}

// Spec implements Provider.
func (*Passwords) Spec() Spec { return Spec{Section: SectionPasswords, MinQuery: 2} }

// Load implements Loader: no rows when the keyring cannot be asked
// (no Secret Service running), which is logged.
func (p *Passwords) Load(ctx context.Context, publish func([]Entry)) {
	items, err := p.keyring.Items(ctx)
	if err != nil {
		logRead(ctx, "the keyring's logins", err)
		return
	}
	entries := make([]Entry, len(items))
	for i, it := range items {
		id := "keyring:" + it.ID
		subtitle := strings.Join(slices.DeleteFunc([]string{it.Account, it.Service}, func(s string) bool { return s == "" }), " · ")
		entries[i] = Entry{
			ID: id, Learn: id, Title: it.Label, Subtitle: subtitle,
			Keywords: "password login keyring secret", Icon: iconKeyring, Data: it,
		}
	}
	publish(entries)
}

// Actions implements Provider: Copy Password, then Copy Username on an
// item that names its account.
func (p *Passwords) Actions(e Entry) []Action {
	it, ok := e.Data.(KeyringItem)
	if !ok {
		return nil
	}
	title := i18n.T("launcher-action-copy-password")
	actions := []Action{{Title: title, Icon: symbolic.KeyRound, Run: func(ctx context.Context) Outcome {
		secret, err := p.keyring.Secret(ctx, it.ID)
		if errors.Is(err, ErrKeyringItemGone) {
			return Failed{Summary: i18n.T("launcher-keyring-item-gone", i18n.Str("item", it.Label)), Err: err}
		}
		if err != nil {
			return failed(title, err)
		}
		text := string(secret)
		clear(secret)
		return copySecret(ctx, p.secrets, title, text)
	}}}
	if it.Account != "" {
		actions = append(actions, Action{Title: i18n.T("launcher-action-copy-username"), Icon: symbolic.User, Run: func(context.Context) Outcome {
			return Copy{Text: it.Account}
		}})
	}
	return actions
}

// copySecret copies text through secrets as a secret and closes the
// panel; what failed is said as what.
func copySecret(ctx context.Context, secrets SecretClipboard, what, text string) Outcome {
	if _, err := secrets.CopySecret(ctx, text, 0); err != nil {
		return failed(what, err)
	}
	return Close{}
}
