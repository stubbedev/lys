package restsync

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strings"

	"github.com/stubbedev/lys/lib/itemsync"
)

// Props are properties of a resource by name, each ready to be written as
// JSON.
type Props map[string]any

// Field is a thing that an item of type E says, and the properties a
// resource of type R says it with. An item says more than its Fields: the
// rest is what the server has no place for.
type Field[E, R any] struct {
	// Write are the properties for what an item says, always the same
	// ones. It fails for what the server cannot be told.
	Write func(E) (Props, error)
	// ReadOnly is a field that is read but never sent: the server alone
	// decides on it.
	ReadOnly bool
	// Read has an item say what a resource does, and leaves alone what
	// the server has no place for.
	Read func(*E, R) error
}

// Fields are all that both sides can say.
type Fields[E, R any] []Field[E, R]

// All are the properties for e, but for those that have no value.
func (f Fields[E, R]) All(e E) (Props, error) {
	out := Props{}
	for _, one := range f {
		if one.ReadOnly {
			continue
		}
		props, err := one.Write(e)
		if err != nil {
			return nil, Refused(err)
		}
		maps.Copy(out, props)
	}
	maps.DeleteFunc(out, func(_ string, value any) bool { return value == nil })
	return out, nil
}

// Refused is a change that the server cannot be told, for the reason err.
func Refused(err error) error { return fmt.Errorf("%w: %w", itemsync.ErrRefused, err) }

// Read has e say what r does.
func (f Fields[E, R]) Read(e *E, r R) error {
	for _, one := range f {
		if err := one.Read(e, r); err != nil {
			return err
		}
	}
	return nil
}

// Changed are the properties for the fields that now says otherwise than
// was.
func (f Fields[E, R]) Changed(was, now E) (Props, error) {
	out := Props{}
	for _, one := range f {
		if one.ReadOnly {
			continue
		}
		props, same, err := one.differ(was, now)
		if err != nil {
			return nil, Refused(err)
		}
		if !same {
			maps.Copy(out, props)
		}
	}
	return out, nil
}

// differ are the properties for what now says, and whether was says the
// same. What was could not be told does not.
func (f Field[E, R]) differ(was, now E) (props Props, same bool, err error) {
	if props, err = f.Write(now); err != nil {
		return nil, false, err
	}
	before, err := f.Write(was)
	return props, err == nil && reflect.DeepEqual(before, props), nil
}

// Adopt has kept say what got does, where a resource made of both would not
// be the same, and reports whether there was any such field.
func (f Fields[E, R]) Adopt(kept *E, got E) (changed bool, err error) {
	for _, one := range f {
		props, same, err := one.differ(*kept, got)
		if err != nil {
			return false, err
		}
		if same {
			continue
		}
		var r R
		text, err := json.Marshal(props)
		if err != nil {
			return false, err
		}
		if err := json.Unmarshal(text, &r); err != nil {
			return false, err
		}
		if err := one.Read(kept, r); err != nil {
			return false, err
		}
		changed = true
	}
	return changed, nil
}

// Plain is a text without what a server makes of the ends of its lines.
func Plain(text string) string {
	return strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), " \n")
}

// Text is a Field that is one text in the property name.
func Text[E, R any](name string, of func(*E) *string, from func(R) string) Field[E, R] {
	return Field[E, R]{
		Write: func(e E) (Props, error) { return Props{name: Plain(*of(&e))}, nil },
		Read: func(e *E, r R) error {
			*of(e) = Plain(from(r))
			return nil
		},
	}
}

// Codec is the Shape of items that are one E and one R each.
type Codec[E, R any] struct {
	Fields Fields[E, R]
	// New is an item that says nothing yet but which it is.
	New func(R) E
	// Parse and Format read and write content.
	Parse  func(itemsync.Content) (E, error)
	Format func(E) (itemsync.Content, error)
}

// Item reads a resource.
func (c Codec[E, R]) Item(resource json.RawMessage) (E, error) {
	var r R
	var none E
	if err := json.Unmarshal(resource, &r); err != nil {
		return none, err
	}
	e := c.New(r)
	if err := c.Fields.Read(&e, r); err != nil {
		return none, err
	}
	return e, nil
}

// Read implements Shape.
func (c Codec[E, R]) Read(resource json.RawMessage) (itemsync.Content, error) {
	e, err := c.Item(resource)
	if err != nil {
		return itemsync.Content{}, err
	}
	return c.Format(e)
}

// Write implements Shape.
func (c Codec[E, R]) Write(content itemsync.Content) (Props, error) {
	e, err := c.Parse(content)
	if err != nil {
		return nil, Refused(err)
	}
	return c.Fields.All(e)
}

// Change implements Shape.
func (c Codec[E, R]) Change(resource json.RawMessage, content itemsync.Content) (Props, error) {
	was, err := c.Item(resource)
	if err != nil {
		return nil, err
	}
	now, err := c.Parse(content)
	if err != nil {
		return nil, Refused(err)
	}
	return c.Fields.Changed(was, now)
}

// Whole implements Shape.
func (c Codec[E, R]) Whole(kept, got itemsync.Content) (whole itemsync.Content, owed bool) {
	return Whole(kept, got, c.Parse, c.Fields.Adopt, c.Format), false
}

// Whole is kept, which parse reads and format writes, once adopt had it say
// what got does. What does not read is as the server has it.
func Whole[E any](
	kept, got itemsync.Content, parse func(itemsync.Content) (E, error), adopt func(kept *E, got E) (changed bool, err error),
	format func(E) (itemsync.Content, error),
) itemsync.Content {
	was, err := parse(kept)
	if err != nil {
		return got
	}
	now, err := parse(got)
	if err != nil {
		return got
	}
	changed, err := adopt(&was, now)
	if err != nil {
		return got
	}
	if !changed {
		return kept
	}
	whole, err := format(was)
	if err != nil {
		return got
	}
	return whole
}
