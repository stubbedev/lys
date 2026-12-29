package itemsynctest

import (
	"maps"
	"slices"
	"strings"

	"github.com/stubbedev/lys/lib/itemsync"
)

// contentType is the media type of Fields.
const contentType = "text/x-fields"

// The fields the package gives a meaning of its own.
const (
	// UID is the identity of an item; no two items on a server have one.
	UID = "uid"
	// Stamped is what a server writes into an item, which says nothing.
	Stamped = "stamp"
)

// Fields is an item of named values.
type Fields map[string]string

// ParseFields reads what Content wrote.
func ParseFields(c itemsync.Content) Fields {
	f := Fields{}
	for line := range strings.Lines(c.Data) {
		k, v, _ := strings.Cut(strings.TrimRight(line, "\r\n"), "=")
		f[k] = v
	}
	return f
}

// Content is f as an item.
func (f Fields) Content() itemsync.Content {
	var b strings.Builder
	for _, k := range slices.Sorted(maps.Keys(f)) {
		b.WriteString(k + "=" + f[k] + "\n")
	}
	return itemsync.Content{Type: contentType, Data: b.String()}
}

// With is f with k at v.
func (f Fields) With(k, v string) Fields {
	out := maps.Clone(f)
	out[k] = v
	return out
}

// without is f without the field k.
func (f Fields) without(k string) Fields {
	out := maps.Clone(f)
	delete(out, k)
	return out
}

// Rules merge Fields field by field.
type Rules struct{}

// Same implements itemsync.Rules.
func (Rules) Same(a, b itemsync.Content) bool {
	return maps.Equal(ParseFields(a).without(Stamped), ParseFields(b).without(Stamped))
}

// Merge implements itemsync.Rules.
func (Rules) Merge(base, local, remote itemsync.Content) (itemsync.Content, bool) {
	was, ours, theirs := ParseFields(base), ParseFields(local), ParseFields(remote)
	out := maps.Clone(theirs)
	for k, v := range ours {
		switch {
		case v == was[k] || v == theirs[k] || k == Stamped:
		case theirs[k] != was[k]:
			return itemsync.Content{}, false
		default:
			out[k] = v
		}
	}
	return out.Content(), true
}

// Copy implements itemsync.Rules.
func (Rules) Copy(c itemsync.Content, id itemsync.ID) itemsync.Content {
	return ParseFields(c).With(UID, string(id)).Content()
}
