package config

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/envref"
)

// node is somewhere in the tree of a config: its dot path, the type of its
// value, nil below what the config describes, and whether what it holds is
// secret, as it may be under a key that its section does not know.
type node struct {
	path   string
	typ    reflect.Type
	secret bool
}

func nodeAt(path string) node {
	n := node{typ: typeOf[Config]()}
	if path == "" {
		return n
	}
	for key := range strings.SplitSeq(path, ".") {
		n = n.at(key)
	}
	return n
}

// at is the entry key of n.
func (n node) at(key string) node {
	below := node{path: joinPath(n.path, key), typ: n.elem(), secret: n.secret}
	t := n.described()
	if t == nil || t.Kind() != reflect.Struct {
		return below
	}
	for _, f := range fieldsOf(t) {
		if slices.Contains(f.lookupKeys(), key) {
			below.typ, below.secret = f.typ, n.secret || f.secret
			return below
		}
	}
	below.secret = true
	return below
}

// item is the element at index i of n, a list.
func (n node) item(i int) node {
	return node{path: itemPath(n.path, i), typ: n.elem(), secret: n.secret}
}

func itemPath(path string, i int) string { return path + "[" + strconv.Itoa(i) + "]" }

// described is the type that says what is below n, nil for none.
func (n node) described() reflect.Type {
	t := n.typ
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || closed(t) {
		return nil
	}
	return t
}

func (n node) elem() reflect.Type {
	t := n.described()
	if t == nil || t.Kind() != reflect.Map && t.Kind() != reflect.Slice {
		return nil
	}
	return t.Elem()
}

// replaceSecrets is v, the value at n, with what replace has for each secret
// in it.
func (n node) replaceSecrets(v any, replace func(at node, secret any) any) any {
	switch t := v.(type) {
	case nil:
		return nil
	case *table:
		out := newTable()
		for _, key := range t.keys {
			out.set(key, n.at(key).replaceSecrets(t.vals[key], replace))
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for _, key := range slices.Sorted(maps.Keys(t)) {
			out[key] = n.at(key).replaceSecrets(t[key], replace)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, child := range t {
			out[i] = n.item(i).replaceSecrets(child, replace)
		}
		return out
	}
	if !n.secret {
		return v
	}
	return replace(n, v)
}

// MaskedSecret stands for a secret of the config where nobody asked for one.
const MaskedSecret = "(hidden)"

// masked is v, the value at n, to show where nobody asked for a secret: one
// written into the config is hidden, and the name of an environment variable
// that holds it is not.
func (n node) masked(v any) any {
	return n.replaceSecrets(v, func(_ node, secret any) any {
		if text, ok := secret.(string); ok {
			return maskedText(text)
		}
		return MaskedSecret
	})
}

func maskedText(secret string) string {
	if secret == "" || envref.Alone(secret) || formerReference.Get().MatchString(secret) {
		return secret
	}
	return MaskedSecret
}

var errMaskedSecret = errors.New(MaskedSecret + " stands for the secret that is set")

// refuseMask keeps v, to be set at n, from putting the mask it was read with in
// the place of a secret.
func (n node) refuseMask(v any) error {
	var err error
	n.replaceSecrets(v, func(at node, secret any) any {
		switch {
		case err != nil || secret != MaskedSecret:
		case at.path == n.path:
			err = fmt.Errorf("%w; leave it out to keep that one", errMaskedSecret)
		default:
			err = fmt.Errorf("%w at %s; write that one, as %s is replaced as a whole", errMaskedSecret, at.path, n.path)
		}
		return secret
	})
	return err
}
