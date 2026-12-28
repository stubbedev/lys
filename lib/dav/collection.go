package dav

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/stubbedev/lys/lib/hexcolor"
)

// Collection is a calendar or an address book. What its server does not
// say, or says in a way that cannot be read, is the zero value.
type Collection struct {
	URL         *url.URL
	Name        string
	Description string
	// Color is nil for a collection without one.
	Color *hexcolor.RGBA
	// Order is where the collection stands among the others, the lowest
	// first; nil for one without a place.
	Order *int
	// ReadOnly is a collection whose server says that the user may not
	// change its items.
	ReadOnly bool
	// Components are the kinds of items a calendar takes, such as VEVENT
	// and VTODO; none means that it takes any.
	Components []string
	// Syncs is a collection that tells what changed since a sync token.
	Syncs bool
	// MaxItem is the size in bytes of the largest item it takes, 0 when it
	// does not say.
	MaxItem int64
}

// collectionProps are the properties a Collection of kind is read from.
func collectionProps(kind Kind) []xml.Name {
	return []xml.Name{
		PropResourceType, PropDisplayName, PropColor, PropOrder, PropPrivileges, PropReports, PropSyncToken,
		PropComponents, kinds[kind].description, kinds[kind].maxSize,
	}
}

// Collections are the collections of kind that home holds.
func (c *Client) Collections(ctx context.Context, kind Kind, home *url.URL) ([]Collection, error) {
	ms, err := c.Propfind(ctx, home, 1, collectionProps(kind)...)
	if err != nil {
		return nil, fmt.Errorf("list the %s: %w", kind, err)
	}
	var out []Collection
	for _, r := range ms.Responses {
		if !r.is(kind.ResourceType()) {
			continue
		}
		col, err := r.collection(kind)
		if err != nil {
			return nil, fmt.Errorf("list the %s: %w", kind, err)
		}
		out = append(out, col)
	}
	return out, nil
}

// Collection is the collection of kind at u.
func (c *Client) Collection(ctx context.Context, kind Kind, u *url.URL) (Collection, error) {
	r, err := c.propfindOne(ctx, u, collectionProps(kind)...)
	if err != nil {
		return Collection{}, err
	}
	if !r.is(kind.ResourceType()) {
		return Collection{}, fmt.Errorf("%s holds no %s", u.Redacted(), kind)
	}
	return r.collection(kind)
}

// is reports a resource whose type is name.
func (r Response) is(name xml.Name) bool {
	types, _ := r.Prop(PropResourceType)
	return types.Has(name)
}

// collection is the collection of kind that r tells of.
func (r Response) collection(kind Kind) (Collection, error) {
	u, err := r.URL()
	if err != nil {
		return Collection{}, err
	}
	col := Collection{URL: u, Name: r.text(PropDisplayName), Description: r.text(kinds[kind].description), ReadOnly: r.readOnly(), Syncs: r.syncs()}
	if color, ok := hexcolor.Parse(r.text(PropColor)); ok {
		col.Color = &color
	}
	if order, err := strconv.Atoi(r.text(PropOrder)); err == nil {
		col.Order = &order
	}
	if size, err := strconv.ParseUint(r.text(kinds[kind].maxSize), 10, 63); err == nil {
		col.MaxItem = int64(size)
	}
	components, _ := r.Prop(PropComponents)
	for comp := range components.All(ElemComponent) {
		col.Components = append(col.Components, comp.Attr("name"))
	}
	return col, nil
}

// readOnly reports a resource whose server lists the user's privileges
// and no right to write among them.
func (r Response) readOnly() bool {
	set, ok := r.Prop(PropPrivileges)
	if !ok {
		return false
	}
	for p := range set.All(ElemPrivilege) {
		if slices.ContainsFunc([]xml.Name{ElemMayAll, ElemMayWrite, ElemMayWriteContent, ElemMayBind}, p.Has) {
			return false
		}
	}
	return true
}

// syncs reports a resource that answers the sync-collection report.
func (r Response) syncs() bool {
	set, ok := r.Prop(PropReports)
	if !ok {
		return r.text(PropSyncToken) != ""
	}
	for s := range set.All(ElemReportSupported) {
		if report, _ := s.Child(ElemReport); report.Has(ElemSyncCollection) {
			return true
		}
	}
	return false
}

// Look is how a collection presents itself; a nil field is one to leave
// alone.
type Look struct {
	Name        *string
	Description *string
	Color       *hexcolor.RGBA
	Order       *int
}

// props are the properties that l sets on a collection of kind.
func (l Look) props(kind Kind) []Element {
	var out []Element
	if l.Name != nil {
		out = append(out, Leaf(PropDisplayName, *l.Name))
	}
	if l.Description != nil {
		out = append(out, Leaf(kinds[kind].description, *l.Description))
	}
	if l.Color != nil {
		out = append(out, Leaf(PropColor, l.Color.String()))
	}
	if l.Order != nil {
		out = append(out, Leaf(PropOrder, strconv.Itoa(*l.Order)))
	}
	return out
}

// MakeCalendar makes a calendar at u that takes components, any when
// there are none (RFC 4791 section 5.3.1).
func (c *Client) MakeCalendar(ctx context.Context, u *url.URL, look Look, components ...string) error {
	props := look.props(Calendars)
	if len(components) > 0 {
		set := Node(PropComponents)
		for _, name := range components {
			comp := Node(ElemComponent)
			comp.Attrs = []xml.Attr{{Name: xml.Name{Local: "name"}, Value: name}}
			set.Children = append(set.Children, comp)
		}
		props = append(props, set)
	}
	return c.makeCollection(ctx, MethodMkcalendar, u, ElemMkcalendar, props)
}

// MakeAddressBook makes an address book at u (RFC 6352 section 6.3.1).
func (c *Client) MakeAddressBook(ctx context.Context, u *url.URL, look Look) error {
	types := Node(PropResourceType, Named(ElemCollection, ElemAddressBook)...)
	return c.makeCollection(ctx, MethodMkcol, u, ElemMkcol, append([]Element{types}, look.props(AddressBooks)...))
}

// makeCollection makes the collection at u with props set.
func (c *Client) makeCollection(ctx context.Context, method string, u *url.URL, root xml.Name, props []Element) error {
	r, err := xmlRequest(method, u, Node(root, Node(ElemSet, Node(ElemProp, props...))))
	if err != nil {
		return err
	}
	r.Accept = []int{http.StatusCreated}
	_, err = c.send(ctx, r)
	return err
}

// Restyle changes how the collection of kind at u presents itself. The
// server takes all of look or none of it.
func (c *Client) Restyle(ctx context.Context, kind Kind, u *url.URL, look Look) error {
	ms, err := c.ask(ctx, MethodProppatch, u, 0, Node(ElemPropertyUpdate, Node(ElemSet, Node(ElemProp, look.props(kind)...))))
	if err != nil {
		return err
	}
	for _, r := range ms.Responses {
		if r.Status != 0 && r.Status/100 != 2 {
			r.Refused = []int{r.Status}
		}
		for _, code := range r.Refused {
			if code != http.StatusFailedDependency {
				return &StatusError{Method: MethodProppatch, URL: u, Code: code, Condition: r.Condition}
			}
		}
	}
	return nil
}

// Remove deletes the collection at u with all it holds.
func (c *Client) Remove(ctx context.Context, u *url.URL) error {
	_, err := c.send(ctx, Request{Method: http.MethodDelete, URL: u, Accept: []int{http.StatusOK, http.StatusNoContent}})
	return err
}
