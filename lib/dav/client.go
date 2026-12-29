// Package dav talks to WebDAV servers, and to the calendars (CalDAV, RFC
// 4791) and address books (CardDAV, RFC 6352) on them: it finds the
// collections of an account, tells what changed in one since the last
// look, and reads and writes its items. An item is bytes with an address,
// a version and a type; what they mean is for lib/ical and lib/vcard.
package dav

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"

	"github.com/stubbedev/lys/lib/authchallenge"
	"github.com/stubbedev/lys/lib/endpoint"
	"github.com/stubbedev/lys/lib/mediatype"
)

// maxRedirects is how often a request follows a server that sends it
// elsewhere.
const maxRedirects = 5

// ContentTypeXML is what the bodies of requests and answers are.
const ContentTypeXML = mediatype.XML + charsetUTF8

// charsetUTF8 is the parameter that says that a text is UTF-8.
const charsetUTF8 = "; charset=utf-8"

// Limits bound the requests whose answer is read whole.
type Limits struct {
	// Bytes is the longest answer read.
	Bytes int64
	// Time is the longest an answer may take, the request included.
	Time time.Duration
}

// DefaultLimits suit a calendar or an address book of any size a person
// has.
var DefaultLimits = Limits{Bytes: 64 << 20, Time: time.Minute}

// Config is what a Client is made of.
type Config struct {
	// URL is the server.
	URL *url.URL
	// HTTP sends the requests. Its CheckRedirect is not used.
	HTTP *http.Client
	// Auth signs the requests in; nil sends them as nobody.
	Auth   Authorizer
	Limits Limits
}

// Client sends requests to one server. Credentials go to that server and,
// over HTTPS, to the ones of the same site: iCloud keeps the calendars of
// caldav.icloud.com on p12-caldav.icloud.com. A redirect to any other
// place is followed without them.
type Client struct {
	home   *url.URL
	http   *http.Client
	auth   Authorizer
	limits Limits
}

// New makes a client for the server of cfg, which credentials may cross
// the network to: HTTPS, or HTTP to this machine.
func New(cfg Config) (*Client, error) {
	if cfg.Auth != nil {
		if err := endpoint.Check(cfg.URL); err != nil {
			return nil, err
		}
	}
	return NewCleartext(cfg)
}

// NewCleartext is New for a server whose user chose plain HTTP, over
// which anyone on the way reads the credentials.
func NewCleartext(cfg Config) (*Client, error) {
	if cfg.URL.Host == "" || cfg.URL.User != nil {
		return nil, fmt.Errorf("%q: want the address of a server, without a user in it", cfg.URL.Redacted())
	}
	if cfg.Limits.Bytes <= 0 || cfg.Limits.Time <= 0 {
		return nil, fmt.Errorf("limits of %d bytes and %v: want both positive", cfg.Limits.Bytes, cfg.Limits.Time)
	}
	sender := *cfg.HTTP
	sender.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &Client{home: cfg.URL, http: &sender, auth: cfg.Auth, limits: cfg.Limits}, nil
}

// Close drops the idle connections.
func (c *Client) Close() { c.http.CloseIdleConnections() }

// Request is one request, to a server the client may sign in to.
type Request struct {
	Method string
	URL    *url.URL
	Header http.Header
	// Body is sent again, to a server that asks for credentials or that
	// moved, only when it is a *bytes.Reader, *bytes.Buffer or
	// *strings.Reader.
	Body io.Reader
	// Accept are the statuses that answer the request; any other is a
	// *StatusError.
	Accept []int
}

