package main

import (
	"strings"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/internal/markdown"
	"github.com/stubbedev/lys/desktop/formercommand"
)

const formerPage = "former-commands"

// former is the page of what became of commands, a table for each program
// that had them, in the order they come, of the nouns of lysctl renamed, and of
// those that nothing took over.
func former(commands []formercommand.Command, renames []formercommand.Rename, dropped []formercommand.Dropped) []byte {
	page := markdown.New("Moving from the old commands", "Moving from the old commands")
	page.Paragraph("Before " + markdown.Code(identity.Name) + ", the programs of the desktop had commands of their own. " +
		"These are the ones that are gone, each with the command that does its work now, whose page tells its arguments and options.")
	page.Paragraph("[lys-shell](/shell/guide/editing-config#commands-that-lysctl-took-over) and [lys-wm](/wm/config) " +
		"report a line of their configs that names an old one, with the command to use instead.")
	var programs []string
	rows := map[string][][]string{}
	for _, c := range commands {
		program, _, _ := strings.Cut(c.Former, " ")
		if rows[program] == nil {
			programs = append(programs, program)
		}
		rows[program] = append(rows[program], []string{markdown.Code(c.Former), current(c.Current)})
	}
	for _, program := range programs {
		page.Heading(program)
		page.Table([]string{"Before", "Now"}, rows[program])
	}
	page.Heading("Renamed")
	page.Paragraph("A line that begins with one of these means the same with the new name in its place, and the configs are rewritten to it.")
	var renamed [][]string
	for _, r := range renames {
		renamed = append(renamed, []string{markdown.Code(r.Former), current(r.Current)})
	}
	page.Table([]string{"Before", "Now"}, renamed)
	page.Heading("Without a successor")
	var rest [][]string
	for _, d := range dropped {
		rest = append(rest, []string{markdown.Code(d.Former), d.Instead})
	}
	page.Table([]string{"Before", "Instead"}, rest)
	return page.End()
}

// current is a command that took over, with a link to its place in the
// reference when it is one of lysctl.
func current(command string) string {
	words := strings.Fields(command)
	if words[0] != identity.Name {
		return markdown.Code(command)
	}
	address := pages + words[1]
	if len(words) == 2 {
		return markdown.Link(markdown.Code(command), address)
	}
	if verb := words[2]; !strings.HasPrefix(verb, "-") {
		address += "#" + verb
	}
	return markdown.Link(markdown.Code(command), address)
}
