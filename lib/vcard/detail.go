package vcard

import (
	"slices"
	"strconv"
	"strings"

	"github.com/stubbedev/lys/lib/contentline"
	"github.com/stubbedev/lys/lib/urischeme"
)

// The types a detail may be of that address books share.
const (
	Home   = "home"
	Work   = "work"
	Mobile = "cell"
	Fax    = "fax"
)

// Tag is what one detail of several is for: its types, in small letters, the
// label somebody gave it, and whether it is the one to use first.
type Tag struct {
	Types     []string
	Label     string
	Preferred bool
}

func (t Tag) equal(u Tag) bool {
	return t.Label == u.Label && t.sorts(u)
}

// sorts reports the same types and preference.
func (t Tag) sorts(u Tag) bool { return t.Preferred == u.Preferred && slices.Equal(t.Types, u.Types) }

// Is reports a detail of type name.
func (t Tag) Is(name string) bool { return slices.Contains(t.Types, name) }

// Field is an email address, a phone number or a link.
type Field struct {
	Value string
	Tag
}

// Handle is a name to be written to by at a messaging service.
type Handle struct {
	// Service is the service as the card names it, or its URI's scheme.
	Service, Name string
	Tag
}

// Address is a postal address.
type Address struct {
	Box, Extended, Street, City, Region, Code, Country string
	Tag
}

func (a Address) parts() [7]string {
	return [...]string{a.Box, a.Extended, a.Street, a.City, a.Region, a.Code, a.Country}
}

// detail is one of several details as they are told apart and written: what it
// is, service and value, and what it is for.
type detail struct {
	service, value string
	tag            Tag
}

func (d detail) equal(e detail) bool {
	return d.service == e.service && d.value == e.value && d.tag.equal(e.tag)
}

// kind is a kind of detail: the properties that hold one, how its value is
// read from one, "" for none, and how it is written to one, new or not.
type kind struct {
	names func(property string) bool
	read  func(contentline.Line) (service, value string)
	write func(detail, contentline.Line) contentline.Line
}

func named(name string) func(string) bool { return func(n string) bool { return n == name } }

// schemed is a kind of detail that a card may write as text or as a URI of
// scheme.
func schemed(name, scheme string) kind {
	return kind{
		names: named(name),
		read:  func(l contentline.Line) (string, string) { return "", withoutScheme(textOf(l), scheme) },
		write: func(d detail, l contentline.Line) contentline.Line {
			l.Name, l.Value = name, contentline.Escape(d.value)
			return l.WithParam(contentline.ParamValue)
		},
	}
}

func withoutScheme(v, scheme string) string {
	rest, _ := urischeme.Cut(v, scheme)
	return strings.TrimSpace(rest)
}

func emails() kind { return schemed(propEmail, urischeme.Mailto) }
func phones() kind { return schemed(propPhone, urischeme.Tel) }

func links() kind {
	return kind{
		names: named(propLink),
		read:  func(l contentline.Line) (string, string) { return "", textOf(l) },
		write: func(d detail, l contentline.Line) contentline.Line {
			l.Name, l.Value = propLink, uriValue(d.value)
			return l
		},
	}
}

