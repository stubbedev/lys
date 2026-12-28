// Package discover finds the servers of a mail address without its password:
// in the table of providers, and else where a domain says them itself, by
// Autoconfig, SRV records and the well-known addresses of CalDAV and CardDAV.
package discover

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/mediatype"
	"github.com/stubbedev/lys/lib/urischeme"
)

const (
	// Timeout is how long one place is asked for.
	Timeout = 10 * time.Second

	maxAnswer    = 1 << 20
	maxRedirects = 5

	// directory is where Mozilla keeps the servers of domains that do not say
	// them themselves. It is told the domain and nothing more.
	directory = "https://autoconfig.thunderbird.net/v1.1/"
)

// Resolver is the DNS, as net.Resolver asks it.
type Resolver interface {
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	dav.Resolver
}

// Finder looks for servers.
type Finder struct {
	Table provider.Table
	DNS   Resolver
	HTTP  http.RoundTripper
}

type servers struct {
	imap, smtp      accountsapi.Server
	caldav, carddav accountsapi.DAV
}

// or is s with what it lacks taken from o.
func (s servers) or(o servers) servers {
	return servers{imap: cmp.Or(s.imap, o.imap), smtp: cmp.Or(s.smtp, o.smtp), caldav: cmp.Or(s.caldav, o.caldav), carddav: cmp.Or(s.carddav, o.carddav)}
}

func parseAddress(s string) (mailAddress, error) {
	parsed, err := mail.ParseAddress(s)
	if err != nil || parsed.Name != "" {
		return mailAddress{}, fmt.Errorf("%q: want a bare address", s)
	}
	local, domain, _ := strings.CutLast(parsed.Address, "@")
	ascii, err := idna.Lookup.ToASCII(domain)
	if err != nil {
		return mailAddress{}, fmt.Errorf("%q: the domain: %w", s, err)
	}
	if _, ok := hostName(ascii); !ok {
		return mailAddress{}, fmt.Errorf("%q: %q is no domain", s, domain)
	}
	return mailAddress{whole: parsed.Address, local: local, domain: ascii}, nil
}

// Find is what can be known of address. What fails is among Tried; the error
// is for an address that is none.
func (f Finder) Find(ctx context.Context, address string) (accountsapi.Found, error) {
	a, err := parseAddress(address)
	if err != nil {
		return accountsapi.Found{}, accountsapi.ErrBadAddress.Errorf("find the servers: %v", err)
	}
	if p, ok := f.Table.OfDomain(a.domain); ok {
		return found(p, a, servers{}, nil), nil
	}
	p, hosted, exchangers := f.exchanger(ctx, a)
	if hosted {
		return found(p, a, servers{}, []accountsapi.Attempt{exchangers}), nil
	}
	all, tried := f.ask(ctx, a)
	if err := ctx.Err(); err != nil {
		return accountsapi.Found{}, fmt.Errorf("find the servers of %s: %w", address, err)
	}
	p, _ = f.Table.OfIMAP(all.imap.Host)
	return found(p, a, all, append([]accountsapi.Attempt{exchangers}, tried...)), nil
}

func found(p provider.Provider, a mailAddress, s servers, tried []accountsapi.Attempt) accountsapi.Found {
	server := func(proto accountsapi.Protocol) accountsapi.Server {
		known := p.Server(proto)
		if known.Host != "" {
			known.Username = a.whole
		}
		return known
	}
	dav := func(proto accountsapi.Protocol) accountsapi.DAV {
		if at := p.DAV(proto); at != "" {
			return accountsapi.DAV{URL: at, Username: a.whole}
		}
		return accountsapi.DAV{}
	}
	s = servers{imap: server(accountsapi.IMAP), smtp: server(accountsapi.SMTP), caldav: dav(accountsapi.CalDAV), carddav: dav(accountsapi.CardDAV)}.or(s)
	out := accountsapi.Found{Provider: p.Name, IMAP: s.imap, SMTP: s.smtp, CalDAV: s.caldav, CardDAV: s.carddav, Tried: tried}
	for _, m := range [...]struct {
		proto accountsapi.Protocol
		there bool
	}{{accountsapi.IMAP, s.imap.Host != ""}, {accountsapi.SMTP, s.smtp.Host != ""}, {accountsapi.CalDAV, s.caldav.URL != ""}, {accountsapi.CardDAV, s.carddav.URL != ""}} {
		if !m.there && !p.Offers(m.proto.Service()) {
			out.Missing = append(out.Missing, m.proto)
		}
	}
	return out
}

