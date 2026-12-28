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
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/idna"

	"github.com/stubbedev/lys/accounts/accountsapi"
	"github.com/stubbedev/lys/accounts/provider"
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

	propfind = "PROPFIND"
)

// Resolver is the DNS, as net.Resolver asks it.
type Resolver interface {
	LookupMX(ctx context.Context, name string) ([]*net.MX, error)
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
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
	for _, d := range [...]struct {
		proto accountsapi.Protocol
		put   func(accountsapi.DAV) servers
	}{
		{accountsapi.CalDAV, func(d accountsapi.DAV) servers { return servers{caldav: d} }},
		{accountsapi.CardDAV, func(d accountsapi.DAV) servers { return servers{carddav: d} }},
	} {
		known := urischeme.HTTPS + a.domain + wellKnown(d.proto)
		all = append(all,
			place{"SRV _" + string(d.proto) + "s._tcp." + a.domain, func(ctx context.Context) (servers, error) {
				at, err := f.recordedDAV(ctx, d.proto, a)
				if err != nil || at == "" {
					return servers{}, err
				}
				return f.dav(ctx, at, a, d.put)
			}},
			place{known, func(ctx context.Context) (servers, error) { return f.dav(ctx, known, a, d.put) }},
		)
	}
	return all
}

func wellKnown(p accountsapi.Protocol) string { return "/.well-known/" + string(p) }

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
		resp, err := f.follow(ctx, http.MethodGet, at)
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

const pathKey = "path="

func (f Finder) recordedDAV(ctx context.Context, p accountsapi.Protocol, a mailAddress) (string, error) {
	service := string(p) + "s"
	r, err := f.record(ctx, service, a)
	if err != nil || r.Target == "" {
		return "", err
	}
	path := wellKnown(p)
	texts, err := f.DNS.LookupTXT(ctx, "_"+service+"._tcp."+a.domain)
	if dns, ok := errors.AsType[*net.DNSError](err); err != nil && (!ok || !dns.IsNotFound) {
		return "", err
	}
	if at := slices.IndexFunc(texts, func(t string) bool { return strings.HasPrefix(t, pathKey+"/") }); at >= 0 {
		path = strings.TrimPrefix(texts[at], pathKey)
	}
	return (&url.URL{Scheme: "https", Host: net.JoinHostPort(r.Target, strconv.Itoa(int(r.Port))), Path: path}).String(), nil
}

// dav is what put makes of the DAV server at an address, if one answers
// there: it knows PROPFIND, or wants to know who asks.
func (f Finder) dav(ctx context.Context, at string, a mailAddress, put func(accountsapi.DAV) servers) (servers, error) {
	resp, err := f.follow(ctx, propfind, at)
	if err != nil {
		return servers{}, err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusMultiStatus && (resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") == "") {
		return servers{}, nil
	}
	return put(accountsapi.DAV{URL: resp.Request.URL.String(), Username: a.whole}), nil
}

// follow asks for at, and as method for where it is redirected to, over https
// alone. http.Client would turn a PROPFIND into a GET on the way.
func (f Finder) follow(ctx context.Context, method, at string) (*http.Response, error) {
	for range maxRedirects + 1 {
		req, err := http.NewRequestWithContext(ctx, method, at, nil)
		if err != nil {
			return nil, fmt.Errorf("ask %s: %w", at, err)
		}
		if req.URL.Scheme != "https" {
			return nil, fmt.Errorf("sent to %s, which is not encrypted", at)
		}
		req.Header.Set("Accept", mediatype.TextXML+", "+mediatype.XML)
		if method == propfind {
			req.Header.Set("Depth", "0")
		}
		resp, err := f.HTTP.RoundTrip(req)
		if err != nil {
			return nil, err
		}
		resp.Request = req
		if resp.StatusCode < 300 || resp.StatusCode >= 400 {
			return resp, nil
		}
		_ = resp.Body.Close()
		next, err := resp.Location()
		if err != nil {
			return nil, fmt.Errorf("a redirect without an address: %w", err)
		}
		at = next.String()
	}
	return nil, fmt.Errorf("redirected more than %d times", maxRedirects)
}
