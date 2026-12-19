package style

import (
	"reflect"
	"sort"
	"strings"

	"github.com/stubbedev/lys/lib/third_party/onehtml/internal/css"
)

// Custom properties and var() (CSS Custom Properties 1). Custom properties
// inherit. A style holds the computed values of every custom property visible
// on its element in one map, shared with the parent's when the element declares
// none. A name missing from the map holds the guaranteed-invalid value.

type customSet struct {
	vals map[string]string
}

// Custom returns the computed value of a custom property ("--name"), or "" when
// it is unset or invalid.
func (s *Style) Custom(name string) string {
	if s.customs == nil {
		return ""
	}
	return s.customs.vals[name]
}

// CustomNames returns the names of the custom properties that have a value, sorted.
func (s *Style) CustomNames() []string {
	if s.customs == nil {
		return nil
	}
	out := make([]string, 0, len(s.customs.vals))
	for n := range s.customs.vals {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

type customNode struct {
	name string
	e    *hentry
	idx  int32
	deps []int
}

// initCustoms computes the element's custom properties. Dependencies between
// them form a graph; strongly connected components of more than one property
// (or one referring to itself) are cycles and are invalid (Variables 1 §2.2).
// Tarjan's algorithm runs on an explicit stack and emits a component only after
// everything it depends on, which is the order values are substituted in.
func (s *Style) initCustoms() {
	var inherited map[string]string
	if s.parent != nil && s.parent.customs != nil {
		inherited = s.parent.customs.vals
	}
	registered := s.ctx != nil && len(s.ctx.Registered) > 0
	if registered {
		inherited = s.ctx.inheritable(inherited)
	}
	if len(s.lastCustom) == 0 && registered {
		if s.parent != nil && s.parent.customs != nil && sameMap(inherited, s.parent.customs.vals) {
			s.customs = s.parent.customs
			return
		}
		vals := make(map[string]string, len(inherited))
		for k, v := range inherited {
			vals[k] = v
		}
		s.applyRegistrations(vals, inherited)
		s.customs = &customSet{vals}
		return
	}
	if len(s.lastCustom) == 0 {
		s.customs = nil
		if s.parent != nil {
			s.customs = s.parent.customs
		}
		return
	}
	vals := make(map[string]string, len(inherited)+len(s.lastCustom))
	for k, v := range inherited {
		vals[k] = v
	}
	names := make([]string, 0, len(s.lastCustom))
	for n := range s.lastCustom {
		names = append(names, n)
	}
	sort.Strings(names)
	var nodes []customNode
	index := map[string]int{}
	for _, n := range names {
		r := s.resolveHist(s.lastCustom[n], true, false)
		switch r.kind {
		case resInitial:
			delete(vals, n)
		case resValue:
			index[n] = len(nodes)
			nodes = append(nodes, customNode{name: n, e: r.e, idx: r.idx})
			// Until its own turn comes the name holds nothing: a fallback
			// that reaches it early must not see the inherited value.
			delete(vals, n)
		}
	}
	depBudget := Limits.MaxStyleSubstituted
	for i := range nodes {
		v := nodes[i].e.v
		for j := v.lo; j < v.hi; j++ {
			if v.t.Kind(j) != css.Function || !asciiEq(v.t.Value(j), "var") {
				continue
			}
			// Only the name is a dependency: what a fallback refers to does not
			// make a cycle, because the fallback runs only when the name has no
			// value (Variables 1 §2.2, §3.1).
			lo, hi := v.t.Inner(j)
			env := substEnv{st: s, budget: &depBudget}
			if name, _ := env.varName(v.t, lo, hi); name != "" {
				if k, ok := index[name]; ok {
					nodes[i].deps = append(nodes[i].deps, k)
				}
			}
			j = v.t.Next(j) - 1
		}
	}
	budget := Limits.MaxStyleSubstituted
	env := substEnv{vars: vals, budget: &budget, st: s}
	for _, comp := range sccs(nodes) {
		cyclic := len(comp) > 1
		if !cyclic {
			for _, d := range nodes[comp[0]].deps {
				if d == comp[0] {
					cyclic = true
				}
			}
		}
		for _, k := range comp {
			n := &nodes[k]
			if cyclic {
				continue
			}
			s.setCustom(vals, inherited, n, &env)
		}
	}
	if registered {
		s.applyRegistrations(vals, inherited)
	}
	s.customs = &customSet{vals}
}

// sameMap reports whether two maps are the same map (nothing was dropped).
func sameMap(a, b map[string]string) bool {
	return reflect.ValueOf(a).Pointer() == reflect.ValueOf(b).Pointer()
}

// setCustom computes one custom property from its winning declaration. A
// substitution may leave a CSS-wide keyword (a var() fallback can be one), which
// then acts as if it had been declared (Cascade 5 §7.3).
func (s *Style) setCustom(vals, inherited map[string]string, n *customNode, env *substEnv) {
	e := n.e
	for steps := 0; steps <= len(s.hist); steps++ {
		text, ok := substitute(e.v.t, e.v.lo, e.v.hi, env)
		if !ok {
			delete(vals, n.name)
			return
		}
		text = strings.TrimSpace(text)
		kw := wideNone
		if v, ok := textValue(text); ok {
			kw = v.kw
		}
		switch kw {
		case wideNone:
			vals[n.name] = text
			return
		case wideInitial:
			delete(vals, n.name)
			return
		case wideInherit, wideUnset:
			if v, ok := inherited[n.name]; ok {
				vals[n.name] = v
			} else {
				delete(vals, n.name)
			}
			return
		}
		// revert, revert-layer: take what a lower level gave.
		r := s.resolveHist(s.revertTarget(e, kw == wideRevertLayer), true, false)
		switch r.kind {
		case resValue:
			e = r.e
		case resInherit:
			if v, ok := inherited[n.name]; ok {
				vals[n.name] = v
			} else {
				delete(vals, n.name)
			}
			return
		default:
			delete(vals, n.name)
			return
		}
	}
	delete(vals, n.name)
}

// sccs returns the strongly connected components of the graph, dependencies
// first (Tarjan, iterative).
func sccs(nodes []customNode) [][]int {
	n := len(nodes)
	idx := make([]int, n)
	low := make([]int, n)
	on := make([]bool, n)
	for i := range idx {
		idx[i] = -1
	}
	var out [][]int
	var stack []int
	counter := 0
	type frame struct{ v, next int }
	for root := 0; root < n; root++ {
		if idx[root] >= 0 {
			continue
		}
		work := []frame{{root, 0}}
		idx[root], low[root] = counter, counter
		counter++
		stack = append(stack, root)
		on[root] = true
		for len(work) > 0 {
			f := &work[len(work)-1]
			v := f.v
			if f.next < len(nodes[v].deps) {
				w := nodes[v].deps[f.next]
				f.next++
				if idx[w] < 0 {
					idx[w], low[w] = counter, counter
					counter++
					stack = append(stack, w)
					on[w] = true
					work = append(work, frame{w, 0})
				} else if on[w] && idx[w] < low[v] {
					low[v] = idx[w]
				}
				continue
			}
			if low[v] == idx[v] {
				var comp []int
				for {
					w := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					on[w] = false
					comp = append(comp, w)
					if w == v {
						break
					}
				}
				out = append(out, comp)
			}
			work = work[:len(work)-1]
			if len(work) > 0 {
				p := work[len(work)-1].v
				if low[v] < low[p] {
					low[p] = low[v]
				}
			}
		}
	}
	return out
}

// InvalidDeclarations returns the declarations that won the cascade for the
// element and are invalid at computed-value time (Variables 1 section 3.1,
// Properties and Values 1 section 2.3): a var() whose value does not fit the
// property, a shorthand that does not expand once substituted, a custom
// property that refers to nothing or whose value does not fit its registered
// syntax. Each declaration is listed once, in the order of the property table,
// then of custom property names. The property then behaves as unset.
func (s *Style) InvalidDeclarations() []*Declaration {
	var out []*Declaration
	seen := map[*Declaration]bool{}
	add := func(d *Declaration) {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, p := range s.DeclaredProps() {
		r := s.resolve(p)
		if r.kind != resValue {
			continue
		}
		if _, ok := s.finalString(p, r.e); !ok {
			add(r.e.d)
		}
	}
	names := make([]string, 0, len(s.lastCustom))
	for n := range s.lastCustom {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		r := s.resolveHist(s.lastCustom[n], true, false)
		if r.kind != resValue {
			continue
		}
		valid := true
		if s.badCustom[n] {
			valid = false
		} else if s.customs == nil {
			valid = false
		} else if _, ok := s.customs.vals[n]; !ok {
			valid = false
		}
		if !valid {
			add(r.e.d)
		}
	}
	return out
}
