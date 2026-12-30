package style

import (
	"encoding/binary"
	"hash/maphash"
	"math"
	"slices"
	"strings"
)

// sheetVar is one custom-property declaration or define of a sheet:
// its name and value.
type sheetVar struct {
	name string
	val  []token
}

// noteVar records a custom-property or define value, which the shape of
// the sheet leaves out.
func (p *parser) noteVar(name string, val []token) {
	if len(val) == 0 {
		return
	}
	p.sheet.vars = append(p.sheet.vars, sheetVar{name: name, val: val})
}

var shapeSeed = maphash.MakeSeed()

// shape hashes the tokens of a sheet outside the values of its vars: what it
// is besides them.
type shape struct{ maphash.Hash }

func newShape() *shape {
	var h shape
	h.SetSeed(shapeSeed)
	return &h
}

// add hashes ts, whose vars are in source order.
func (h *shape) add(ts []token, vars []sheetVar) {
	var num [8]byte
	for _, t := range ts {
		for len(vars) > 0 && t.pos >= vars[0].val[len(vars[0].val)-1].end {
			vars = vars[1:]
		}
		if len(vars) > 0 && t.pos >= vars[0].val[0].pos {
			continue
		}
		_ = h.WriteByte(byte(t.kind))
		_, _ = h.WriteString(t.s)
		binary.LittleEndian.PutUint64(num[:], math.Float64bits(t.num))
		_, _ = h.Write(num[:])
	}
}

// VariablesChanged reports whether next differs from prev in the values
// of custom properties and defines alone, and which of them changed.
func VariablesChanged(prev, next *Sheet) (changed []string, ok bool) {
	if prev == nil || next == nil || !prev.shaped || !next.shaped || prev.shape != next.shape || len(prev.vars) != len(next.vars) {
		return nil, false
	}
	for i := range next.vars {
		a, b := &prev.vars[i], &next.vars[i]
		if a.name != b.name {
			return nil, false
		}
		if !sameTokens(a.val, b.val) && !slices.Contains(changed, b.name) {
			changed = append(changed, b.name)
		}
	}
	return changed, true
}

// sameTokens compares two values token by token, wherever they lie in
// their sources.
func sameTokens(a, b []token) bool {
	return slices.EqualFunc(a, b, func(x, y token) bool { return x.kind == y.kind && x.s == y.s && x.num == y.num })
}

// VarBloom is a set of variable names folded into 64 bits: a name's
// bit may be another's, so it tells a node that reads none of a set
// apart, never one that reads one.
type VarBloom uint64

// AllVars is the bloom every name is in.
const AllVars = ^VarBloom(0)

// SystemColorsVar stands for the system colors (Canvas, Highlight,
// ...) among the variables a compute reads: the theme's palette sets
// them, as a stylesheet sets its variables.
var SystemColorsVar = varBit("system colors")

func varBit(name string) VarBloom {
	h := uint64(14695981039346656037)
	for i := range len(name) {
		h ^= uint64(name[i])
		h *= 1099511628211
	}
	return 1 << (h % 64)
}

// Reads reports whether a node reading b may read one of o.
func (b VarBloom) Reads(o VarBloom) bool { return b&o != 0 }

// VariablesReading is the bloom of changed and of every variable of
// layers whose value reads one of them, transitively: what a node
// reading none of it keeps through a change of changed's values.
func VariablesReading(layers []Layer, changed []string) VarBloom {
	set := slices.Clone(changed)
	for grew := true; grew; {
		grew = false
		for _, l := range layers {
			if l.Sheet == nil {
				continue
			}
			for _, v := range l.Sheet.vars {
				if !slices.Contains(set, v.name) && readsAny(v.val, set) {
					set = append(set, v.name)
					grew = true
				}
			}
		}
	}
	var b VarBloom
	for _, name := range set {
		b |= varBit(name)
	}
	return b
}

// readsAny reports a var() reference in ts to one of names.
func readsAny(ts []token, names []string) bool {
	for i := range ts {
		if ts[i].kind == tkIdent && strings.HasPrefix(ts[i].s, "--") && slices.Contains(names, ts[i].s) {
			return true
		}
	}
	return false
}

// VarReads is the bloom of the variables the last Compute (and the
// ComputePseudo after it) read or declared: what a node must restyle
// for when one of them changes.
func (sc *Scratch) VarReads() VarBloom { return sc.reads }
