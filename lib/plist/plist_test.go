package plist_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/stubbedev/lys/lib/plist"
	"github.com/stubbedev/lys/lib/plist/plisttest"
)

// sample is a dictionary of every kind of value a property list holds,
// a nested array and dictionary among them.
func sample() map[string]any {
	return map[string]any{
		"null": nil, "yes": true, "no": false, "count": int64(-7), "big": int64(1) << 40, "ratio": 0.25,
		"when": time.Date(2020, 5, 17, 12, 0, 0, 0, time.UTC), "bytes": []byte{1, 2, 3}, "ascii": "plain",
		"unicode": "Æble €", "uid": plisttest.UID(3), "list": []any{"a", int64(2), []any{true}},
		"inner": map[string]any{"deep": "value"},
	}
}

// A binary property list reads as its values, of every kind, nested.
func TestABinaryPropertyListReadsAsItsValues(t *testing.T) {
	v, err := plist.Parse(plisttest.Binary(sample()))
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("the top object is %T, want a dictionary", v)
	}
	want := sample()
	want["uid"] = plist.UID(3)
	for k, w := range want {
		if got := m[k]; !reflect.DeepEqual(got, w) {
			if g, ok := got.(time.Time); ok && g.Equal(w.(time.Time)) {
				continue
			}
			t.Errorf("%s reads %#v, want %#v", k, got, w)
		}
	}
}

// A property list of no header, cut short, of a reference past its
// objects, of a dictionary whose key is no string, or holding itself,
// is invalid.
func TestADamagedPropertyListIsInvalid(t *testing.T) {
	good := plisttest.Binary(map[string]any{"a": []any{"b"}})
	selfish := bytes.Clone(plisttest.Binary([]any{"x"}))
	selfish[9] = 0
	keyed := plisttest.Binary(map[string]any{"a": "b"})
	keyed = bytes.Replace(keyed, []byte{0x51, 'a'}, []byte{0x10, 'a'}, 1)
	far := bytes.Clone(good)
	binary.BigEndian.PutUint64(far[len(far)-16:], 99)
	for name, b := range map[string][]byte{
		"no header":    append([]byte("xplist00"), good[8:]...),
		"cut short":    good[:20],
		"far top":      far,
		"numeric key":  keyed,
		"holds itself": selfish,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := plist.Parse(b); !errors.Is(err, plist.ErrInvalid) {
				t.Errorf("it parses with %v, want invalid", err)
			}
		})
	}
}

// A property list, however damaged, parses or fails.
func FuzzParse(f *testing.F) {
	f.Add(plisttest.Binary(sample()))
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = plist.Parse(b)
	})
}
