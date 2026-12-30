package cli

import (
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/internal/markdown"
	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/lib/jsontype"
)

// Reference is the reference of p as Markdown pages for the manual, by file
// name: an index, and a page for each noun. They link to each other under
// base, which ends in a slash.
func Reference(p Program, base string) map[string][]byte {
	s := &session{Program: p}
	root := s.tree(nil)
	pages := make(map[string][]byte, len(p.Nouns)+1)
	pages["index.md"] = s.referenceIndex(s.rootPage(root), base)
	for _, noun := range p.Nouns {
		pages[noun.Name+".md"] = s.referencePage(noun, s.documented(root, noun))
	}
	return pages
}

func (s *session) referenceIndex(top page, base string) []byte {
	d := markdown.New("Reference", "Reference")
	d.Paragraph("Every command of " + markdown.Code(s.Name) + ", from the declarations its help is made of.")
	d.Shell(top.usage)
	for _, section := range top.sections {
		d.Heading(section.title)
		table(d, []string{"Name", "Meaning"}, section.entries, func(e entry) []string {
			if s.isNoun(e.name) {
				return []string{markdown.Link(markdown.Code(e.name), base+e.name), markdown.Text(e.help)}
			}
			return []string{markdown.Code(e.name), markdown.Text(e.help)}
		})
	}
	return d.End()
}

func (s *session) referencePage(noun op.Noun, operations []documented) []byte {
	d := markdown.New(noun.Name, s.Name+" "+noun.Name)
	d.Paragraph(markdown.Text(noun.Summary.In(s.Words)) + ".")
	if help := s.compatHelp(noun); help != "" {
		d.Paragraph(markdown.Text(help))
	}
	for _, o := range operations {
		d.Heading(o.Verb)
		d.Paragraph(markdown.Text(o.page.summary) + ". " + s.effect(o.Operation))
		d.Shell(o.page.usage)
		if o.page.text != "" {
			d.Paragraph(markdown.Text(o.page.text))
		}
		for _, section := range o.page.sections {
			if section.title == s.say("ctl-title-examples") {
				examples(d, section.entries)
				continue
			}
			table(d, []string{strings.TrimSuffix(section.title, "s"), "Meaning"}, section.entries, func(e entry) []string {
				return []string{markdown.Code(strings.TrimSpace(e.name)), markdown.Text(e.help)}
			})
		}
		result(d, o.Operation)
	}
	return d.End()
}

// effect is what running o does to the desktop, in a sentence.
func (s *session) effect(o op.Operation) string {
	text := s.say(map[op.Effect]locale.Key{
		op.Read:  "ctl-effect-read",
		op.Write: "ctl-effect-write",
		op.Destructive: map[op.Undoes]locale.Key{
			op.Never:     "ctl-effect-destructive",
			op.Sometimes: "ctl-effect-undoes-sometimes",
			op.Always:    "ctl-effect-undoes",
		}[o.Undoes()],
	}[o.Effect])
	if o.Confirms {
		text += " " + s.say("ctl-effect-confirms", locale.Str("flag", markdown.Code(yesFlag)))
	}
	return text
}

const anyJSON = "any JSON"

func examples(d *markdown.Page, entries []entry) {
	if len(entries) == 0 {
		return
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = "# " + e.help + "\n" + e.name
	}
	d.Shell(strings.Join(lines, "\n"))
}

func table(d *markdown.Page, head []string, entries []entry, row func(entry) []string) {
	rows := make([][]string, len(entries))
	for i, e := range entries {
		rows[i] = row(e)
	}
	d.Table(head, rows)
}

// result tells of what --json prints for o.
func result(d *markdown.Page, o op.Operation) {
	shape := op.ShapeOf(o.Returns)
	printed := "prints "
	if o.Streams {
		printed = "prints for each value, on a line of its own, "
	}
	members := members{}
	members.of("", shape)
	text := "With " + markdown.Code("--json") + " it " + printed + described(shape, true)
	if len(members.rows) == 0 {
		d.Paragraph(text + ".")
		return
	}
	d.Paragraph(text + ":")
	table(d, []string{"JSON", "Holds"}, members.rows, func(e entry) []string { return []string{markdown.Code(e.name), markdown.Text(e.help)} })
}

// members lists what is in a shape, each by its path from the top.
type members struct {
	rows []entry
	// within is the objects around the one listed.
	within []*op.Shape
}

func (m *members) of(path string, shape *op.Shape) {
	if shape.Items != nil {
		each := ".*"
		if shape.Type == jsontype.Array {
			each = "[]"
		}
		m.of(path+each, shape.Items)
		return
	}
	if slices.Contains(m.within, shape) {
		return
	}
	m.within = append(m.within, shape)
	for _, member := range shape.Members {
		name := strings.TrimPrefix(path+"."+member.Name, ".")
		help := described(member.Shape, false)
		if member.Optional {
			help += ", left out when empty"
		}
		m.rows = append(m.rows, entry{name, help})
		m.of(name, member.Shape)
	}
	m.within = m.within[:len(m.within)-1]
}

// described is a shape in words; whole tells one that is a result from one
// that is a member.
func described(shape *op.Shape, whole bool) string {
	text := string(shape.Type)
	switch {
	case shape.Type == op.Any:
		text = anyJSON
	case shape.Items != nil && shape.Type == jsontype.Array:
		text += " of " + several(shape.Items)
	case shape.Items != nil:
		text += " from names to " + several(shape.Items)
	case shape.Type == jsontype.Object && len(shape.Members) == 0:
		text = "empty object"
	case shape.Values != nil:
		text += " (" + strings.Join(shape.Values, ", ") + ")"
	}
	if shape.Nullable {
		text += " or null"
	}
	if !whole || shape.Type == op.Any {
		return text
	}
	if strings.ContainsRune("aeiou", rune(text[0])) {
		return "an " + text
	}
	return "a " + text
}

func several(shape *op.Shape) string {
	if shape.Type == op.Any {
		return anyJSON
	}
	one := string(shape.Type)
	return one + "s" + strings.TrimPrefix(described(shape, false), one)
}
