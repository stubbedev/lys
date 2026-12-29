package contentline

import (
	"cmp"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// Sort is how a line, or a component, meets another version of itself.
type Sort uint8

const (
	// Single is what a component says once: two changes of it exclude each
	// other.
	Single Sort = iota
	// Several is what it says any number of times, each a thing of its own
	// that its value names.
	Several
	// Listed is Several whose values are between commas.
	Listed
	// About is what is said of the other lines of its group.
	About
	// Noise is what programs write for themselves: a change of it is no
	// change, and one there already stays.
	Noise
	// Clock is Noise that only ever grows, a counter or a moment.
	Clock
)

// Grammar is what a format's lines and components mean to a merge.
type Grammar interface {
	// Line is what l belongs to: lines of one part are changed as one. The
	// part of a line that stands alone is its name.
	Line(l Line) (part string, sort Sort)
	// Component is the name of c among those beside it, "" for one that
	// only what it holds tells from others, and Noise or Single.
	Component(c *Component) (key string, sort Sort)
	// Excludes reports that what local and remote made of the file base
	// excludes each other in a way that their lines do not show.
	Excludes(base, local, remote *Component) bool
}

// SameFile reports files that say the same, as Same does. One too large
// to be read is only the same as itself.
func SameFile(a, b string, g Grammar) bool {
	if a == b {
		return true
	}
	files, ok := parseAll(a, b)
	return ok && Same(files[0], files[1], g)
}

// MergeFile is what local and remote made of the file base together, as
// Merge has it.
func MergeFile(base, local, remote string, g Grammar) (string, bool) {
	files, ok := parseAll(base, local, remote)
	if !ok || g.Excludes(files[0], files[1], files[2]) {
		return "", false
	}
	merged, ok := Merge(files[0], files[1], files[2], g)
	if !ok {
		return "", false
	}
	return string(merged.Encode()), true
}

func parseAll(files ...string) ([]*Component, bool) {
	out := make([]*Component, len(files))
	for i, f := range files {
		root, _, err := ParseKept([]byte(f))
		if err != nil {
			return nil, false
		}
		out[i] = root
	}
	return out, true
}

// Same reports components that say the same, whatever the order and the
// noise in them.
func Same(a, b *Component, g Grammar) bool { return bodyOf(a, g).said() == bodyOf(b, g).said() }

// Merge is what local and remote made of base together, false when they
// changed the same thing to different ends. What only remote changed, and
// what neither did, is as remote has it.
func Merge(base, local, remote *Component, g Grammar) (*Component, bool) {
	m := merge{g: g}
	return m.component(base, local, remote)
}

// clause is a line with the lines About it.
type clause struct {
	part  string
	sort  Sort
	key   string
	line  Line
	about []Line
}

// body is a component's clauses in order and its components by key.
type body struct {
	name    string
	clauses []clause
	// parts are the clauses by the part they are of.
	parts   map[string][]clause
	keys    []string
	kids    map[string]*body
	comps   map[string]*Component
	sorts   map[string]Sort
	unnamed map[string]bool
	// says is what said found.
	says string
}

func bodyOf(c *Component, g Grammar) *body {
	b := &body{name: c.Name, parts: map[string][]clause{}, kids: map[string]*body{}, comps: map[string]*Component{}, sorts: map[string]Sort{}, unnamed: map[string]bool{}}
	first := map[string]int{}
	var about []Line
	for _, l := range c.Lines {
		part, sort := g.Line(l)
		if sort == About && l.Group != "" {
			about = append(about, l)
			continue
		}
		if _, ok := first[strings.ToLower(l.Group)]; !ok && l.Group != "" {
			first[strings.ToLower(l.Group)] = len(b.clauses)
		}
		b.clauses = append(b.clauses, clause{part: part, sort: sort, line: l})
	}
	for _, l := range about {
		if at, ok := first[strings.ToLower(l.Group)]; ok {
			b.clauses[at].about = append(b.clauses[at].about, l)
			continue
		}
		b.clauses = append(b.clauses, clause{part: l.Name, sort: Several, line: l})
	}
	for _, c := range b.clauses {
		b.parts[c.part] = append(b.parts[c.part], c)
	}
	keys := counter{}
	for _, k := range c.Kids {
		key, sort := g.Component(k)
		kid := bodyOf(k, g)
		unnamed := key == ""
		if unnamed {
			key = kid.said()
		}
		key = keys.next(k.Name + "\n" + key)
		b.keys = append(b.keys, key)
		b.kids[key], b.comps[key], b.sorts[key], b.unnamed[key] = kid, k, sort, unnamed
	}
	return b
}

// counter tells things of one name apart.
type counter map[string]int

// next is name with how often there was one before.
func (c counter) next(name string) string {
	n := c[name]
	c[name]++
	return strconv.Itoa(n) + " " + name
}

// free is name, or the first of name2, name3 and so on that is not taken.
func free(name string, taken func(string) bool) string {
	out := name
	for i := 2; taken(out); i++ {
		out = name + strconv.Itoa(i)
	}
	return out
}

// said is what b says: two bodies that say the same have one.
func (b *body) said() string {
	if b.says != "" {
		return b.says
	}
	var parts []string
	for _, c := range split(b.clauses) {
		if c.sort != Noise && c.sort != Clock {
			parts = append(parts, c.said())
		}
	}
	for key, kid := range b.kids {
		if b.sorts[key] != Noise {
			parts = append(parts, kid.said())
		}
	}
	slices.Sort(parts)
	var out strings.Builder
	for _, p := range append(parts, b.name) {
		out.WriteString(strconv.Itoa(len(p)) + ":" + p)
	}
	b.says = out.String()
	return b.says
}

// said is what c says, but for the name of its group.
func (c clause) said() string {
	lines := []string{saidLine(c.line)}
	for _, l := range c.about {
		lines = append(lines, saidLine(l))
	}
	slices.Sort(lines[1:])
	return strings.Join(lines, "\r")
}

// saidLine is what l says: the order of its parameters and of its types,
// their case, and a type that is what a value is anyway are none of it.
func saidLine(l Line) string {
	var b strings.Builder
	b.WriteString(l.Name)
	params := paramsOf(l)
	for _, name := range slices.Sorted(maps.Keys(params)) {
		b.WriteString(";" + name + "=" + strconv.Quote(params[name]))
	}
	return b.String() + ":" + strings.ReplaceAll(l.Value, `\N`, `\n`)
}

// paramsOf are the parameters of l that say something, by name.
func paramsOf(l Line) map[string]string {
	out := map[string]string{}
	for _, p := range l.Params {
		value := l.Param(p.Name)
		switch p.Name {
		case ParamType:
			types := strings.Split(strings.ToLower(value), ",")
			slices.Sort(types)
			value = strings.Join(slices.Compact(types), ",")
		case ParamValue:
			value = strings.ToUpper(value)
			if value == "TEXT" || value == "DATE-TIME" {
				continue
			}
		}
		out[p.Name] = value
	}
	return out
}

// split has each value of a Listed clause in a clause of its own, and
// every clause its key.
func split(clauses []clause) []clause {
	out := make([]clause, 0, len(clauses))
	keys := counter{}
	add := func(c clause) {
		c.key = keys.next(c.line.Name + ":" + strings.ToLower(c.line.Value))
		out = append(out, c)
	}
	for _, c := range clauses {
		if c.sort != Listed {
			add(c)
			continue
		}
		for _, value := range Split(c.line.Value, ',') {
			one := c
			one.line.Value = Escape(value)
			add(one)
		}
	}
	return out
}

// joined has the values of a Listed part that follow each other in one
// line again.
func joined(clauses []clause) []clause {
	var out []clause
	for _, c := range clauses {
		if len(out) > 0 {
			last := &out[len(out)-1]
			value := last.line.Value
			last.line.Value = c.line.Value
			same := last.line.Equal(c.line) && len(last.about)+len(c.about) == 0
			last.line.Value = value
			if same {
				last.line.Value += "," + c.line.Value
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// sameClauses reports clauses that say the same in any order.
func sameClauses(a, b []clause) bool {
	said := func(clauses []clause) []string {
		var out []string
		for _, c := range split(clauses) {
			out = append(out, c.said())
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(said(a), said(b))
}

type merge struct{ g Grammar }

func (m merge) component(base, local, remote *Component) (*Component, bool) {
	b, l, r := bodyOf(base, m.g), bodyOf(local, m.g), bodyOf(remote, m.g)
	kids, ok := m.kids(b, l, r)
	if !ok {
		return nil, false
	}
	chosen := map[string][]clause{}
	order := make([]string, 0, len(r.clauses))
	for _, c := range slices.Concat(r.clauses, l.clauses) {
		if _, done := chosen[c.part]; done {
			continue
		}
		clauses, ok := part(c.sort, b.parts[c.part], l.parts[c.part], r.parts[c.part])
		if !ok {
			return nil, false
		}
		chosen[c.part] = clauses
		order = append(order, c.part)
	}
	return &Component{Name: remote.Name, Lines: lines(r, order, chosen), Kids: kids, begin: remote.begin, end: remote.end, brk: remote.brk}, true
}

// lines are the clauses chosen for each part: where remote has the part's
// lines, or at the end. A group of local that remote gave its name to
// another is given a new one.
func lines(remote *body, order []string, chosen map[string][]clause) []Line {
	theirs := map[string]bool{}
	for _, c := range remote.clauses {
		theirs[strings.ToLower(c.line.Group)] = true
	}
	renamed := map[string]string{"": ""}
	var out []Line
	for _, name := range order {
		own := map[string]bool{}
		for _, c := range remote.parts[name] {
			own[c.said()+strings.ToLower(c.line.Group)] = true
		}
		for _, c := range chosen[name] {
			group := strings.ToLower(c.line.Group)
			if !own[c.said()+group] {
				if _, ok := renamed[group]; !ok {
					renamed[group] = free(c.line.Group, func(name string) bool { return theirs[strings.ToLower(name)] })
					theirs[strings.ToLower(renamed[group])] = true
				}
				c.line.Group = renamed[group]
			}
			out = append(out, c.line)
			for _, l := range c.about {
				l.Group = c.line.Group
				out = append(out, l)
			}
		}
	}
	return out
}

// part is what became of a part that was base on both sides.
func part(sort Sort, base, local, remote []clause) ([]clause, bool) {
	switch {
	case sort == Noise:
		if len(remote) == 0 {
			return local, true
		}
		return remote, true
	case sort == Clock:
		return slices.MaxFunc([][]clause{remote, local}, compareClocks), true
	case sameClauses(local, base) || sameClauses(local, remote):
		return remote, true
	case sameClauses(remote, base):
		return local, true
	case sort == Single:
		return nil, false
	}
	out, ok := several(split(base), split(local), split(remote))
	if sort == Listed {
		out = joined(out)
	}
	return out, ok
}

// compareClocks compares counters, the longer of which is the greater,
// and moments, which are all as long.
func compareClocks(a, b []clause) int {
	if len(a) == 0 || len(b) == 0 {
		return cmp.Compare(len(a), len(b))
	}
	x, y := a[0].line.Value, b[0].line.Value
	return cmp.Or(cmp.Compare(len(x), len(y)), cmp.Compare(x, y))
}

func byKey(clauses []clause) map[string]clause {
	out := make(map[string]clause, len(clauses))
	for _, c := range clauses {
		out[c.key] = c
	}
	return out
}

func several(base, local, remote []clause) ([]clause, bool) {
	b, l, r := byKey(base), byKey(local), byKey(remote)
	if replaced(b, l, r) {
		return nil, false
	}
	var out []clause
	for _, theirs := range remote {
		was, before := b[theirs.key]
		ours, here := l[theirs.key]
		switch {
		case here:
			c, ok := mergeClause(was, ours, theirs)
			if !ok {
				return nil, false
			}
			out = append(out, c)
		case !before:
			out = append(out, theirs)
		case was.said() != theirs.said():
			return nil, false
		}
	}
	for _, ours := range local {
		if _, there := r[ours.key]; there {
			continue
		}
		was, before := b[ours.key]
		switch {
		case !before:
			out = append(out, ours)
		case was.said() != ours.said():
			return nil, false
		}
	}
	return out, true
}

// replaced reports that both sides put another thing in the place of one:
// each took it away and added something the other did not.
func replaced[T any](base, local, remote map[string]T) bool {
	adds := func(side, other map[string]T) bool {
		for key := range side {
			_, before := base[key]
			_, there := other[key]
			if !before && !there {
				return true
			}
		}
		return false
	}
	for key := range base {
		_, here := local[key]
		_, there := remote[key]
		if !here && !there {
			return adds(local, remote) && adds(remote, local)
		}
	}
	return false
}

// mergeClause merges two versions of the clause was, whose values differ in
// case at most, by its parameters.
func mergeClause(was, local, remote clause) (clause, bool) {
	if local.said() == was.said() || local.said() == remote.said() {
		return remote, true
	}
	if remote.said() == was.said() {
		local.line.Group = remote.line.Group
		return local, true
	}
	if (clause{about: local.about}).said() != (clause{about: remote.about}).said() {
		return clause{}, false
	}
	if value := local.line.Value; value != was.line.Value {
		if remote.line.Value != was.line.Value && remote.line.Value != value {
			return clause{}, false
		}
		remote.line.Value = value
	}
	before, ours, theirs := paramsOf(was.line), paramsOf(local.line), paramsOf(remote.line)
	names := maps.Clone(before)
	maps.Copy(names, ours)
	for name := range names {
		switch {
		case ours[name] == before[name] || ours[name] == theirs[name]:
		case theirs[name] != before[name]:
			return clause{}, false
		default:
			var values []string
			for _, p := range local.line.Params {
				if p.Name == name {
					values = append(values, p.Values...)
				}
			}
			remote.line = remote.line.WithParam(name, values...)
		}
	}
	return remote, true
}

// kids are the components both sides made of those of base.
func (m merge) kids(b, l, r *body) ([]*Component, bool) {
	unnamed := func(side *body) map[string]*body {
		return maps.Collect(func(yield func(string, *body) bool) {
			for key, kid := range side.kids {
				if side.unnamed[key] && !yield(key, kid) {
					return
				}
			}
		})
	}
	if replaced(unnamed(b), unnamed(l), unnamed(r)) {
		return nil, false
	}
	var out []*Component
	for _, key := range r.keys {
		was, ours, theirs := b.kids[key], l.kids[key], r.kids[key]
		switch {
		case r.sorts[key] == Noise || ours == nil && was == nil:
			out = append(out, r.comps[key])
		case ours == nil:
			if was.said() != theirs.said() {
				return nil, false
			}
		case was == nil:
			if ours.said() != theirs.said() {
				return nil, false
			}
			out = append(out, r.comps[key])
		default:
			kid, ok := m.component(b.comps[key], l.comps[key], r.comps[key])
			if !ok {
				return nil, false
			}
			out = append(out, kid)
		}
	}
	for _, key := range l.keys {
		if r.kids[key] != nil {
			continue
		}
		switch was := b.kids[key]; {
		case l.sorts[key] == Noise || was == nil:
			out = append(out, l.comps[key])
		case was.said() != l.kids[key].said():
			return nil, false
		}
	}
	return out, true
}
