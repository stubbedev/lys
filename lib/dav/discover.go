package dav

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"golang.org/x/net/idna"

	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/lib/urischeme"
)

// Resolver looks up the servers of a domain; a *net.Resolver is one.
type Resolver interface {
	LookupSRV(ctx context.Context, service, proto, name string) (string, []*net.SRV, error)
	LookupTXT(ctx context.Context, name string) ([]string, error)
}

// Discovery finds the calendars and the address books of an account.
type Discovery struct {
	HTTP     *http.Client
	Auth     Authorizer
	Limits   Limits
	Resolver Resolver
}

// Account is where an account's collections of one kind are.
type Account struct {
	Client *Client
	Kind   Kind
	// Collection is the one collection of an account given by its address;
	// nil for an account whose collections are in Homes.
	Collection *url.URL
	// Principal is the user on the server, nil beside a Collection.
	Principal *url.URL
	// Homes hold the collections, and are where new ones are made.
	Homes []*url.URL
	// Addresses are what the user is invited as, such as
	// mailto:ada@example.org.
	Addresses []string
	// Inbox receives scheduling messages and Outbox sends them; both are
	// nil on a server that does not schedule.
	Inbox, Outbox *url.URL
	// Heeds is a server that tells the people of an event of its changes,
	// but not those whose SCHEDULE-AGENT is another (RFC 6638 section 2).
	Heeds bool
}

// Collections are the account's collections.
func (a *Account) Collections(ctx context.Context) ([]Collection, error) {
	if a.Collection != nil {
		col, err := a.Client.Collection(ctx, a.Kind, a.Collection)
		if err != nil {
			return nil, err
		}
		return []Collection{col}, nil
	}
	var out []Collection
	for _, home := range a.Homes {
		held, err := a.Client.Collections(ctx, a.Kind, home)
		if err != nil {
			return nil, err
		}
		out = append(out, held...)
	}
	return out, nil
}

// maxMoves is how often discovery starts over on the server another one
// sends it to.
const maxMoves = 3

// Find finds the account's collections of kind from what the user typed:
// a mail address, a domain, or the address of a server, a principal or a
// collection (RFC 6764 section 6). A domain is asked for its server in
// DNS, then for its well-known address.
//
// DNS and a server can name a server elsewhere. When that is of another
// domain than the one typed the error is an *OriginError, and the user
// has to agree to sign in to it: Find with its address then goes there.
func (d Discovery) Find(ctx context.Context, kind Kind, typed string) (*Account, error) {
	a, err := d.find(ctx, kind, strings.TrimSpace(typed))
	if err != nil {
		return nil, fmt.Errorf("find the %s: %w", kind, err)
	}
	return a, nil
}

func (d Discovery) find(ctx context.Context, kind Kind, typed string) (*Account, error) {
	starts, err := d.starts(ctx, kind, typed)
	if decides(ctx, err) || len(starts) == 0 {
		return nil, err
	}
	failed := []error{err}
	for _, start := range starts {
		a, err := d.from(ctx, kind, start)
		if err == nil {
			return a, nil
		}
		if decides(ctx, err) {
			return nil, err
		}
		failed = append(failed, err)
	}
	return nil, errors.Join(failed...)
}

// decides reports an error that no other address would mend: the user
// has to do something first, or stopped waiting.
func decides(ctx context.Context, err error) bool {
	_, elsewhere := errors.AsType[*OriginError](err)
	return elsewhere || errors.Is(err, ErrUnauthorized) || ctx.Err() != nil
}

// Answers is where a server of WebDAV answers for u, to a client that does
// not sign in: one that knows PROPFIND, or wants to know who asks.
func (d Discovery) Answers(ctx context.Context, u *url.URL) (*url.URL, error) {
	client, err := New(Config{URL: u, HTTP: d.HTTP, Limits: d.Limits})
	if err != nil {
		return nil, err
	}
	var at *url.URL
	err = client.Exchange(ctx, Request{
		Method: MethodPropfind, URL: u, Header: http.Header{HeaderDepth: {"0"}},
		Accept: []int{http.StatusMultiStatus, http.StatusUnauthorized},
	}, func(resp *http.Response) error {
		if resp.StatusCode == http.StatusUnauthorized && len(resp.Header.Values(authchallenge.Header)) == 0 {
			return statusError(resp)
		}
		at = resp.Request.URL
		return nil
	})
	return at, err
}

// starts are the addresses to look for the collections at, the likeliest
// first. An error beside them is what kept DNS from naming more.
func (d Discovery) starts(ctx context.Context, kind Kind, typed string) ([]*url.URL, error) {
	if strings.Contains(typed, "://") {
		u, err := endpoint.Parse(typed)
		if err != nil {
			return nil, err
		}
		if u.User != nil {
			return nil, fmt.Errorf("%q: want an address without a user in it", u.Redacted())
		}
		return []*url.URL{u, At(u, kind.WellKnown())}, nil
	}
	domain, err := idna.Lookup.ToASCII(typed[strings.LastIndexByte(typed, '@')+1:])
	if err != nil {
		return nil, fmt.Errorf("%q is no mail address, domain or https:// address: %w", typed, err)
	}
	here, err := endpoint.Parse(urischeme.HTTPS + domain)
	if err != nil {
		return nil, err
	}
	named, err := d.Named(ctx, kind, here)
	return append(named, At(here, kind.WellKnown()), At(here, "/")), err
}

