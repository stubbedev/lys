package client

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"

	"github.com/stubbedev/lys/lib/dbusx"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/secrets/secretbus"
	"github.com/stubbedev/lys/secrets/transport"
)

// OpenEncrypted starts a DH session, so secrets cross the bus encrypted
// under a key only this client and the provider hold.
func OpenEncrypted(ctx context.Context, conn *dbus.Conn) (*Client, error) {
	priv, public, err := transport.KeyPair(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("secrets: %w", err)
	}
	c := &Client{conn: conn, svc: conn.Object(secretbus.BusName, secretbus.ServicePath)}
	var out dbus.Variant
	if err := c.svc.CallWithContext(ctx, secretbus.ServiceInterface+".OpenSession", 0, transport.AlgDH, dbus.MakeVariant(public)).Store(&out, &c.session); err != nil {
		return nil, fmt.Errorf("secrets: open an encrypted session with %s: %w", secretbus.BusName, err)
	}
	peer, ok := out.Value().([]byte)
	if !ok {
		c.Close()
		return nil, fmt.Errorf("secrets: the provider answered the DH session with %s, not its public key", out.Signature())
	}
	shared, err := transport.Shared(peer, priv)
	if err != nil {
		c.Close()
		return nil, fmt.Errorf("secrets: the provider's DH session: %w", err)
	}
	defer clear(shared)
	if c.tr, err = transport.NewAES(shared); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

// Collection is one collection, whether it is locked and how many items
// it holds.
type Collection struct {
	Path   dbus.ObjectPath
	Label  string
	Locked bool
	Items  int
}

// Item is one item as the provider describes it, its secret aside.
type Item struct {
	Path              dbus.ObjectPath
	Label             string
	Attributes        map[string]string
	Created, Modified uint64
	Locked            bool
}

// Collections is every collection the provider serves.
func (c *Client) Collections(ctx context.Context) ([]Collection, error) {
	paths, err := dbusx.Get[[]dbus.ObjectPath](ctx, c.svc, secretbus.ServiceInterface, "Collections")
	if err != nil {
		return nil, fmt.Errorf("secrets: list the collections: %w", err)
	}
	props, err := c.getAll(ctx, paths, secretbus.CollectionInterface)
	if err != nil {
		return nil, err
	}
	out := make([]Collection, len(paths))
	for i, p := range paths {
		if out[i], err = parseCollection(p, props[i]); err != nil {
			return nil, fmt.Errorf("secrets: describe %s: %w", p, err)
		}
	}
	return out, nil
}

type Contents struct {
	Collection Collection
	Items      []Item
}

func (c *Client) Browse(ctx context.Context) ([]Contents, error) {
	collections, err := c.Collections(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Contents, len(collections))
	for i, collection := range collections {
		paths, err := c.Search(ctx, collection.Path)
		if err != nil {
			return nil, err
		}
		items, err := c.Describe(ctx, paths)
		if err != nil {
			return nil, err
		}
		out[i] = Contents{Collection: collection, Items: items}
	}
	return out, nil
}

func (it Item) Match(query string) bool {
	texts := []string{it.Label, string(it.Path)}
	for name, value := range it.Attributes {
		texts = append(texts, name+"="+value)
	}
	return strings.Contains(strings.ToLower(strings.Join(texts, "\n")), strings.ToLower(strings.TrimSpace(query)))
}

func parseCollection(path dbus.ObjectPath, props map[string]dbus.Variant) (Collection, error) {
	label, err := property[string](props, "Label")
	if err != nil {
		return Collection{}, err
	}
	locked, err := property[bool](props, "Locked")
	if err != nil {
		return Collection{}, err
	}
	items, err := property[[]dbus.ObjectPath](props, "Items")
	if err != nil {
		return Collection{}, err
	}
	return Collection{Path: path, Label: label, Locked: locked, Items: len(items)}, nil
}

// AddItem stores a new item in coll beside any with the same attributes,
// unlocking coll through a prompt when it is locked.
func (c *Client) AddItem(ctx context.Context, coll dbus.ObjectPath, it NewItem) error {
	return c.storeIn(ctx, coll, it, keepExisting)
}

// Search is every item of coll, locked or not.
func (c *Client) Search(ctx context.Context, coll dbus.ObjectPath) ([]dbus.ObjectPath, error) {
	var out []dbus.ObjectPath
	if err := c.conn.Object(secretbus.BusName, coll).CallWithContext(ctx, secretbus.CollectionInterface+".SearchItems", 0, map[string]string{}).Store(&out); err != nil {
		return nil, fmt.Errorf("secrets: search %s: %w", coll, err)
	}
	return out, nil
}

// Describe is the items' labels, attributes, times and lock state, their
// GetAll calls sent together and collected after.
func (c *Client) Describe(ctx context.Context, items []dbus.ObjectPath) ([]Item, error) {
	props, err := c.getAll(ctx, items, secretbus.ItemInterface)
	if err != nil {
		return nil, err
	}
	out := make([]Item, len(items))
	for i, p := range items {
		if out[i], err = parseItem(p, props[i]); err != nil {
			return nil, fmt.Errorf("secrets: describe %s: %w", p, err)
		}
	}
	return out, nil
}

func parseItem(path dbus.ObjectPath, props map[string]dbus.Variant) (Item, error) {
	it := Item{Path: path}
	var err error
	if it.Label, err = property[string](props, "Label"); err != nil {
		return Item{}, err
	}
	if it.Attributes, err = property[map[string]string](props, "Attributes"); err != nil {
		return Item{}, err
	}
	if it.Created, err = property[uint64](props, "Created"); err != nil {
		return Item{}, err
	}
	if it.Modified, err = property[uint64](props, "Modified"); err != nil {
		return Item{}, err
	}
	if it.Locked, err = property[bool](props, "Locked"); err != nil {
		return Item{}, err
	}
	return it, nil
}

// property is the property name among props as a T; a missing property,
// or one of another type, is an error.
func property[T any](props map[string]dbus.Variant, name string) (T, error) {
	v, ok := props[name]
	if !ok {
		var zero T
		return zero, fmt.Errorf("no %s property", name)
	}
	return variant[T](v, name)
}

// variant is v, the value named name, as a T.
func variant[T any](v dbus.Variant, name string) (T, error) {
	t, ok := v.Value().(T)
	if !ok {
		return t, fmt.Errorf("%s is of signature %s, not a %T", name, v.Signature(), t)
	}
	return t, nil
}

func (c *Client) getAll(ctx context.Context, paths []dbus.ObjectPath, iface string) ([]map[string]dbus.Variant, error) {
	calls := make([]*dbus.Call, len(paths))
	for i, p := range paths {
		calls[i] = c.conn.Object(secretbus.BusName, p).GoWithContext(ctx, dbusx.PropertiesInterface+".GetAll", 0, make(chan *dbus.Call, 1), iface)
	}
	out := make([]map[string]dbus.Variant, len(paths))
	for i, call := range calls {
		<-call.Done
		if err := call.Store(&out[i]); err != nil {
			return nil, fmt.Errorf("secrets: describe %s: %w", paths[i], err)
		}
	}
	return out, nil
}

// Secret is the item's secret, its collection unlocked through the
// provider's prompt when needed. The caller owns the returned bytes and
// should clear them when done.
func (c *Client) Secret(ctx context.Context, item dbus.ObjectPath) ([]byte, error) {
	var s secret
	if err := c.unlocking(ctx, item, func() error {
		return c.conn.Object(secretbus.BusName, item).CallWithContext(ctx, secretbus.ItemInterface+".GetSecret", 0, c.session).Store(&s)
	}); err != nil {
		return nil, fmt.Errorf("secrets: read %s: %w", item, err)
	}
	value, err := c.tr.Decode(s.Parameters, s.Value)
	clear(s.Value)
	if err != nil {
		return nil, fmt.Errorf("secrets: decrypt %s: %w", item, err)
	}
	return value, nil
}

// SetSecret replaces the item's secret.
func (c *Client) SetSecret(ctx context.Context, item dbus.ObjectPath, value []byte, contentType string) error {
	params, enc, err := c.tr.Encode(value)
	if err != nil {
		return fmt.Errorf("secrets: encrypt for %s: %w", item, err)
	}
	if err := c.conn.Object(secretbus.BusName, item).CallWithContext(ctx, secretbus.ItemInterface+".SetSecret", 0, secret{Session: c.session, Parameters: params, Value: enc, ContentType: contentType}).Err; err != nil {
		return fmt.Errorf("secrets: replace the secret of %s: %w", item, err)
	}
	return nil
}

// SetLabel renames the item.
func (c *Client) SetLabel(ctx context.Context, item dbus.ObjectPath, label string) error {
	if err := c.conn.Object(secretbus.BusName, item).CallWithContext(ctx, dbusx.PropertiesInterface+".Set", 0, secretbus.ItemInterface, "Label", dbus.MakeVariant(label)).Err; err != nil {
		return fmt.Errorf("secrets: rename %s: %w", item, err)
	}
	return nil
}

// Unlock unlocks objects (collections or items) through the provider's
// prompt when it needs one.
func (c *Client) Unlock(ctx context.Context, objects []dbus.ObjectPath) error {
	return c.withPrompt(ctx, "unlock", ".Unlock", objects)
}

func (c *Client) unlocking(ctx context.Context, item dbus.ObjectPath, call func() error) error {
	err := call()
	if refusal, ok := errors.AsType[dbus.Error](err); !ok || refusal.Name != secretbus.ErrIsLocked {
		return err
	}
	if err := c.Unlock(ctx, []dbus.ObjectPath{item}); err != nil {
		return err
	}
	return call()
}

// Lock locks objects.
func (c *Client) Lock(ctx context.Context, objects []dbus.ObjectPath) error {
	return c.withPrompt(ctx, "lock", ".Lock", objects)
}

func (c *Client) withPrompt(ctx context.Context, what, method string, objects []dbus.ObjectPath) error {
	var done []dbus.ObjectPath
	var prompt dbus.ObjectPath
	if err := c.svc.CallWithContext(ctx, secretbus.ServiceInterface+method, 0, objects).Store(&done, &prompt); err != nil {
		return fmt.Errorf("secrets: %s %v: %w", what, objects, err)
	}
	if prompt == secretbus.NoObject {
		return nil
	}
	if _, err := c.prompt(ctx, prompt); err != nil {
		return fmt.Errorf("secrets: %s %v: %w", what, objects, err)
	}
	return nil
}

// ChangeLock asks the provider for a new password for coll through its
// prompt (lys-secrets' extension of the service).
func (c *Client) ChangeLock(ctx context.Context, coll dbus.ObjectPath) error {
	var prompt dbus.ObjectPath
	if err := c.svc.CallWithContext(ctx, secretbus.ServiceInterface+".ChangeLock", 0, coll).Store(&prompt); err != nil {
		return fmt.Errorf("secrets: change the password of %s: %w", coll, err)
	}
	if prompt == secretbus.NoObject {
		return nil
	}
	if _, err := c.prompt(ctx, prompt); err != nil {
		return fmt.Errorf("secrets: change the password of %s: %w", coll, err)
	}
	return nil
}

// DeleteItem deletes the item, its collection unlocked through the
// provider's prompt when needed.
func (c *Client) DeleteItem(ctx context.Context, item dbus.ObjectPath) error {
	var prompt dbus.ObjectPath
	if err := c.unlocking(ctx, item, func() error {
		return c.conn.Object(secretbus.BusName, item).CallWithContext(ctx, secretbus.ItemInterface+".Delete", 0).Store(&prompt)
	}); err != nil {
		return fmt.Errorf("secrets: delete %s: %w", item, err)
	}
	if prompt == secretbus.NoObject {
		return nil
	}
	if _, err := c.prompt(ctx, prompt); err != nil {
		return fmt.Errorf("secrets: delete %s: %w", item, err)
	}
	return nil
}

// WatchItems runs changed, on the watch's goroutine, on every item
// created, changed or deleted in coll that the provider owning the
// Secret Service's name announces, until ctx ends or the watch is
// stopped. failed is told, on the same goroutine, of such an
// announcement that did not decode.
func (c *Client) WatchItems(ctx context.Context, coll dbus.ObjectPath, changed func(), failed func(error)) (*dbusx.Watch, error) {
	itemSignals := [...]dbusx.Signal[secretbus.ItemEvent]{secretbus.ItemCreated, secretbus.ItemDeleted, secretbus.ItemChanged}
	routes := make([]dbusx.Route, 0, len(itemSignals))
	for _, sig := range itemSignals {
		routes = append(routes, dbusx.On(sig, coll, func(secretbus.ItemEvent, dbus.Sequence) error {
			changed()
			return nil
		}))
	}
	w, err := dbusx.WatchSignals(ctx, c.conn, dbusx.FromOwner(secretbus.BusName), failed, routes...)
	if err != nil {
		return nil, fmt.Errorf("secrets: follow %s: %w", coll, err)
	}
	return w, nil
}
