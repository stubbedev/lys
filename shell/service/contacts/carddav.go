package contacts

import (
	"context"
	"encoding/xml"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
)

// addressBookQuery asks a CardDAV address book for every card's data
// (RFC 6352 section 8.6).
const addressBookQuery = `<?xml version="1.0" encoding="utf-8"?>
<C:addressbook-query xmlns:D="DAV:" xmlns:C="urn:ietf:params:xml:ns:carddav"><D:prop><C:address-data/></D:prop></C:addressbook-query>`

// CardDAV is an address book on a CardDAV server, read with one REPORT,
// signed in with Basic authentication: over HTTPS only, but for a server
// on this machine.
type CardDAV struct {
	URL      string
	Username string
	Password string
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

// Check refuses an address book that is no URL, or one the password
// would cross the network to in the clear.
func (c *CardDAV) Check() error {
	u, err := url.Parse(c.URL)
	if err != nil {
		return fmt.Errorf("address book %q: %w", c.URL, err)
	}
	switch {
	case u.Scheme == "https":
		return nil
	case u.Scheme == "http" && loopback(u.Hostname()):
		return nil
	}
	return fmt.Errorf("address book %q: want an https:// URL (http:// only for this machine)", c.URL)
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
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
	if c.Username != "" || c.Password != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("address book %s: %w", c.URL, err)
	}
	defer func() { _ = resp.Body.Close() }()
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