func attempt(where string, there bool, err error) accountsapi.Attempt {
	t := accountsapi.Attempt{Where: where, Found: there}
	if dns, ok := errors.AsType[*net.DNSError](err); err != nil && (!ok || !dns.IsNotFound) {
		t.Error = err.Error()
	}
	return t
}

func (f Finder) exchanger(ctx context.Context, a mailAddress) (p provider.Provider, hosted bool, tried accountsapi.Attempt) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	records, err := f.DNS.LookupMX(ctx, a.domain)
	for _, mx := range records {
		if p, hosted = f.Table.OfExchanger(mx.Host); hosted {
			break
		}
	}
	return p, hosted, attempt("MX "+a.domain, hosted, err)
}

type place struct {
	where string
	look  func(context.Context) (servers, error)
}

// places are where the servers of a may be said, the ones to believe first
// before the others.
func (f Finder) places(a mailAddress) []place {
	var all []place
	for _, at := range [...]string{
		urischeme.HTTPS + "autoconfig." + a.domain + "/mail/config-v1.1.xml",
		urischeme.HTTPS + a.domain + "/.well-known/autoconfig/mail/config-v1.1.xml",
	} {
		all = append(all, place{at, f.autoconfig(at, a)})
	}
	for _, r := range [...]struct {
		service string
		put     func(net.SRV) servers
	}{
		{"imaps", func(r net.SRV) servers { return servers{imap: srvServer(r, accountsapi.TLS, a)} }},
		{"submissions", func(r net.SRV) servers { return servers{smtp: srvServer(r, accountsapi.TLS, a)} }},
		{"imap", func(r net.SRV) servers { return servers{imap: srvServer(r, accountsapi.StartTLS, a)} }},
		{"submission", func(r net.SRV) servers { return servers{smtp: srvServer(r, accountsapi.StartTLS, a)} }},
	} {
		all = append(all, place{"SRV _" + r.service + "._tcp." + a.domain, func(ctx context.Context) (servers, error) {
			record, err := f.record(ctx, r.service, a)
			if err != nil || record.Target == "" {
				return servers{}, err
			}
			return r.put(record), nil
		}})
	}
	at := directory + a.domain
	all = append(all, place{at, f.autoconfig(at, a)})
	here := &url.URL{Scheme: "https", Host: a.domain}
	for _, k := range kinds {
		known := dav.At(here, k.kind.WellKnown())
		add := func(where string, look func(context.Context) (*url.URL, error)) {
			all = append(all, place{where, func(ctx context.Context) (servers, error) {
				at, err := look(ctx)
				if at == nil || err != nil {
					return servers{}, err
				}
				return k.put(accountsapi.DAV{URL: at.String(), Username: a.whole}), nil
			}})
		}
		add("SRV _"+k.kind.Service()+"._tcp."+a.domain, func(ctx context.Context) (*url.URL, error) { return f.named(ctx, k.kind, here) })
		add(known.String(), func(ctx context.Context) (*url.URL, error) { return f.answers(ctx, known) })
	}
	return all
}

func (f Finder) ask(ctx context.Context, a mailAddress) (servers, []accountsapi.Attempt) {
	places := f.places(a)
	said, tried := make([]servers, len(places)), make([]accountsapi.Attempt, len(places))
	var asked sync.WaitGroup
	for i, p := range places {
		asked.Go(func() {
			ctx, cancel := context.WithTimeout(ctx, Timeout)
			defer cancel()
			var err error
			said[i], err = p.look(ctx)
			tried[i] = attempt(p.where, said[i] != (servers{}), err)
		})
	}
	asked.Wait()
	var all servers
	for _, s := range said {
		all = all.or(s)
	}
	return all, tried
}

