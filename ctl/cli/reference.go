package cli

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/stubbedev/lys/ctl/op"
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
	d := markdown{}
	d.begin("Reference", "Reference")
	d.paragraph("Every command of " + code(s.Name) + ", from the declarations its help is made of.")
	d.fence(top.usage)
	for _, section := range top.sections {
		d.heading(section.title)
		d.table([]string{"Name", "Meaning"}, section.entries, func(e entry) []string {
			if s.isNoun(e.name) {
				return []string{"[" + code(e.name) + "](" + base + e.name + ")", escaped(e.help)}
			}
			return []string{code(e.name), escaped(e.help)}
		})
	}
	return d.end()
}

func (s *session) referencePage(noun op.Noun, operations []documented) []byte {
	d := markdown{}
	command := s.Name + " " + noun.Name
	d.begin(noun.Name, command)
	d.paragraph(escaped(noun.Summary) + ".")
	if help := compatHelp(noun); help != "" {
		d.paragraph(escaped(help))
	}
	for _, o := range operations {
		d.heading(o.Verb)
		d.paragraph(escaped(o.page.summary) + ". " + effect(o.Operation))
		d.fence(o.page.usage)
		if o.page.text != "" {
			d.paragraph(escaped(o.page.text))
		}
		for _, section := range o.page.sections {
			if section.title == examplesTitle {
				d.examples(section.entries)
				continue
			}
			d.table([]string{strings.TrimSuffix(section.title, "s"), "Meaning"}, section.entries, func(e entry) []string {
				return []string{code(strings.TrimSpace(e.name)), escaped(e.help)}
			})
		}
		d.result(o.Operation)
	}
	return d.end()
}

// effect is what running o does to the desktop, in a sentence.
func effect(o op.Operation) string {
	text := map[op.Effect]string{
		op.Read:        "It changes nothing.",
		op.Write:       "It changes what can be changed back.",
		op.Destructive: "What it does cannot be undone.",
	}[o.Effect]
	if o.Confirms {
		text += " It may ask first, and " + code(yesFlag) + " answers yes."
	}
	return text
}

const anyJSON = "any JSON"

// markdown is a page being written.
type markdown struct{ out bytes.Buffer }

func (d *markdown) begin(title, heading string) {
	fmt.Fprintf(&d.out, "---\ntitle: %s\noutline: 2\n---\n\n<div v-pre>\n\n# %s\n", title, heading)
}

func (d *markdown) end() []byte {
	d.out.WriteString("\n</div>\n")
	return d.out.Bytes()
}

func (d *markdown) heading(text string)   { d.out.WriteString("\n## " + text + "\n") }
func (d *markdown) paragraph(text string) { d.out.WriteString("\n" + text + "\n") }
func (d *markdown) fence(text string)     { d.out.WriteString("\n```sh\n" + text + "\n```\n") }

func (d *markdown) examples(entries []entry) {
	if len(entries) == 0 {
		return
	}
	lines := make([]string, len(entries))
	for i, e := range entries {
		lines[i] = "# " + e.help + "\n" + e.name
	}
	d.fence(strings.Join(lines, "\n"))
}

func (d *markdown) table(head []string, entries []entry, row func(entry) []string) {
	if len(entries) == 0 {
		return
	}
	d.out.WriteByte('\n')
	d.row(head)
	d.row(slices.Repeat([]string{"---"}, len(head)))
	for _, e := range entries {
		d.row(row(e))
	}
}

func (d *markdown) row(cells []string) { d.out.WriteString("| " + strings.Join(cells, " | ") + " |\n") }

// result tells of what --json prints for o.
func (d *markdown) result(o op.Operation) {
	shape := op.ShapeOf(o.Returns)
	printed := "prints "
	if o.Streams {
		printed = "prints for each value, on a line of its own, "
	}
	members := members{}
	members.of("", shape)
	text := "With " + code("--json") + " it " + printed + described(shape, true)
	if len(members.rows) == 0 {
		d.paragraph(text + ".")
		return
	}
	d.paragraph(text + ":")
	d.table([]string{"JSON", "Holds"}, members.rows, func(e entry) []string { return []string{code(e.name), escaped(e.help)} })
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
		if shape.Type == op.Array {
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
	case shape.Items != nil && shape.Type == op.Array:
		text += " of " + several(shape.Items)
	case shape.Items != nil:
		text += " from names to " + several(shape.Items)
	case shape.Type == op.Object && len(shape.Members) == 0:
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

// escaped is text as Markdown that shows it as it is.
func escaped(text string) string {
	return strings.NewReplacer(`\`, `\\`, "`", "\\`", "*", `\*`, "<", `\<`, "[", `\[`, "|", `\|`).Replace(text)
}

// code is text in a code span, which a table may hold.
func code(text string) string { return "`" + strings.ReplaceAll(text, "|", `\|`) + "`" }
