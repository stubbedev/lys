package sni

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
	"github.com/stubbedev/lys/lib/statusnotifier"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/third_party/godbus/prop"
)

type property uint8

const (
	propertyID property = iota
	propertyTitle
	propertyCategory
	propertyStatus
	propertyItemIsMenu
	propertyIconName
	propertyOverlayIconName
	propertyAttentionIconName
	propertyIconThemePath
	propertyMenu
	propertyIconPixmap
	propertyOverlayIconPixmap
	propertyAttentionIconPixmap
	propertyToolTip
	propertyCount
)

type properties uint16

const everyProperty properties = 1<<propertyCount - 1

func (p property) only() properties { return 1 << p }

type itemProperty struct {
	name string
	// set takes the property's value v, the zero Variant for one the item
	// does not have. What v holds of the wrong type is an error and leaves
	// the property as if the item did not have it.
	set func(it *Item, v dbus.Variant, sizes []int) error
}

var itemProperties = [propertyCount]itemProperty{
	propertyID:    {"Id", func(it *Item, v dbus.Variant, _ []int) (err error) { it.ID, err = textOf(v); return err }},
	propertyTitle: {"Title", func(it *Item, v dbus.Variant, _ []int) (err error) { it.Title, err = textOf(v); return err }},
	propertyCategory: {"Category", func(it *Item, v dbus.Variant, _ []int) error {
		category, err := textOf(v)
		it.Category = ParseCategory(category)
		return err
	}},
	propertyStatus: {"Status", func(it *Item, v dbus.Variant, _ []int) error {
		status, err := textOf(v)
		it.Status = ParseStatus(status)
		return err
	}},
	propertyItemIsMenu:        {"ItemIsMenu", func(it *Item, v dbus.Variant, _ []int) (err error) { it.ItemIsMenu, err = valueOf[bool](v); return err }},
	propertyIconName:          {"IconName", func(it *Item, v dbus.Variant, _ []int) (err error) { it.IconName, err = textOf(v); return err }},
	propertyOverlayIconName:   {"OverlayIconName", func(it *Item, v dbus.Variant, _ []int) (err error) { it.OverlayIconName, err = textOf(v); return err }},
	propertyAttentionIconName: {"AttentionIconName", func(it *Item, v dbus.Variant, _ []int) (err error) { it.AttentionName, err = textOf(v); return err }},
	propertyIconThemePath:     {"IconThemePath", func(it *Item, v dbus.Variant, _ []int) (err error) { it.IconThemePath, err = textOf(v); return err }},
	propertyMenu:              {"Menu", func(it *Item, v dbus.Variant, _ []int) (err error) { it.MenuPath, err = textOf(v); return err }},
	propertyIconPixmap: {"IconPixmap", func(it *Item, v dbus.Variant, sizes []int) (err error) {
		it.IconPixmap, err = pixmapsOf(v, sizes)
		return err
	}},
	propertyOverlayIconPixmap: {"OverlayIconPixmap", func(it *Item, v dbus.Variant, sizes []int) (err error) {
		it.OverlayIconPixmap, err = pixmapsOf(v, sizes)
		return err
	}},
	propertyAttentionIconPixmap: {"AttentionIconPixmap", func(it *Item, v dbus.Variant, sizes []int) (err error) {
		it.AttentionIconPixmap, err = pixmapsOf(v, sizes)
		return err
	}},
	propertyToolTip: {"ToolTip", func(it *Item, v dbus.Variant, _ []int) (err error) { it.Tooltip, err = tooltipOf(v); return err }},
}

func valueOf[T any](v dbus.Variant) (T, error) {
	if v.Value() == nil {
		var absent T
		return absent, nil
	}
	return dbusx.VariantAs[T](v)
}

// textOf is a text property, which items send as an object path as well.
func textOf(v dbus.Variant) (string, error) {
	if path, ok := v.Value().(dbus.ObjectPath); ok {
		return string(path), nil
	}
	return valueOf[string](v)
}