func (f Finder) autoconfig(at string, a mailAddress) func(context.Context) (servers, error) {
	return func(ctx context.Context) (servers, error) {
		resp, err := f.get(ctx, at)
		if err != nil {
			return servers{}, err
		}
		defer func() { _ = resp.Body.Close() }()
		switch {
		case resp.StatusCode == http.StatusNotFound:
			return servers{}, nil
		case resp.StatusCode != http.StatusOK:
			return servers{}, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		data, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
		if err != nil {
			return servers{}, fmt.Errorf("read the answer: %w", err)
		}
		return parseAutoconfig(data, a)
	}
}

// record is the first SRV record of a's domain for service, without a target
// when there is none or it says that the service is not there.
func (f Finder) record(ctx context.Context, service string, a mailAddress) (net.SRV, error) {
	_, records, err := f.DNS.LookupSRV(ctx, service, "tcp", a.domain)
	if err != nil || len(records) == 0 {
		return net.SRV{}, err
	}
	r := *records[0]
	host, ok := hostName(r.Target)
	if !ok || r.Port == 0 {
		return net.SRV{}, nil
	}
	r.Target = host
	return r, nil
}

func srvServer(r net.SRV, s accountsapi.Security, a mailAddress) accountsapi.Server {
	return accountsapi.Server{Host: r.Target, Port: r.Port, Security: s, Username: a.whole}
}

// kinds is what each protocol of DAV finds.
var kinds = [...]struct {
	kind dav.Kind
	put  func(accountsapi.DAV) servers
}{
	{dav.Calendars, func(d accountsapi.DAV) servers { return servers{caldav: d} }},
	{dav.AddressBooks, func(d accountsapi.DAV) servers { return servers{carddav: d} }},
}

func (f Finder) davDiscovery() dav.Discovery {
	return dav.Discovery{HTTP: &http.Client{Transport: f.HTTP}, Limits: dav.Limits{Bytes: maxAnswer, Time: Timeout}, Resolver: f.DNS}
}

// named is the first DAV server DNS names for the domain of here that
// answers. It may be of another domain: nobody signs in to it yet.
func (f Finder) named(ctx context.Context, kind dav.Kind, here *url.URL) (*url.URL, error) {
	all, err := f.davDiscovery().Named(ctx, kind, here)
	if elsewhere, ok := errors.AsType[*dav.OriginError](err); ok {
		all, err = []*url.URL{elsewhere.To}, nil
	}
	if err != nil {
		return nil, err
	}
	for _, u := range all {
		if at, err := f.answers(ctx, u); at != nil || err != nil {
			return at, err
		}
	}
	return nil, nil
}

// answers is where the DAV server at u is, nil when what is there is none.
func (f Finder) answers(ctx context.Context, u *url.URL) (*url.URL, error) {
	at, err := f.davDiscovery().Answers(ctx, u)
	if _, none := errors.AsType[*dav.StatusError](err); none {
		return nil, nil
	}
	return at, err
}

// get asks for at, and for where it is redirected to over https alone.
func (f Finder) get(ctx context.Context, at string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return nil, fmt.Errorf("ask %s: %w", at, err)
	}
	req.Header.Set("Accept", mediatype.TextXML+", "+mediatype.XML)
	return (&http.Client{Transport: f.HTTP, CheckRedirect: func(to *http.Request, via []*http.Request) error {
		if to.URL.Scheme != "https" {
			return fmt.Errorf("sent to %s, which is not encrypted", to.URL.Redacted())
		}
		if len(via) > maxRedirects {
			return fmt.Errorf("redirected more than %d times", maxRedirects)
		}
		return nil
	}}).Do(req)
}
