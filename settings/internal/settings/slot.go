package settings

import (
	"fmt"
	"log"
	"maps"
	"math"

	"github.com/stubbedev/lys/desktop/config"
)

// valuePlace is where a value lives: a config path, or a part of the
// value at one, an item of a list or a key of that. An editor reads and
// writes it through the slot of the type it edits.
type valuePlace interface {
	// get is the value held in the config's plain form (config.Plain), nil
	// for an unset one.
	get() (any, error)
	set(v any) error
	// unset clears an optional value (store.unset, or the item's key).
	unset() error
	// unread hears why the value held is not one its editor reads.
	unread(err error)
}

// partPlace is the place it embeds but for what the functions given
// answer in its stead.
type partPlace struct {
	valuePlace
	read  func() (any, error)
	write func(any) error
	drop  func() error
	say   func(error)
}

func (p partPlace) get() (any, error) {
	if p.read != nil {
		return p.read()
	}
	return p.valuePlace.get()
}

func (p partPlace) set(v any) error {
	if p.write != nil {
		return p.write(v)
	}
	return p.valuePlace.set(v)
}

func (p partPlace) unset() error {
	if p.drop != nil {
		return p.drop()
	}
	return p.valuePlace.unset()
}

func (p partPlace) unread(err error) {
	if p.say != nil {
		p.say(err)
		return
	}
	p.valuePlace.unread(err)
}

// defaultedPlace is the place it embeds reading absent while its value is
// unset.
type defaultedPlace struct {
	valuePlace
	absent any
}

func (p defaultedPlace) get() (any, error) {
	if v, err := p.valuePlace.get(); v != nil || err != nil {
		return v, err
	}
	return p.absent, nil
}

// holdsValue is whether a value is set at at.
func holdsValue(at valuePlace) bool {
	_, set := slotOf[any](at).held()
	return set
}

func logUnread(path string, err error) { log.Printf("settings: read %s: %v", path, err) }

// slot is a value an editor reads and writes as a T: what at holds,
// decoded, but for what the functions given answer in its stead.
type slot[T any] struct {
	at    valuePlace
	read  func() (v T, set bool, err error)
	write func(T) error
	drop  func() error
	say   func(error)
}

// lookup is the value held and whether one is set; an error for one that
// is no T.
func (s slot[T]) lookup() (v T, set bool, err error) {
	if s.read != nil {
		return s.read()
	}
	return decodedAt(s.at, decodeAs[T])
}

func (s slot[T]) set(v T) error {
	if s.write != nil {
		return s.write(v)
	}
	return s.at.set(plainOf(v))
}

// unset clears an optional value.
func (s slot[T]) unset() error {
	if s.drop != nil {
		return s.drop()
	}
	return s.at.unset()
}

// unread hears why the value held is not shown.
func (s slot[T]) unread(err error) {
	if s.say != nil {
		s.say(err)
		return
	}
	s.at.unread(err)
}

// decodedAt is what decode makes of the value at at, and whether one is
// set.
func decodedAt[T any](at valuePlace, decode func(any) (T, error)) (v T, set bool, err error) {
	raw, err := at.get()
	if raw == nil || err != nil {
		return v, false, err
	}
	v, err = decode(raw)
	return v, err == nil, err
}

// slotOf reads and writes at as a T: a bool, a number, a string, a list
// or map of the config tree, or one of the config's own types.
func slotOf[T any](at valuePlace) slot[T] { return slot[T]{at: at} }

// codedSlot reads what at holds through decode and writes what encode
// makes of a value.
func codedSlot[T any](at valuePlace, decode func(any) (T, error), encode func(T) any) slot[T] {
	return slot[T]{
		at:    at,
		read:  func() (T, bool, error) { return decodedAt(at, decode) },
		write: func(v T) error { return at.set(encode(v)) },
	}
}

// slotAt is the value at path of be as a T.
func slotAt[T any](be backend, path string) slot[T] { return slotOf[T](be.place(path)) }

// numberSlot reads and writes the number field of kind at at, rounding
// what it writes to an integer one.
func numberSlot(at valuePlace, kind config.FieldKind) slot[float64] {
	s := slotOf[float64](at)
	if kind == config.FieldInt {
		s.write = func(v float64) error { return at.set(int64(math.Round(v))) }
	}
	return s
}

// mapped is s read through to and written back through from.
func mapped[T, U any](s slot[T], to func(T) (U, error), from func(U) (T, error)) slot[U] {
	return slot[U]{
		at: s.at,
		read: func() (u U, set bool, err error) {
			v, set, err := s.lookup()
			if !set || err != nil {
				return u, false, err
			}
			u, err = to(v)
			return u, err == nil, err
		},
		write: func(u U) error {
			v, err := from(u)
			if err != nil {
				return err
			}
			return s.set(v)
		},
		drop: s.drop,
		say:  s.say,
	}
}

// or is s reading absent while its value is unset.
func (s slot[T]) or(absent T) slot[T] {
	out := s
	out.read = func() (T, bool, error) {
		v, set, err := s.lookup()
		if !set && err == nil {
			return absent, true, nil
		}
		return v, set, err
	}
	return out
}