// pixmapsOf is an a(iiay) property's pixmaps that sizes keep, their data
// the message's: dbus.Store copies it byte by byte. A malformed one is left
// out and an error beside the rest.
func pixmapsOf(v dbus.Variant, sizes []int) ([]Pixmap, error) {
	if v.Value() == nil {
		return nil, nil
	}
	rows, ok := v.Value().([][]any)
	if !ok {
		return nil, fmt.Errorf("the value is a %T of signature %s, not pixmaps a(iiay)", v.Value(), v.Signature())
	}
	pixmaps := make([]Pixmap, 0, len(rows))
	var errs []error
	for _, row := range rows {
		p, err := readPixmap(row)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		pixmaps = append(pixmaps, p)
	}
	return keepPixmaps(pixmaps, sizes), errors.Join(errs...)
}

func readPixmap(row []any) (Pixmap, error) {
	if len(row) != 3 {
		return Pixmap{}, fmt.Errorf("a pixmap of %d fields, not 3", len(row))
	}
	width, okWidth := row[0].(int32)
	height, okHeight := row[1].(int32)
	data, okData := row[2].([]byte)
	switch {
	case !okWidth || !okHeight || !okData:
		return Pixmap{}, fmt.Errorf("a pixmap of (%T, %T, %T), not (iiay)", row[0], row[1], row[2])
	case width <= 0 || height <= 0 || int64(len(data)) < int64(width)*int64(height)*4:
		return Pixmap{}, fmt.Errorf("a %dx%d pixmap of %d bytes", width, height, len(data))
	}
	return Pixmap{Width: width, Height: height, Data: data}, nil
}

// tooltipOf is a (sa(iiay)ss) property without its pixmaps.
func tooltipOf(v dbus.Variant) (Tooltip, error) {
	if v.Value() == nil {
		return Tooltip{}, nil
	}
	if fields, ok := v.Value().([]any); ok && len(fields) == 4 {
		icon, okIcon := fields[0].(string)
		title, okTitle := fields[2].(string)
		description, okDescription := fields[3].(string)
		if okIcon && okTitle && okDescription {
			return Tooltip{IconName: icon, Title: title, Description: description}, nil
		}
	}
	return Tooltip{}, fmt.Errorf("the value is a %T of signature %s, not a tooltip (sa(iiay)ss)", v.Value(), v.Signature())
}

func propertyNamed(name string) (property, bool) {
	for p, ip := range itemProperties {
		if ip.name == name {
			return property(p), true
		}
	}
	return 0, false
}

func (ps properties) named(names ...string) properties {
	for _, name := range names {
		if p, ok := propertyNamed(name); ok {
			ps |= p.only()
		}
	}
	return ps
}

func (ps properties) each(yield func(property) bool) {
	for p := range propertyCount {
		if ps&p.only() != 0 && !yield(p) {
			return
		}
	}
}

func signalProperties(member string) properties {
	switch member {
	case "NewTitle":
		return propertyTitle.only()
	case "NewToolTip":
		return propertyToolTip.only()
	case "NewStatus":
		return propertyStatus.only()
	case "NewIcon":
		return propertyIconName.only() | propertyIconPixmap.only()
	case "NewOverlayIcon":
		return propertyOverlayIconName.only() | propertyOverlayIconPixmap.only()
	case "NewAttentionIcon":
		return propertyAttentionIconName.only() | propertyAttentionIconPixmap.only()
	case "NewIconThemePath":
		return propertyIconThemePath.only()
	case "NewMenu":
		return propertyMenu.only()
	}
	return everyProperty
}

func changedProperties(c dbusx.ChangedProperties) properties {
	var ps properties
	for name := range c.Changed {
		ps = ps.named(name)
	}
	return ps.named(c.Invalidated...)
}

