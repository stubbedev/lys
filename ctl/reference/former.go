package main

import (
	"strings"

	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/internal/markdown"
	"github.com/stubbedev/lys/desktop/formercommand"
)

const formerPage = "former-commands"

// former is the page of what became of commands, a table for each program
// that had them, in the order they come.
func former(commands []formercommand.Command) []byte {
	page := markdown.New("Moving from the old commands", "Moving from the old commands")
	page.Paragraph("Before " + markdown.Code(identity.Name) + ", the programs of the desktop had commands of their own. " +
		"These are the ones it took over, each with the command that does its work now, whose page tells its arguments and options.")
	page.Paragraph("[lys-shell](/shell/guide/editing-config#commands-that-lysctl-took-over) and [lys-wm](/wm/config) " +
		"report a line of their configs that names an old one, with the command to use instead.")
	var programs []string
	rows := map[string][][]string{}
	for _, c := range commands {
		program, _, _ := strings.Cut(c.Former, " ")
		if rows[program] == nil {
			programs = append(programs, program)
		}
		rows[program] = append(rows[program], []string{markdown.Code(c.Former), markdown.Link(markdown.Code(c.Current), referenceOf(c.Current))})
	}
	for _, program := range programs {
		page.Heading(program)
		page.Table([]string{"Before", "Now"}, rows[program])
	}
	return page.End()
}

// referenceOf is the address of a command in the reference.
func referenceOf(command string) string {
	words := strings.Fields(command)
	address := pages + words[1]
	if verb := words[2]; !strings.HasPrefix(verb, "-") {
		address += "#" + verb
	}
	return address
}
