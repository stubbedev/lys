package contacts

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/stubbedev/lys/secrets/client"

	"github.com/stubbedev/lys/shell/service/endpoint"
)

// addressBookQuery asks a CardDAV address book for every card's data
// (RFC 6352 section 8.6).
const addressBookQuery = `<?xml version="1.0" encoding="utf-8"?>
<C:addressbook-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:carddav"><D:prop><C:address-data/></D:prop></C:addressbook-query>`

// Schema names the item the Secret Service keeps a CardDAV password in.
const Schema = "dev.stubbe.lys.Contacts.CardDAV"

// Attributes are the Secret Service attributes the password of username
// at the address book url is kept under.
func Attributes(url, username string) map[string]string {
	return map[string]string{"xdg:schema": Schema, "url": url, "username": username}
}

// ErrUnauthorized is a CardDAV server refusing the user name and the
// password it was sent.
var ErrUnauthorized = errors.New("the server refused the user name and password")

// CardDAV is an address book on a CardDAV server, read with one REPORT,
// signed in with Basic authentication: over HTTPS only, but for a server
// on this machine. With a Username, the password is the one Keyring
// holds under Attributes; without, it is read signed in as nobody.
type CardDAV struct {
	URL      string
	Username string
	Keyring  client.Keyring
	Client   *http.Client
}

type multistatus struct {
	Responses []struct {
		Propstat []struct {
			Status string `xml:"DAV: status"`
			Prop   struct {
				Data string `xml:"urn:ietf:params:xml:ns:carddav address-data"`
			} `xml:"DAV: prop"`
		} `xml:"DAV: propstat"`
	} `xml:"DAV: response"`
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

// signIn adds the Basic authentication of c to req, its password read
// from the Secret Service.
func (c *CardDAV) signIn(ctx context.Context, req *http.Request) error {
	if c.Username == "" {
		return nil
	}
	password, err := client.Password(ctx, c.Keyring, Attributes(c.URL, c.Username))
	if err != nil {
		return fmt.Errorf("address book %s: the password of %s: %w", c.URL, c.Username, err)
	}
	defer clear(password)
	req.SetBasicAuth(c.Username, string(password))
	return nil
}

// Contacts implements Source.
func (c *CardDAV) Contacts(ctx context.Context) ([]Contact, error) {
	if err := c.Check(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "REPORT", c.URL, strings.NewReader(addressBookQuery))
	if err != nil {
		return nil, fmt.Errorf("address book %s: %w", c.URL, err)
	}
	req.Header.Set("Depth", "1")
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	if err := c.signIn(ctx, req); err != nil {
		return nil, err
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("address book %s: %w", c.URL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, fmt.Errorf("address book %s: %w of %s; set the password again in Settings", c.URL, ErrUnauthorized, c.Username)
	}
	if resp.StatusCode != http.StatusMultiStatus {
		return nil, fmt.Errorf("address book %s: %s", c.URL, resp.Status)
	}
	body, err := readBounded(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("address book %s: %w", c.URL, err)
	}
	var ms multistatus
	if err := xml.Unmarshal(body, &ms); err != nil {
		return nil, fmt.Errorf("address book %s: %w", c.URL, err)
	}
	var out []Contact
	for _, r := range ms.Responses {
		for _, p := range r.Propstat {
			if p.Prop.Data != "" && strings.Contains(p.Status, " 200 ") {
				out = append(out, ParseVCards(p.Prop.Data)...)
			}
		}
	}
	return out[:min(len(out), maxCards)], nil
}