// uriValue is a URI as a value textOf reads.
func uriValue(uri string) string { return strings.ReplaceAll(uri, `\`, `\\`) }

func addresses() kind {
	return kind{
		names: named(propAddress),
		read: func(l contentline.Line) (string, string) {
			if a := addressOf(l.Value); a != (Address{}).parts() {
				return "", contentline.Join(a[:], ';')
			}
			return "", ""
		},
		write: func(d detail, l contentline.Line) contentline.Line {
			l.Name, l.Value = propAddress, d.value
			return l.WithParam(paramLabel)
		},
	}
}

func addressOf(value string) [7]string {
	var parts [7]string
	copy(parts[:], structured(value))
	return parts
}

// legacyHandles are the properties that held a handle of one service before
// IMPP did, and the service.
func legacyHandles() [11][2]string {
	return [...][2]string{
		{"X-JABBER", "Jabber"},
		{"X-AIM", "AIM"},
		{"X-ICQ", "ICQ"},
		{"X-MSN", "MSN"},
		{"X-YAHOO", "Yahoo"},
		{"X-SKYPE", "Skype"},
		{"X-SKYPE-USERNAME", "Skype"},
		{"X-GOOGLE-TALK", "GoogleTalk"},
		{"X-GTALK", "GoogleTalk"},
		{"X-GADUGADU", "GaduGadu"},
		{"X-QQ", "QQ"},
	}
}

func legacyService(property string) (string, bool) {
	for _, h := range legacyHandles() {
		if h[0] == property {
			return h[1], true
		}
	}
	return "", false
}

// anyScheme is the scheme Apple's address book gives a service it knows none
// of.
const anyScheme = "x-apple"

func handles() kind {
	return kind{
		names: func(name string) bool {
			_, legacy := legacyService(name)
			return legacy || name == propHandle
		},
		read: func(l contentline.Line) (string, string) {
			text := textOf(l)
			if service, ok := legacyService(l.Name); ok {
				return service, text
			}
			scheme, name, ok := strings.Cut(text, ":")
			if !ok {
				scheme, name = "", text
			}
			if service := l.Param(paramService); service != "" {
				scheme = service
			}
			return scheme, name
		},
		write: func(d detail, l contentline.Line) contentline.Line {
			if service, ok := legacyService(l.Name); ok && service == d.service {
				l.Value = contentline.Escape(d.value)
				return l
			}
			scheme := strings.ToLower(d.service)
			switch {
			case scheme == "":
				l.Name, l.Value = propHandle, uriValue(d.value)
				return l.WithParam(paramService)
			case strings.EqualFold(d.service, "Jabber") || strings.EqualFold(d.service, "GoogleTalk"):
				scheme = "xmpp"
			case !isScheme(scheme):
				scheme = anyScheme
			}
			l.Name, l.Value = propHandle, scheme+":"+uriValue(d.value)
			if d.service == scheme {
				return l.WithParam(paramService)
			}
			return l.WithParam(paramService, d.service)
		},
	}
}

// isScheme reports what may name a URI's scheme.
func isScheme(s string) bool {
	return s != "" && s[0] >= 'a' && s[0] <= 'z' && !strings.ContainsFunc(s, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && !strings.ContainsRune("+-.", r)
	})
}

// details are the details of kind k that c has, and where in its lines each is.
func details(c *contentline.Component, k kind) (list []detail, at []int) {
	for i, l := range c.Lines {
		if !k.names(l.Name) {
			continue
		}
		if service, value := k.read(l); value != "" {
			list, at = append(list, detail{service, value, tagOf(c, l)}), append(at, i)
		}
	}
	return list, at
}

func tagOf(c *contentline.Component, l contentline.Line) Tag {
	t := Tag{Label: labelOf(c, l.Group), Preferred: l.Param(paramPreferred) == valueMostPreferred}
	for name := range strings.SplitSeq(strings.ToLower(l.Param(contentline.ParamType)), ",") {
		switch name = strings.TrimSpace(name); name {
		case "":
		case typePreferred:
			t.Preferred = true
		default:
			t.Types = append(t.Types, name)
		}
	}
	return t
}

// labelOf is the label c gives what is in group, without the marks of one that
// is Apple's own.
func labelOf(c *contentline.Component, group string) string {
	i := labelLine(c, group)
	if i < 0 {
		return ""
	}
	label := textOf(c.Lines[i])
	if own, ok := strings.CutPrefix(label, appleLabelHead); ok {
		if own, ok = strings.CutSuffix(own, appleLabelTail); ok {
			return own
		}
	}
	return label
}

func labelLine(c *contentline.Component, group string) int {
	return slices.IndexFunc(c.Lines, func(l contentline.Line) bool {
		return group != "" && l.Name == propAppleLabel && strings.EqualFold(l.Group, group)
	})
}

// setLabel gives c's line at the label, in a group of its own where it is in
// none.
func setLabel(c *contentline.Component, at int, label string) {
	if i := labelLine(c, c.Lines[at].Group); i >= 0 {
		c.Lines[i].Value = contentline.Escape(label)
		return
	}
	if c.Lines[at].Group == "" {
		c.Lines[at].Group = freeGroup(c)
	}
	c.Lines = append(c.Lines, contentline.Line{Group: c.Lines[at].Group, Name: propAppleLabel, Value: contentline.Escape(label)})
}

func freeGroup(c *contentline.Component) string {
	for n := 1; ; n++ {
		group := "item" + strconv.Itoa(n)
		if !slices.ContainsFunc(c.Lines, func(l contentline.Line) bool { return strings.EqualFold(l.Group, group) }) {
			return group
		}
	}
}

// setTag gives l the types and the preference of t.
func (t Tag) setTag(l contentline.Line, version Version) contentline.Line {
	types := slices.Clone(t.Types)
	l = l.WithParam(paramPreferred)
	if t.Preferred && version == V4 {
		l = l.WithParam(paramPreferred, valueMostPreferred)
	} else if t.Preferred {
		types = append(types, typePreferred)
	}
	return l.WithParam(contentline.ParamType, types...)
}

// replace makes now c's details of kind k: one that c has by its own line, any
// other by the line of the one it is most likely of, so that what else that
// says is kept.
func (k kind) replace(c *contentline.Component, now []detail, version Version) {
	was, at := details(c, k)
	if slices.EqualFunc(was, now, detail.equal) {
		return
	}
	from := origins(was, now)
	lines := make([]contentline.Line, len(now))
	for i, d := range now {
		var before detail
		if from[i] >= 0 {
			lines[i], before = c.Lines[at[from[i]]], was[from[i]]
		}
		if d.service != before.service || d.value != before.value {
			lines[i] = k.write(d, lines[i])
		}
		if !d.tag.sorts(before.tag) {
			lines[i] = d.tag.setTag(lines[i], version)
		}
	}
	var gone []string
	for i, j := range at {
		if !slices.Contains(from, i) {
			gone = append(gone, c.Lines[j].Group)
		}
	}
	for i, j := range place(c, at, from, lines) {
		label := now[i].tag.Label
		if label == labelOf(c, c.Lines[j].Group) {
			continue
		}
		if label != "" {
			setLabel(c, j, label)
			continue
		}
		c.Lines[labelLine(c, c.Lines[j].Group)] = contentline.Line{}
	}
	c.Lines = slices.DeleteFunc(c.Lines, func(l contentline.Line) bool { return l.Name == "" && l.Value == "" })
	for _, group := range gone {
		forgetGroup(c, group)
	}
}

// place puts lines in c in place of those at at, and returns where each is: as
// many as come from one of those where they are, in the order given, and a new
// one after the one before it.
func place(c *contentline.Component, at, from []int, lines []contentline.Line) []int {
	var slots []int
	for i, j := range at {
		if slices.Contains(from, i) {
			slots = append(slots, j)
		}
	}
	out := make([]contentline.Line, 0, len(c.Lines)+len(lines))
	placed := make([]int, 0, len(lines))
	put := func() {
		out, placed = append(out, lines[len(placed)]), append(placed, len(out))
	}
	fresh := func() {
		for len(placed) < len(lines) && from[len(placed)] < 0 {
			put()
		}
	}
	for j, l := range c.Lines {
		switch {
		case slices.Contains(slots, j):
			fresh()
			put()
			if j == slots[len(slots)-1] {
				fresh()
			}
		case !slices.Contains(at, j):
			out = append(out, l)
		}
	}
	fresh()
	c.Lines = out
	return placed
}

// origins are which of was each of now is, -1 for none: the same, else one of
// the same value, else the first nobody is.
func origins(was, now []detail) []int {
	from := make([]int, len(now))
	for i := range from {
		from[i] = -1
	}
	taken := make([]bool, len(was))
	for _, alike := range [...]func(a, b detail) bool{
		detail.equal,
		func(a, b detail) bool { return a.service == b.service && a.value == b.value },
		func(detail, detail) bool { return true },
	} {
		for i, d := range now {
			if from[i] >= 0 {
				continue
			}
			for j, w := range was {
				if !taken[j] && alike(w, d) {
					from[i], taken[j] = j, true
					break
				}
			}
		}
	}
	return from
}

// forgetGroup takes away what c says of group, once it has nothing else in it.
func forgetGroup(c *contentline.Component, group string) {
	about := func(l contentline.Line) bool {
		return group != "" && strings.EqualFold(l.Group, group) && (l.Name == propAppleLabel || l.Name == propAppleCountry)
	}
	if !slices.ContainsFunc(c.Lines, func(l contentline.Line) bool { return strings.EqualFold(l.Group, group) && !about(l) }) {
		c.Lines = slices.DeleteFunc(c.Lines, about)
	}
}
