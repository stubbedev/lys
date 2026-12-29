// Package msgraph syncs the calendars, the To Do lists and the contacts of a
// Microsoft account with itemsync, through Microsoft Graph.
package msgraph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/dav"
	"github.com/stubbedev/lys/lib/itemsync"
	"github.com/stubbedev/lys/lib/itemsync/restsync"
)

// Root is where Microsoft Graph is.
const Root = "https://graph.microsoft.com/v1.0"

// Config is what a Client is made of.
type Config struct {
	// HTTP sends the requests and signs them in. It is a client of Root's
	// server.
	HTTP *dav.Client
	// Root is Root, or a server that stands in for it.
	Root *url.URL
	// Reader is the zone the user is in: where a time without a zone is,
	// and midnight, when a task is due on a day. It is one of the tz
	// database's.
	Reader *time.Location
	Now    func() time.Time
}

// Client talks to the account it is signed in to.
type Client struct {
	http  *dav.Client
	root  *url.URL
	zones *zones
	now   func() time.Time
}

// New makes a client.
func New(cfg Config) (*Client, error) {
	if name := cfg.Reader.String(); name == "" || name == time.Local.String() {
		return nil, fmt.Errorf("the time zone %q: want one of the tz database's", name)
	}
	return &Client{http: cfg.HTTP, root: cfg.Root, zones: newZones(cfg.Reader), now: cfg.Now}, nil
}

// The parameters of a query.
const (
	paramSelect = "$select"
	paramExpand = "$expand"
	paramFilter = "$filter"
	paramTop    = "$top"
)

// at is the resource at path, which starts below the root, with query.
func (c *Client) at(query url.Values, path ...string) *url.URL {
	for i, p := range path {
		path[i] = url.PathEscape(p)
	}
	u := c.root.JoinPath(path...)
	u.RawQuery = query.Encode()
	return u
}

// pageSize is how many items of a collection are asked for at a time.
const pageSize = 100

// The types that a body is asked for in and sent in.
const (
	asText   = "text"
	asMarkup = "html"
)

// preferring are the preferences for bodies of a type, and for IDs that stay
// when an item is moved.
func preferring(bodies string, more ...string) http.Header {
	return http.Header{"Prefer": {strings.Join(append([]string{`IdType="ImmutableId"`, `outlook.body-content-type="` + bodies + `"`}, more...), ", ")}}
}

// preferences are the header of requests about items, whose texts are read
// without markup.
func preferences(more ...string) http.Header { return preferring(asText, more...) }

// paged are the preferences for a request that is answered in pages.
func paged() http.Header { return preferences("odata.maxpagesize=" + strconv.Itoa(pageSize)) }

// page is a part of a collection.
type page struct {
	Value []json.RawMessage `json:"value"`
	// Next is where the next part is, and Delta, of the last, where what
	// changes from then on is.
	Next  string `json:"@odata.nextLink"`
	Delta string `json:"@odata.deltaLink"`
}

// errState begins the codes of a server that does not know a delta link any
// more.
const errState = "syncState"

// refusal is the body of an answer that refuses a request.
type refusal struct {
	Error struct {
		Code string `json:"code"`
	} `json:"error"`
}

// forgotten reports an answer that says that a link is too old.
func forgotten(err error) bool {
	refused, ok := errors.AsType[*dav.StatusError](err)
	if !ok {
		return false
	}
	var says refusal
	_ = json.Unmarshal(refused.Body, &says)
	return refused.Code == http.StatusGone || strings.HasPrefix(strings.ToLower(says.Error.Code), strings.ToLower(errState))
}

// page reads the part of a collection that is at u.
func (c *Client) page(ctx context.Context, u *url.URL) (page, error) {
	var p page
	err := restsync.Send(ctx, c.http, dav.Request{Method: http.MethodGet, URL: u, Header: paged()}, nil, &p)
	return p, err
}