// itemReader reads items over conn, their icons' pixmaps decoded at
// sizes. refused hears of each property an item holds a bad value in,
// which the item is read without.
type itemReader struct {
	conn    *dbus.Conn
	sizes   []int
	refused func(error)
}

func (rd itemReader) set(it *Item, p property, v dbus.Variant) {
	ip := itemProperties[p]
	if err := ip.set(it, v, rd.sizes); err != nil {
		rd.refused(fmt.Errorf("the %s of the item %s: %w", ip.name, it.Key(), err))
	}
}

// item reads the item at path on bus whole.
func (rd itemReader) item(ctx context.Context, bus, path string) (*Item, dbus.Sequence, error) {
	props, answered, err := dbusx.GetAllAsOf(ctx, rd.conn.Object(bus, dbus.ObjectPath(path)), statusnotifier.ItemInterface)
	if err != nil {
		return nil, dbus.NoSequence, err
	}
	return rd.itemFrom(bus, path, props), answered, nil
}

// servedItem reads the item at path whole, as the orphan scan reads a
// name nothing has heard of: no more than an item answers its Id, and
// an object that answers none serves no item at all.
func (rd itemReader) servedItem(ctx context.Context, bus, path string) (*Item, dbus.Sequence, error) {
	props, answered, err := dbusx.GetAllAsOf(ctx, rd.conn.Object(bus, dbus.ObjectPath(path)), statusnotifier.ItemInterface)
	if err != nil {
		return nil, dbus.NoSequence, err
	}
	if _, served := props[itemProperties[propertyID].name]; !served {
		return nil, dbus.NoSequence, fmt.Errorf("%s at %s serves no %s", bus, path, statusnotifier.ItemInterface)
	}
	return rd.itemFrom(bus, path, props), answered, nil
}

// itemFrom is the item props describe.
func (rd itemReader) itemFrom(bus, path string, props map[string]dbus.Variant) *Item {
	it := &Item{Bus: bus, Path: path}
	for name, v := range props {
		if p, ok := propertyNamed(name); ok {
			rd.set(it, p, v)
		}
	}
	return it
}

// properties reads the wanted properties of the item over base.
func (rd itemReader) properties(ctx context.Context, base Item, want properties) (it *Item, answered dbus.Sequence, err error) {
	if want == everyProperty {
		return rd.item(ctx, base.Bus, base.Path)
	}
	obj := rd.conn.Object(base.Bus, dbus.ObjectPath(base.Path))
	it = &base
	answered = dbus.NoSequence
	for p := range want.each {
		name := itemProperties[p].name
		call := obj.CallWithContext(ctx, dbusx.MethodGet, 0, statusnotifier.ItemInterface, name)
		var v dbus.Variant
		if err := call.Store(&v); err != nil && !absent(err) {
			return rd.whole(ctx, base, fmt.Errorf("%s.Get %s: %w", dbusx.PropertiesInterface, name, err))
		}
		if answered == dbus.NoSequence {
			answered = call.ResponseSequence
		}
		rd.set(it, p, v)
	}
	return it, answered, nil
}

// whole reads the item through GetAll after one of its properties
// failed to read on its own: Electron's items fail a Get of a property
// they leave out of GetAll with org.freedesktop.DBus.Error.Failed
// rather than UnknownProperty. Both failures are reported when GetAll
// fails too.
func (rd itemReader) whole(ctx context.Context, base Item, getErr error) (*Item, dbus.Sequence, error) {
	it, answered, err := rd.item(ctx, base.Bus, base.Path)
	if err != nil {
		return nil, dbus.NoSequence, errors.Join(getErr, err)
	}
	return it, answered, nil
}

var absentPropertyErrors = []string{dbusx.NameUnknownProperty, dbusx.NameInvalidArgs, prop.ErrPropNotFound.Name}

func absent(err error) bool {
	derr, ok := errors.AsType[dbus.Error](err)
	return ok && slices.Contains(absentPropertyErrors, derr.Name)
}
