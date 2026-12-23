package sni

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/stubbedev/lys/lib/dbusx"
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
	set  func(it *Item, v any, sizes []int)
}

var itemProperties = [propertyCount]itemProperty{
	propertyID:                  {"Id", func(it *Item, v any, _ []int) { it.ID = text(v) }},
	propertyTitle:               {"Title", func(it *Item, v any, _ []int) { it.Title = text(v) }},
	propertyCategory:            {"Category", func(it *Item, v any, _ []int) { it.Category = ParseCategory(text(v)) }},
	propertyStatus:              {"Status", func(it *Item, v any, _ []int) { it.Status = ParseStatus(text(v)) }},
	propertyItemIsMenu:          {"ItemIsMenu", func(it *Item, v any, _ []int) { it.ItemIsMenu, _ = v.(bool) }},
	propertyIconName:            {"IconName", func(it *Item, v any, _ []int) { it.IconName = text(v) }},
	propertyOverlayIconName:     {"OverlayIconName", func(it *Item, v any, _ []int) { it.OverlayIconName = text(v) }},
	propertyAttentionIconName:   {"AttentionIconName", func(it *Item, v any, _ []int) { it.AttentionName = text(v) }},
	propertyIconThemePath:       {"IconThemePath", func(it *Item, v any, _ []int) { it.IconThemePath = text(v) }},
	propertyMenu:                {"Menu", func(it *Item, v any, _ []int) { it.MenuPath = text(v) }},
	propertyIconPixmap:          {"IconPixmap", func(it *Item, v any, sizes []int) { it.IconPixmap = keepPixmaps(parsePixmaps(v), sizes) }},
	propertyOverlayIconPixmap:   {"OverlayIconPixmap", func(it *Item, v any, sizes []int) { it.OverlayIconPixmap = keepPixmaps(parsePixmaps(v), sizes) }},
	propertyAttentionIconPixmap: {"AttentionIconPixmap", func(it *Item, v any, sizes []int) { it.AttentionIconPixmap = keepPixmaps(parsePixmaps(v), sizes) }},
	propertyToolTip:             {"ToolTip", func(it *Item, v any, _ []int) { it.Tooltip = parseTooltip(v) }},
}

func text(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case dbus.ObjectPath:
		return string(s)
	}
	return ""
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
// sizes.
type itemReader struct {
	conn  *dbus.Conn
	sizes []int
}

// item reads the item at path on bus whole.
func (rd itemReader) item(ctx context.Context, bus, path string) (*Item, dbus.Sequence, error) {
	props, answered, err := readAll(ctx, rd.conn, bus, path)
	if err != nil {
		return nil, dbus.NoSequence, err
	}
	return itemFrom(bus, path, props, rd.sizes), answered, nil
}

// servedItem reads the item at path whole, as the orphan scan reads a
// name nothing has heard of: no more than an item answers its Id, and
// an object that answers none serves no item at all.
func (rd itemReader) servedItem(ctx context.Context, bus, path string) (*Item, dbus.Sequence, error) {
	props, answered, err := readAll(ctx, rd.conn, bus, path)
	if err != nil {
		return nil, dbus.NoSequence, err
	}
	if _, served := props[itemProperties[propertyID].name]; !served {
		return nil, dbus.NoSequence, fmt.Errorf("%s at %s serves no %s", bus, path, ItemIface)
	}
	return itemFrom(bus, path, props, rd.sizes), answered, nil
}

// readAll reads every property the object at path holds of the item
// interface.
func readAll(ctx context.Context, conn *dbus.Conn, bus, path string) (map[string]dbus.Variant, dbus.Sequence, error) {
	call := conn.Object(bus, dbus.ObjectPath(path)).CallWithContext(ctx, dbusx.PropertiesInterface+".GetAll", 0, ItemIface)
	var props map[string]dbus.Variant
	if err := call.Store(&props); err != nil {
		return nil, dbus.NoSequence, fmt.Errorf("%s.GetAll: %w", dbusx.PropertiesInterface, err)
	}
	return props, call.ResponseSequence, nil
}

// itemFrom is the item props describe.
func itemFrom(bus, path string, props map[string]dbus.Variant, sizes []int) *Item {
	it := &Item{Bus: bus, Path: path}
	for name, v := range props {
		if p, ok := propertyNamed(name); ok {
			itemProperties[p].set(it, v.Value(), sizes)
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
		ip := itemProperties[p]
		call := obj.CallWithContext(ctx, dbusx.PropertiesInterface+".Get", 0, ItemIface, ip.name)
		var v dbus.Variant
		if err := call.Store(&v); err != nil && !absent(err) {
			return rd.whole(ctx, base, fmt.Errorf("%s.Get %s: %w", dbusx.PropertiesInterface, ip.name, err))
		}
		if answered == dbus.NoSequence {
			answered = call.ResponseSequence
		}
		ip.set(it, v.Value(), rd.sizes)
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

func parsePixmaps(v any) []Pixmap {
	rows, ok := v.([][]any)
	if !ok {
		if anyRows, ok := v.([]any); ok {
			for _, r := range anyRows {
				if tuple, ok := r.([]any); ok {
					rows = append(rows, tuple)
				}
			}
		}
	}
	var out []Pixmap
	for _, tuple := range rows {
		if len(tuple) != 3 {
			continue
		}
		w, _ := tuple[0].(int32)
		hgt, _ := tuple[1].(int32)
		data, _ := tuple[2].([]byte)
		if w <= 0 || hgt <= 0 || int64(len(data)) < int64(w)*int64(hgt)*4 {
			continue
		}
		out = append(out, Pixmap{Width: w, Height: hgt, Data: data})
	}
	return out
}

func parseTooltip(v any) Tooltip {
	tuple, ok := v.([]any)
	if len(tuple) != 4 || !ok {
		return Tooltip{}
	}
	tip := Tooltip{}
	tip.IconName, _ = tuple[0].(string)
	tip.Title, _ = tuple[2].(string)
	tip.Description, _ = tuple[3].(string)
	return tip
}
