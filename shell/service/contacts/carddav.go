package contacts

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/secrets/client"
)

// Schema names the item the Secret Service keeps a CardDAV password in.
const Schema = "dev.stubbe.lys.Contacts.CardDAV"

// Attributes are the Secret Service attributes the password of username
// at the address book url is kept under.
func Attributes(url, username string) map[string]string {
	return map[string]string{"xdg:schema": Schema, "url": url, "username": username}
}

// CardDAV is an address book on a CardDAV server, read with one REPORT:
// over HTTPS only, but for a server on this machine. With a Username, the password is the one Keyring
// holds under Attributes; without, it is read signed in as nobody.
type CardDAV struct {
	URL      string
	Username string
	Keyring  client.Keyring
	Client   *http.Client
}

// Check refuses an address book that is no URL, one the password would
// cross the network to in the clear, or one signed in to with no
// Secret Service to read the password from.
func (c *CardDAV) Check() error {
	if _, err := endpoint.Parse(c.URL); err != nil {
		return fmt.Errorf("address book: %w", err)
	}
	if c.Username != "" && c.Keyring == nil {
		return fmt.Errorf("address book %s: no session bus to read the password of %s from the Secret Service on", c.URL, c.Username)
	}
	return nil
}

// authorizer signs in as c says, the password read from the Secret
// Service; nil signs in as nobody.
func (c *CardDAV) authorizer(ctx context.Context) (dav.Authorizer, error) {
	if c.Username == "" {
		return nil, nil
	}
	password, err := client.Password(ctx, c.Keyring, Attributes(c.URL, c.Username))
	if err != nil {
		return nil, fmt.Errorf("the password of %s: %w", c.Username, err)
	}
	return dav.NewPassword(c.Username, func(context.Context) ([]byte, error) { return bytes.Clone(password), nil }, rand.Reader), nil
}

// Contacts implements Source.
func (c *CardDAV) Contacts(ctx context.Context) ([]Contact, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	out, err := c.read(ctx)
	if errors.Is(err, dav.ErrUnauthorized) {
		return nil, fmt.Errorf("address book %s: %w of %s; set the password again in Settings", c.URL, dav.ErrUnauthorized, c.Username)
	}
	if err != nil {
		return nil, fmt.Errorf("address book %s: %w", c.URL, err)
	}
	return out, nil
}

// read asks for every card's data (RFC 6352 section 8.6).
func (c *CardDAV) read(ctx context.Context) ([]Contact, error) {
	at, err := endpoint.Parse(c.URL)
	if err != nil {
		return nil, err
	}
	auth, err := c.authorizer(ctx)
	if err != nil {
		return nil, err
	}
	server, err := dav.New(dav.Config{URL: at, HTTP: c.Client, Auth: auth, Limits: dav.Limits{Bytes: maxBytes, Time: dav.DefaultLimits.Time}})
	if err != nil {
		return nil, err
	}
	ms, err := server.Report(ctx, at, 1, dav.Node(dav.ElemAddressBookQuery, dav.Node(dav.ElemProp, dav.Named(dav.PropAddressData)...)))
	if err != nil {
		return nil, err
	}
	var out []Contact
	for _, r := range ms.Responses {
		card, ok := r.Prop(dav.PropAddressData)
		if !ok {
			continue
		}
		cards, err := ParseVCards([]byte(card.Text))
		if err != nil {
			return nil, fmt.Errorf("address book %s: %w", c.URL, err)
		}
		out = append(out, cards...)
	}
	return out[:min(len(out), maxCards)], nil
}