// follow reads the part of a collection that the link of another names.
func (c *Client) follow(ctx context.Context, link string) (page, error) {
	u, err := url.Parse(link)
	if err != nil {
		return page{}, fmt.Errorf("%w: %w", itemsync.ErrToken, err)
	}
	p, err := c.page(ctx, u)
	if forgotten(err) {
		return page{}, fmt.Errorf("%w: %w", itemsync.ErrToken, err)
	}
	return p, err
}

// each reads the collection at u whole, and returns its last page.
func (c *Client) each(ctx context.Context, u *url.URL, take func(json.RawMessage) error) (page, error) {
	p, err := c.page(ctx, u)
	for {
		if err != nil {
			return page{}, err
		}
		for _, value := range p.Value {
			if err := take(value); err != nil {
				return page{}, err
			}
		}
		if p.Next == "" {
			return p, nil
		}
		p, err = c.follow(ctx, p.Next)
	}
}

// batchSize is how many requests Microsoft takes at once.
const batchSize = 20

type batchRequest struct {
	ID      string            `json:"id"`
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
}

type batchAnswer struct {
	Responses []struct {
		ID      string            `json:"id"`
		Status  int               `json:"status"`
		Headers map[string]string `json:"headers"`
		Body    json.RawMessage   `json:"body"`
	} `json:"responses"`
}

// read reads the resources at the addresses us, nil for those that are
// gone.
func (c *Client) read(ctx context.Context, us []*url.URL) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, len(us))
	header := preferences()
	for from := 0; from < len(us); from += batchSize {
		some := us[from:min(from+batchSize, len(us))]
		requests := make([]batchRequest, len(some))
		for i, u := range some {
			requests[i] = batchRequest{
				ID: strconv.Itoa(i), Method: http.MethodGet, Headers: map[string]string{"Prefer": header.Get("Prefer")},
				URL: strings.TrimPrefix(u.RequestURI(), c.root.EscapedPath()),
			}
		}
		var answer batchAnswer
		request := dav.Request{Method: http.MethodPost, URL: c.at(nil, "$batch")}
		if err := restsync.Send(ctx, c.http, request, map[string]any{"requests": requests}, &answer); err != nil {
			return nil, err
		}
		answered := make([]bool, len(some))
		for _, r := range answer.Responses {
			i, err := strconv.Atoi(r.ID)
			if err != nil || i < 0 || i >= len(some) {
				return nil, fmt.Errorf("read items: an answer to the request %q, which was not made", r.ID)
			}
			answered[i] = true
			switch r.Status {
			case http.StatusOK:
				out[from+i] = r.Body
			case http.StatusNotFound:
			default:
				header := http.Header{}
				for name, value := range r.Headers {
					header.Set(name, value)
				}
				return nil, dav.Refusal(http.MethodGet, some[i], r.Status, header, r.Body)
			}
		}
		for i, ok := range answered {
			if !ok {
				return nil, fmt.Errorf("read items: no answer for %s", some[i].Redacted())
			}
		}
	}
	return out, nil
}

// propertyName is the property that holds the itemsync.Name of an item that
// was made here, by which it is found when the answer was lost.
const propertyName = "String {08963843-9c97-44f7-83e8-31060e462851} Name lys-name"

// property is a property of an item that Microsoft keeps for a program.
type property struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

// FieldProperties is the property of a resource that has those of programs.
const FieldProperties = "singleValueExtendedProperties"

// named has props make an item called name.
func named(props restsync.Props, name string) {
	props[FieldProperties] = []property{{propertyName, name}}
}

// marked is a resource with the name it was made under.
type marked struct {
	identity

	Properties []property `json:"singleValueExtendedProperties"`
}

// name is the name the resource was made under, "" for none.
func (m marked) name() string {
	for _, p := range m.Properties {
		if strings.EqualFold(p.ID, propertyName) {
			return p.Value
		}
	}
	return ""
}

// quoted is a text in a filter.
func quoted(text string) string { return "'" + strings.ReplaceAll(text, "'", "''") + "'" }

// withName has a query ask for the names of the items it is answered with.
func withName(query url.Values) {
	query.Set(paramExpand, FieldProperties+"($filter=id eq "+quoted(propertyName)+")")
}
