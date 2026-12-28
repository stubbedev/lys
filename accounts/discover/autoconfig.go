package discover

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/lib/urischeme"
)

type autoServer struct {
	Type     string `xml:"type,attr"`
	Hostname string `xml:"hostname"`
	Port     uint16 `xml:"port"`
	Socket   string `xml:"socketType"`
	Username string `xml:"username"`
}

type autoDAV struct {
	Type     string `xml:"type,attr"`
	URL      string `xml:"serverURL"`
	Username string `xml:"username"`
}

type autoconfig struct {
	XMLName  xml.Name `xml:"clientConfig"`
	Provider struct {
		Incoming     []autoServer `xml:"incomingServer"`
		Outgoing     []autoServer `xml:"outgoingServer"`
		Calendars    []autoDAV    `xml:"calendar"`
		AddressBooks []autoDAV    `xml:"addressBook"`
	} `xml:"emailProvider"`
	Calendars    []autoDAV `xml:"calendar"`
	AddressBooks []autoDAV `xml:"addressBook"`
}

var sockets = map[string]accountsapi.Security{"ssl": accountsapi.TLS, "tls": accountsapi.TLS, "starttls": accountsapi.StartTLS}

// parseAutoconfig reads the clientConfig format of Thunderbird for address.
// Servers without encryption are left out.
func parseAutoconfig(data []byte, address mailAddress) (servers, error) {
	var c autoconfig
	if err := xml.Unmarshal(data, &c); err != nil {
		return servers{}, fmt.Errorf("read the clientConfig: %w", err)
	}
	p := c.Provider
	found := servers{
		imap:    firstServer(p.Incoming, accountsapi.IMAP, address),
		smtp:    firstServer(p.Outgoing, accountsapi.SMTP, address),
		caldav:  firstDAV(append(p.Calendars, c.Calendars...), accountsapi.CalDAV, address),
		carddav: firstDAV(append(p.AddressBooks, c.AddressBooks...), accountsapi.CardDAV, address),
	}
	if found == (servers{}) {
		return servers{}, errors.New("the clientConfig names no encrypted server")
	}
	return found, nil
}

func hostName(s string) (string, bool) {
	s = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(s), "."))
	return s, s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' && r != '.'
	})
}

func firstServer(all []autoServer, p accountsapi.Protocol, address mailAddress) accountsapi.Server {
	for _, a := range all {
		security, encrypted := sockets[strings.ToLower(strings.TrimSpace(a.Socket))]
		host, ok := hostName(address.fill(a.Hostname))
		if !strings.EqualFold(a.Type, string(p)) || !encrypted || !ok || a.Port == 0 {
			continue
		}
		return accountsapi.Server{Host: host, Port: a.Port, Security: security, Username: address.login(a.Username)}
	}
	return accountsapi.Server{}
}

func firstDAV(all []autoDAV, p accountsapi.Protocol, address mailAddress) accountsapi.DAV {
	for _, a := range all {
		at := address.fill(strings.TrimSpace(a.URL))
		u, err := url.Parse(at)
		if !strings.EqualFold(a.Type, string(p)) || err != nil || !strings.HasPrefix(at, urischeme.HTTPS) || u.Host == "" || u.User != nil {
			continue
		}
		return accountsapi.DAV{URL: at, Username: address.login(a.Username)}
	}
	return accountsapi.DAV{}
}

// mailAddress is an address with its two sides.
type mailAddress struct{ whole, local, domain string }

func (a mailAddress) fill(s string) string {
	return strings.NewReplacer("%EMAILADDRESS%", a.whole, "%EMAILLOCALPART%", a.local, "%EMAILDOMAIN%", a.domain).Replace(s)
}

// login is the user name a template stands for: the address when there is no
// template, or one with something else to fill in.
func (a mailAddress) login(template string) string {
	name := a.fill(strings.TrimSpace(template))
	if name == "" || strings.Count(name, "%") > 1 {
		return a.whole
	}
	return name
}