// Named are the addresses DNS names for the domain of here. One of another
// domain is an *OriginError.
func (d Discovery) Named(ctx context.Context, kind Kind, here *url.URL) ([]*url.URL, error) {
	domain := here.Hostname()
	_, records, err := d.Resolver.LookupSRV(ctx, kind.Service(), "tcp", domain)
	if notInDNS(err) || err == nil && len(records) == 0 {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("look up the server of %s: %w", domain, err)
	}
	texts, err := d.Resolver.LookupTXT(ctx, "_"+kind.Service()+"._tcp."+domain)
	if err != nil && !notInDNS(err) {
		return nil, fmt.Errorf("look up the path on the server of %s: %w", domain, err)
	}
	path := kind.WellKnown()
	for _, text := range texts {
		if p, ok := strings.CutPrefix(text, "path="); ok && strings.HasPrefix(p, "/") {
			path = p
		}
	}
	var out []*url.URL
	for _, r := range records {
		host := strings.TrimSuffix(r.Target, ".")
		if host == "" {
			continue
		}
		if r.Port != 443 {
			host = net.JoinHostPort(host, strconv.Itoa(int(r.Port)))
		}
		u := At(&url.URL{Scheme: here.Scheme, Host: host}, path)
		if !sameOrigin(here, u) && !sameSite(here, u) {
			return nil, &OriginError{From: here, To: u}
		}
		out = append(out, u)
	}
	return out, nil
}

// notInDNS reports a lookup that found that there is no such name.
func notInDNS(err error) bool {
	missing, ok := errors.AsType[*net.DNSError](err)
	return ok && missing.IsNotFound
}

// from looks for the collections at start, moving with the server to
// another of the same site.
func (d Discovery) from(ctx context.Context, kind Kind, start *url.URL) (*Account, error) {
	for moves := 0; ; moves++ {
		a, err := d.at(ctx, kind, start)
		moved, ok := errors.AsType[*OriginError](err)
		if !ok || moves == maxMoves || !sameSite(start, moved.To) {
			return a, err
		}
		start = moved.To
	}
}

// at looks for the collections at start.
func (d Discovery) at(ctx context.Context, kind Kind, start *url.URL) (*Account, error) {
	client, err := New(Config{URL: start, HTTP: d.HTTP, Auth: d.Auth, Limits: d.Limits})
	if err != nil {
		return nil, err
	}
	ms, err := client.Propfind(ctx, start, 0, PropResourceType, PropUserPrincipal, PropPrincipalURL)
	if err != nil {
		return nil, err
	}
	if !sameOrigin(start, ms.URL) {
		return nil, &OriginError{From: start, To: ms.URL}
	}
	if len(ms.Responses) != 1 {
		return nil, fmt.Errorf("%s: %d resources answered, want the one asked", start.Redacted(), len(ms.Responses))
	}
	found := ms.Responses[0]
	if found.is(kind.ResourceType()) {
		return &Account{Client: client, Kind: kind, Collection: ms.URL}, nil
	}
	principal, err := found.principal()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", ms.URL.Redacted(), err)
	}
	return client.account(ctx, kind, principal)
}

// principal is the user r names.
func (r Response) principal() (*url.URL, error) {
	if current, _ := r.Prop(PropUserPrincipal); current.Has(ElemUnauthenticated) {
		return nil, ErrUnauthorized
	}
	for _, name := range [...]xml.Name{PropUserPrincipal, PropPrincipalURL} {
		u, err := r.href(name)
		if u != nil || err != nil {
			return u, err
		}
	}
	return nil, errors.New("the server names no principal")
}

// featureAutoSchedule is what a server that schedules by the events it is
// sent says of itself.
const featureAutoSchedule = "calendar-auto-schedule"

// offers reports whether the server says that u has a feature. One that
// refuses to say has none.
func (c *Client) offers(ctx context.Context, u *url.URL, feature string) (bool, error) {
	has := false
	err := c.Exchange(ctx, Request{Method: http.MethodOptions, URL: u, Accept: []int{http.StatusOK, http.StatusNoContent}}, func(resp *http.Response) error {
		for _, list := range resp.Header.Values(headerDAV) {
			for one := range strings.SplitSeq(list, ",") {
				has = has || strings.EqualFold(strings.TrimSpace(one), feature)
			}
		}
		return nil
	})
	if refused, ok := errors.AsType[*StatusError](err); ok && refused.Code >= http.StatusBadRequest && refused.Code < http.StatusInternalServerError && refused.Code != http.StatusUnauthorized && refused.Code != http.StatusTooManyRequests {
		return false, nil
	}
	return has, err
}

// account reads where the collections of kind of principal are.
func (c *Client) account(ctx context.Context, kind Kind, principal *url.URL) (*Account, error) {
	r, err := c.propfindOne(ctx, principal, kinds[kind].home, PropUserAddresses, PropInbox, PropOutbox)
	if err != nil {
		return nil, err
	}
	a := &Account{Client: c, Kind: kind, Principal: principal}
	if a.Homes, err = r.hrefs(kinds[kind].home); err != nil {
		return nil, fmt.Errorf("%s: %w", principal.Redacted(), err)
	}
	if len(a.Homes) == 0 {
		return nil, fmt.Errorf("%s: the server names no home of the %s", principal.Redacted(), kind)
	}
	if a.Inbox, err = r.href(PropInbox); err != nil {
		return nil, fmt.Errorf("%s: %w", principal.Redacted(), err)
	}
	if a.Outbox, err = r.href(PropOutbox); err != nil {
		return nil, fmt.Errorf("%s: %w", principal.Redacted(), err)
	}
	if kind == Calendars && a.Outbox != nil {
		if a.Heeds, err = c.offers(ctx, a.Homes[0], featureAutoSchedule); err != nil {
			return nil, err
		}
	}
	addresses, _ := r.Prop(PropUserAddresses)
	for h := range addresses.All(ElemHref) {
		a.Addresses = append(a.Addresses, h.Trimmed())
	}
	return a, nil
}
