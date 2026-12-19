package style

import (
	"encoding/binary"
	"math"
	"sort"
	"sync"
	"sync/atomic"
)

var styleIDs atomic.Uint64

// Table de-duplicates styles: two elements with the same parent style and the
// same winning declarations (the same Declaration values, in the same order)
// get the same *Style. Equal declarations under different parent styles are
// not merged, because values resolved against the parent (em, currentcolor,
// inheritance) would differ.
//
// A Table is safe for concurrent use. It keeps every style it has made until it
// is dropped, so give each document its own.
type Table struct {
	ctx *Context
	mu  sync.Mutex
	m   map[string]*Style
}

// NewTable returns an empty style table computing under ctx (nil for the
// defaults).
func NewTable(ctx *Context) *Table { return &Table{ctx: ctx, m: map[string]*Style{}} }

// Len reports how many distinct styles the table holds.
func (t *Table) Len() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.m)
}

// ComputeElement is Compute for an element whose attributes attr() can read
// and whose query containers the container units measure. The key of the
// shared style includes whatever the declarations read from the element:
// for attr(), the value of every attribute they name (a declaration that
// names its attribute through a substitution cannot be keyed, and its element
// gets a style of its own); for container units, the sizes of the containers.
func (t *Table) ComputeElement(parent *Style, decls []*Declaration, el *Element) *Style {
	if el != nil && (el.Attrs != nil && UsesAttr(decls) || el.Containers != nil && UsesContainers(decls)) {
		return t.computeKeyed(parent, decls, el)
	}
	return t.Compute(parent, decls)
}

// Compute returns the shared style for the parent and declarations, building it
// on first use. decls are in ascending precedence, as for the package-level
// Compute.
func (t *Table) Compute(parent *Style, decls []*Declaration) *Style {
	var small [256]byte
	key := small[:0]
	var pid uint64
	if parent != nil {
		pid = parent.id & (1<<56 - 1)
	}
	key = binary.LittleEndian.AppendUint64(key, pid)
	for _, d := range decls {
		key = binary.LittleEndian.AppendUint64(key, d.id)
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.m[string(key)]; ok {
		return s
	}
	s := Compute(t.ctx, parent, decls)
	t.m[string(key)] = s
	return s
}

// Registered returns the table's @property registrations, sorted by name.
func (t *Table) Registered() []*Registration {
	if t.ctx == nil {
		return nil
	}
	t.ctx.prep()
	out := make([]*Registration, len(t.ctx.names))
	for i, n := range t.ctx.names {
		out[i] = t.ctx.Registered[n]
	}
	return out
}

// Registration returns the registration of a custom property, or nil.
func (t *Table) Registration(name string) *Registration {
	if t.ctx == nil {
		return nil
	}
	return t.ctx.Registered[name]
}

func (t *Table) computeKeyed(parent *Style, decls []*Declaration, el *Element) *Style {
	var names []string
	for _, d := range decls {
		if d.attrDyn {
			return ComputeElement(t.ctx, parent, decls, el)
		}
		for _, n := range d.attrNames {
			dup := false
			for _, m := range names {
				dup = dup || m == n
			}
			if !dup {
				names = append(names, n)
			}
		}
	}
	sort.Strings(names)
	var key []byte
	var pid uint64
	if parent != nil {
		pid = parent.id & (1<<56 - 1)
	}
	key = binary.LittleEndian.AppendUint64(key, pid)
	for _, d := range decls {
		key = binary.LittleEndian.AppendUint64(key, d.id)
	}
	for _, n := range names {
		key = append(key, 0xff)
		key = append(key, n...)
		if v, ok := el.Attrs(n); ok {
			key = append(key, 1)
			key = binary.LittleEndian.AppendUint64(key, uint64(len(v)))
			key = append(key, v...)
		} else {
			key = append(key, 0)
		}
	}
	if el.Containers != nil && UsesContainers(decls) {
		key = append(key, 0xfe)
		for axis := CQWidth; axis <= CQBlock; axis++ {
			px, ok := el.Containers(axis)
			if !ok {
				key = append(key, 0)
				continue
			}
			key = append(key, 1)
			key = binary.LittleEndian.AppendUint64(key, math.Float64bits(px))
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if s, ok := t.m[string(key)]; ok {
		return s
	}
	s := ComputeElement(t.ctx, parent, decls, el)
	t.m[string(key)] = s
	return s
}