// Do sends r and returns its answer, whose body the caller closes and
// whose Request holds the address it came from. It follows redirects
// with the method and the body r has: the credentials go along only
// while the scheme, host and port stay, and a request that changes
// something is not sent on to another server at all.
func (c *Client) Do(ctx context.Context, r Request) (*http.Response, error) {
	if !c.mayAuthorize(r.URL) {
		return nil, &OriginError{From: c.home, To: r.URL}
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, r.URL.String(), r.Body)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", r.Method, r.URL.Redacted(), err)
	}
	maps.Copy(req.Header, r.Header)
	header := req.Header.Clone()
	signsIn, asked := c.auth != nil, false
	for redirects := 0; ; {
		if signsIn {
			if err := c.auth.Authorize(req); err != nil {
				return nil, fmt.Errorf("%s %s: sign in: %w", req.Method, req.URL.Redacted(), err)
			}
		}
		resp, err := c.http.Do(req)
		if err != nil {
			return nil, err
		}
		if slices.Contains(r.Accept, resp.StatusCode) {
			return resp, nil
		}
		var next *url.URL
		switch {
		case resp.StatusCode == http.StatusUnauthorized && !sameOrigin(req.URL, r.URL):
			_ = resp.Body.Close()
			return nil, &OriginError{From: r.URL, To: req.URL}
		case resp.StatusCode == http.StatusUnauthorized && signsIn && !asked:
			asked = true
			again, err := c.auth.Refused(ctx, resp.Header.Values(authchallenge.Header))
			if err != nil {
				_ = resp.Body.Close()
				return nil, fmt.Errorf("%s %s: sign in: %w", req.Method, req.URL.Redacted(), err)
			}
			if !again {
				return nil, statusError(resp)
			}
			next = req.URL
		case isRedirect(resp):
			next, err = redirect(resp, r)
			if err != nil {
				_ = resp.Body.Close()
				return nil, err
			}
			if redirects++; redirects > maxRedirects {
				_ = resp.Body.Close()
				return nil, fmt.Errorf("%s %s: more than %d redirects", r.Method, r.URL.Redacted(), maxRedirects)
			}
			signsIn = signsIn && sameOrigin(next, r.URL)
		default:
			return nil, statusError(resp)
		}
		if req.Body != nil && req.GetBody == nil {
			return nil, statusError(resp)
		}
		_, _ = io.CopyN(io.Discard, resp.Body, maxErrorBody)
		_ = resp.Body.Close()
		if req, err = repeat(ctx, req, next, header); err != nil {
			return nil, fmt.Errorf("%s %s: %w", r.Method, next.Redacted(), err)
		}
	}
}

// repeat is req again, to u and with header.
func repeat(ctx context.Context, req *http.Request, u *url.URL, header http.Header) (*http.Request, error) {
	next, err := http.NewRequestWithContext(ctx, req.Method, u.String(), nil)
	if err != nil {
		return nil, err
	}
	next.Header = header.Clone()
	if req.GetBody != nil {
		if next.Body, err = req.GetBody(); err != nil {
			return nil, err
		}
		next.GetBody, next.ContentLength = req.GetBody, req.ContentLength
	}
	return next, nil
}

// isRedirect reports an answer that names another place for the same
// request.
func isRedirect(resp *http.Response) bool {
	switch resp.StatusCode {
	case http.StatusMovedPermanently, http.StatusFound, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
		return resp.Header.Get("Location") != ""
	}
	return false
}

// redirect is where resp sends r on to.
func redirect(resp *http.Response, r Request) (*url.URL, error) {
	at := resp.Request.URL
	next, err := at.Parse(resp.Header.Get("Location"))
	if err != nil {
		return nil, fmt.Errorf("%s %s: the redirect: %w", r.Method, at.Redacted(), err)
	}
	next.User = nil
	if next.Host == "" || next.Scheme != "https" && next.Scheme != at.Scheme {
		return nil, fmt.Errorf("%s %s: a redirect to %q, away from %s", r.Method, at.Redacted(), next.Redacted(), at.Scheme)
	}
	if !sameOrigin(next, r.URL) && !readsOnly(r.Method) {
		return nil, &OriginError{From: r.URL, To: next}
	}
	return next, nil
}

// readsOnly reports a method that changes nothing on the server.
func readsOnly(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, MethodPropfind, MethodReport:
		return true
	}
	return false
}

// origin is the scheme, host and port of u.
func origin(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = map[string]string{"http": "80", "https": "443"}[u.Scheme]
	}
	return u.Scheme + "://" + net.JoinHostPort(strings.ToLower(u.Hostname()), port)
}

func sameOrigin(a, b *url.URL) bool { return origin(a) == origin(b) }

// mayAuthorize reports whether what credentials c has may go to the
// server of u.
func (c *Client) mayAuthorize(u *url.URL) bool {
	return c.auth == nil || sameOrigin(c.home, u) || sameSite(c.home, u)
}

