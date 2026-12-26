package dbus

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

type (
	level  uint8
	handle string
)

func TestStoreKeepsTheValueInAnotherType(t *testing.T) {
	for name, c := range map[string]struct {
		sent any
		into any
		want any
	}{
		"a wider integer":               {int16(-3), new(int64), int64(-3)},
		"a narrower integer":            {uint32(255), new(byte), byte(255)},
		"the largest of the other sign": {uint32(math.MaxInt32), new(int32), int32(math.MaxInt32)},
		"a named integer":               {byte(2), new(level), level(2)},
		"a named string":                {"x", new(handle), handle("x")},
		"a path as text":                {ObjectPath("/a"), new(string), "/a"},
		"a double":                      {2.5, new(float64), 2.5},
		"a boolean":                     {true, new(bool), true},
		"a descriptor":                  {UnixFD(7), new(UnixFD), UnixFD(7)},
		"an integer as anything":        {int32(1), new(any), int32(1)},
		"integers in an array":          {[]int32{1, 2}, new([]uint32), []uint32{1, 2}},
		"integers in a dict":            {map[uint32]int32{1: 2}, new(map[level]int64), map[level]int64{1: 2}},
		"integers in a struct": {[]any{int32(1), "x"}, new(struct {
			N uint32
			S string
		}), struct {
			N uint32
			S string
		}{1, "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Store([]any{c.sent}, c.into); err != nil {
				t.Fatal(err)
			}
			if got := reflect.ValueOf(c.into).Elem().Interface(); !reflect.DeepEqual(got, c.want) {
				t.Errorf("%v was stored as %v, want %v", c.sent, got, c.want)
			}
		})
	}
}

func TestStoreMakesNoOtherValue(t *testing.T) {
	const mismatch, overflow = "type mismatch", "does not fit"
	for name, c := range map[string]struct {
		sent any
		into any
		want string
	}{
		"an integer as text":               {int32(1), new(string), mismatch},
		"an integer as a path":             {uint32('/'), new(ObjectPath), mismatch},
		"text as its bytes":                {"x", new([]byte), mismatch},
		"a double as an integer":           {2.5, new(int32), mismatch},
		"an integer as a double":           {int64(math.MaxInt64), new(float64), mismatch},
		"an integer as a descriptor":       {int32(1), new(UnixFD), mismatch},
		"an index as its descriptor":       {UnixFDIndex(0), new(UnixFD), mismatch},
		"a descriptor as an integer":       {UnixFD(7), new(int32), mismatch},
		"too large an integer":             {uint32(256), new(byte), overflow},
		"an integer past the sign":         {uint32(math.MaxUint32), new(int32), overflow},
		"an unsigned one past any sign":    {uint64(math.MaxUint64), new(int64), overflow},
		"a negative integer unsigned":      {int32(-1), new(uint32), overflow},
		"a negative one in more bits":      {int32(-1), new(uint64), overflow},
		"too small an integer":             {int32(math.MinInt32), new(int16), overflow},
		"a variant's integer as text":      {MakeVariant(int32(1)), new(string), mismatch},
		"integers in an array as text":     {[]int32{1}, new([]string), mismatch},
		"no integers in an array as text":  {[]int32{}, new([]string), mismatch},
		"integers in an array too large":   {[]int32{1, 256}, new([]uint8), overflow},
		"integers in an array as files":    {[]int32{1}, new([]UnixFD), mismatch},
		"integers in a dict as text":       {map[string]int32{"a": 1}, new(map[string]string), mismatch},
		"integers keying a dict as text":   {map[int32]string{1: "a"}, new(map[string]string), mismatch},
		"integers keying a dict too large": {map[uint32]string{1: "a", 257: "b"}, new(map[byte]string), overflow},
		"an integer in a struct as text":   {[]any{int32(1)}, new(struct{ S string }), mismatch},
	} {
		t.Run(name, func(t *testing.T) {
			err := Store([]any{c.sent}, c.into)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%v into %T gave %v and %v, want a %q error", c.sent, c.into, reflect.ValueOf(c.into).Elem(), err, c.want)
			}
		})
	}
}