// then is s running after each write, taken or refused.
func (s slot[T]) then(after func()) slot[T] {
	out := s
	out.write = func(v T) error {
		err := s.set(v)
		after()
		return err
	}
	out.drop = func() error {
		err := s.unset()
		after()
		return err
	}
	return out
}

// get is the value held, the zero T for an unset one.
func (s slot[T]) get() (T, error) {
	v, _, err := s.lookup()
	return v, err
}

// held is the value a control shows and whether there is one: none while
// it is unset, and for one that is no T, which unread hears.
func (s slot[T]) held() (T, bool) {
	v, set, err := s.lookup()
	if err != nil {
		s.unread(err)
	}
	return v, set
}

// shown is the value held, the zero T for none.
func (s slot[T]) shown() T {
	v, _ := s.held()
	return v
}

// refresher is a control showing a slot's value.
type refresher interface{ refresh() }

// commit writes the value c was set to. A refused one leaves c showing
// the value held, while its row says why.
func (s slot[T]) commit(c refresher, v T) { restoreOn(c, s.set(v)) }

// clear is commit of no value.
func (s slot[T]) clear(c refresher) { restoreOn(c, s.unset()) }

// change commits what next makes of the value held. One that cannot be
// read is left as it is.
func (s slot[T]) change(c refresher, next func(T) T) {
	v, err := s.get()
	if err != nil {
		s.unread(err)
		c.refresh()
		return
	}
	s.commit(c, next(v))
}

func restoreOn(c refresher, refused error) {
	if refused != nil {
		c.refresh()
	}
}

// heldSlot is a value get answers and set takes, always set and always a
// T.
func heldSlot[T any](get func() T, set func(T) error) slot[T] {
	return slot[T]{
		read:  func() (T, bool, error) { return get(), true, nil },
		write: set,
		drop:  func() error { return nil },
		say:   func(err error) { logUnread("a control's value", err) },
	}
}

// keptSlot is heldSlot of a value nothing refuses.
func keptSlot[T any](get func() T, set func(T)) slot[T] {
	return heldSlot(get, func(v T) error {
		set(v)
		return nil
	})
}

// readAs is decodeAs with an unset value read as the zero T.
func readAs[T any](v any) (T, error) {
	if v == nil {
		return *new(T), nil
	}
	return decodeAs[T](v)
}

// decodeAs is the plain value v as a T: a whole number is a float, a
// list of words its strings, one of the config's types what the config
// reads, and no other value stands in for another.
func decodeAs[T any](v any) (T, error) {
	if held, ok := v.(T); ok {
		return held, nil
	}
	var out T
	switch dst := any(&out).(type) {
	case config.Unmarshaler:
		if err := dst.UnmarshalConfig(v); err != nil {
			return *new(T), err
		}
	case *float64:
		n, ok := numeric(v)
		if !ok {
			return out, notA[T](v)
		}
		*dst = n
	case *[]string:
		words, err := decodeList[string](v)
		if err != nil {
			return out, err
		}
		*dst = words
	case *[]map[string]any:
		items, err := decodeList[map[string]any](v)
		if err != nil {
			return out, err
		}
		*dst = items
	case *int64:
		n, ok := v.(int)
		if !ok {
			return out, notA[T](v)
		}
		*dst = int64(n)
	default:
		return out, notA[T](v)
	}
	return out, nil
}

func decodeList[E any](v any) ([]E, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, notA[[]E](v)
	}
	out := make([]E, len(list))
	for i, raw := range list {
		item, err := decodeAs[E](raw)
		if err != nil {
			return nil, fmt.Errorf("item %d: %w", i+1, err)
		}
		out[i] = item
	}
	return out, nil
}

// textsOf is the map of texts at at.
func textsOf(at valuePlace) slot[map[string]string] {
	return codedSlot(at, decodeTexts, func(texts map[string]string) any {
		out := make(map[string]any, len(texts))
		for key, text := range texts {
			out[key] = text
		}
		return out
	})
}

func decodeTexts(v any) (map[string]string, error) {
	m, err := decodeAs[map[string]any](v)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(m))
	for key, raw := range m {
		if out[key], err = decodeAs[string](raw); err != nil {
			return nil, fmt.Errorf("%s: %w", key, err)
		}
	}
	return out, nil
}

// withText is texts, which may be nil, with text under key.
func withText(texts map[string]string, key, text string) map[string]string {
	out := make(map[string]string, len(texts)+1)
	maps.Copy(out, texts)
	out[key] = text
	return out
}

// notA is why v is not read as a T. It names no more of v than its type:
// a config holds secrets.
func notA[T any](v any) error { return fmt.Errorf("a %T, not a %T", v, *new(T)) }

// plainOf is v as the config holds it.
func plainOf[T any](v T) any {
	switch v := any(v).(type) {
	case config.Marshaler:
		return config.Encode(v)
	case []string:
		return plainList(v)
	case []map[string]any:
		return plainList(v)
	default:
		return v
	}
}

func plainList[E any](list []E) []any {
	out := make([]any, len(list))
	for i, item := range list {
		out[i] = item
	}
	return out
}