// sameSite reports whether both servers are reached over HTTPS and
// belong to one registered domain.
func sameSite(a, b *url.URL) bool {
	if a.Scheme != "https" || b.Scheme != "https" {
		return false
	}
	x, y := site(a.Hostname()), site(b.Hostname())
	return x != "" && x == y
}

// site is the registered domain host is in, "" for an address and for a
// name that is in none.
func site(host string) string {
	if net.ParseIP(host) != nil {
		return ""
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(strings.ToLower(strings.TrimSuffix(host, ".")))
	if err != nil {
		return ""
	}
	return domain
}

// Exchange sends r and gives its answer to read, within the limits of c.
func (c *Client) Exchange(ctx context.Context, r Request, read func(*http.Response) error) error {
	limited, cancel := context.WithTimeout(ctx, c.limits.Time)
	defer cancel()
	resp, err := c.Do(limited, r)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	resp.Body = struct {
		io.Reader
		io.Closer
	}{&capped{r: resp.Body, left: c.limits.Bytes}, resp.Body}
	if err := read(resp); err != nil {
		return fmt.Errorf("%s %s: %w", r.Method, resp.Request.URL.Redacted(), err)
	}
	return nil
}

// capped reads at most left bytes of r, and fails with ErrTooLarge when
// it holds more.
type capped struct {
	r    io.Reader
	left int64
}

// Read implements io.Reader.
func (c *capped) Read(b []byte) (int, error) {
	if int64(len(b)) > c.left+1 {
		b = b[:c.left+1]
	}
	n, err := c.r.Read(b)
	if int64(n) > c.left {
		return int(c.left), ErrTooLarge
	}
	c.left -= int64(n)
	return n, err
}

// send sends r and drops what the answer says beside its header.
func (c *Client) send(ctx context.Context, r Request) (http.Header, error) {
	var h http.Header
	err := c.Exchange(ctx, r, func(resp *http.Response) error {
		h = resp.Header
		return nil
	})
	return h, err
}

// ask sends body to u and reads the multistatus it answers with. Depth
// is how far below u the request goes: 0 or 1.
func (c *Client) ask(ctx context.Context, method string, u *url.URL, depth int, body Element) (Multistatus, error) {
	r, err := xmlRequest(method, u, body)
	if err != nil {
		return Multistatus{}, err
	}
	r.Header.Set(HeaderDepth, strconv.Itoa(depth))
	r.Accept = []int{http.StatusMultiStatus}
	var ms Multistatus
	err = c.Exchange(ctx, r, func(resp *http.Response) error {
		ms, err = ReadMultistatus(resp.Body, resp.Request.URL)
		return err
	})
	return ms, err
}

// xmlRequest is a request that sends body to u.
func xmlRequest(method string, u *url.URL, body Element) (Request, error) {
	document, err := body.Encode()
	if err != nil {
		return Request{}, fmt.Errorf("%s %s: %w", method, u.Redacted(), err)
	}
	return Request{Method: method, URL: u, Header: http.Header{"Content-Type": {ContentTypeXML}}, Body: bytes.NewReader(document)}, nil
}

// Propfind asks for props of the resource at u, and with a depth of 1 of
// what it holds.
func (c *Client) Propfind(ctx context.Context, u *url.URL, depth int, props ...xml.Name) (Multistatus, error) {
	return c.ask(ctx, MethodPropfind, u, depth, Node(ElemPropfind, Node(ElemProp, Named(props...)...)))
}

// propfindOne asks for props of the resource at u alone.
func (c *Client) propfindOne(ctx context.Context, u *url.URL, props ...xml.Name) (Response, error) {
	ms, err := c.Propfind(ctx, u, 0, props...)
	if err != nil {
		return Response{}, err
	}
	if len(ms.Responses) != 1 {
		return Response{}, fmt.Errorf("%s %s: %d resources answered, want the one asked", MethodPropfind, u.Redacted(), len(ms.Responses))
	}
	return ms.Responses[0], nil
}

// Report asks the resource at u for the report body names.
func (c *Client) Report(ctx context.Context, u *url.URL, depth int, body Element) (Multistatus, error) {
	return c.ask(ctx, MethodReport, u, depth, body)
}
