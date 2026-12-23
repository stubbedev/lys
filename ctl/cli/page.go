package cli

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/stubbedev/lys/ctl/op"
)

// page is the help of a command, before it is laid out for a terminal or
// for man.
type page struct {
	summary  string
	usage    string
	text     string
	sections []section
}

type section struct {
	title   string
	entries []entry
}

type entry struct{ name, help string }

const (
	examplesTitle   = "Examples"
	exitStatusTitle = "Exit status"
	helpWidth       = 100
	helpIndent      = "  "
	widestName      = 32
)

func exitStatuses() section {
	return section{title: exitStatusTitle, entries: []entry{
		{strconv.Itoa(done), "done"},
		{strconv.Itoa(int(op.Failed)), "failed"},
		{strconv.Itoa(int(op.Misused)), "the command line is wrong"},
		{strconv.Itoa(int(op.NotRunning)), "the service is not running"},
		{strconv.Itoa(int(op.Refused)), "refused or cancelled"},
		{strconv.Itoa(int(op.OtherVersion)), "the service speaks another version of its protocol"},
	}}
}

func (s *session) helped(command *cobra.Command, of func(*cobra.Command) page) {
	command.SetHelpFunc(func(c *cobra.Command, _ []string) {
		if c != command {
			fmt.Fprint(s.Out, s.Out.help(plainPage(c)))
			return
		}
		fmt.Fprint(s.Out, s.Out.help(of(c)))
	})
}

func (s *session) rootPage(c *cobra.Command) page {
	p := page{summary: s.Summary, usage: s.Name + " NOUN VERB [ARGUMENT]... [OPTION]..."}
	for _, area := range op.Areas() {
		var nouns section
		for _, noun := range s.Nouns {
			if noun.Area == area {
				nouns.entries = append(nouns.entries, entry{noun.Name, noun.Summary})
			}
		}
		if len(nouns.entries) > 0 {
			nouns.title = area.String()
			p.sections = append(p.sections, nouns)
		}
	}
	var more section
	for _, command := range c.Commands() {
		if s.isNoun(command.Name()) || !command.IsAvailableCommand() && command.Name() != "help" {
			continue
		}
		more.entries = append(more.entries, entry{command.Name(), command.Short})
	}
	more.title = "More"
	p.sections = append(p.sections, more, options(c), exitStatuses())
	return p
}

func (s *session) isNoun(name string) bool {
	for _, noun := range s.Nouns {
		if noun.Name == name {
			return true
		}
	}
	return false
}

func nounPage(c *cobra.Command, noun op.Noun, commands []*cobra.Command) page {
	verbs := section{title: "Commands"}
	for _, command := range commands {
		verbs.entries = append(verbs.entries, entry{command.Use, command.Short})
	}
	return page{
		summary: c.Short, usage: c.CommandPath() + " VERB [ARGUMENT]... [OPTION]...",
		text: compatHelp(noun), sections: []section{verbs, options(c)},
	}
}

func compatHelp(noun op.Noun) string {
	if noun.Compat == nil {
		return ""
	}
	return noun.Compat.Help
}

func plainPage(c *cobra.Command) page {
	return page{summary: c.Short, usage: c.CommandPath() + strings.TrimPrefix(c.Use, c.Name()), sections: []section{options(c)}}
}

func operationPage(c *cobra.Command, operation op.Operation, call *op.Call) page {
	p := plainPage(c)
	p.usage += " [OPTION]..."
	p.text = operation.Help
	arguments := section{title: "Arguments"}
	for i := range call.Params {
		if param := &call.Params[i]; param.Positional {
			arguments.entries = append(arguments.entries, entry{param.Label(), paramHelp(param)})
		}
	}
	examples := section{title: examplesTitle}
	for _, example := range operation.Examples {
		examples.entries = append(examples.entries, entry{strings.TrimSpace(c.CommandPath() + " " + example.Args), example.Does})
	}
	p.sections = append([]section{arguments}, append(p.sections, examples)...)
	return p
}

func paramHelp(p *op.Param) string {
	help := p.Help
	if p.Values != nil {
		help += " (" + strings.Join(p.Values, ", ") + ")"
	}
	if p.Default != "" {
		help += " (" + p.Default + " when left out)"
	}
	switch {
	case p.Secret:
		help += " (- asks for it, or reads standard input)"
	case p.Stdin:
		help += " (- reads standard input)"
	}
	return help
}

func options(c *cobra.Command) section {
	s := section{title: "Options"}
	c.InheritedFlags()
	c.Flags().VisitAll(func(f *pflag.Flag) {
		name, help := "    --"+f.Name, f.Usage
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", --" + f.Name
		}
		if value, ok := f.Value.(flagValue); ok {
			help = paramHelp(value.param)
			switch {
			case value.param.Secret:
				name += " " + standardInput
			case value.param.Type != op.Boolean:
				name += " " + strings.ToUpper(string(value.param.Type))
			}
		}
		s.entries = append(s.entries, entry{name, help})
	})
	return s
}

func (s Screen) help(p page) string {
	width := helpWidth
	if s.Terminal {
		width = min(s.Width, helpWidth)
	}
	var out strings.Builder
	paragraph := func(text string) {
		for _, line := range wrap(text, width) {
			out.WriteString(line + "\n")
		}
	}
	paragraph(p.summary)
	out.WriteString("\n" + s.paint(heading, "Usage:") + " " + p.usage + "\n")
	if p.text != "" {
		out.WriteByte('\n')
		paragraph(p.text)
	}
	for _, section := range p.sections {
		if len(section.entries) > 0 {
			out.WriteString("\n" + s.paint(heading, section.title) + "\n")
			s.entries(&out, section.entries, width)
		}
	}
	return out.String()
}

func (s Screen) entries(out *strings.Builder, entries []entry, width int) {
	names := 0
	for _, e := range entries {
		if size := cells(e.name); size <= widestName {
			names = max(names, size)
		}
	}
	hanging := strings.Repeat(" ", len(helpIndent)+names+len(columnGap))
	for _, e := range entries {
		out.WriteString(helpIndent + s.pad(accent, e.name, names, false))
		if cells(e.name) > names {
			out.WriteString("\n" + hanging)
		} else {
			out.WriteString(columnGap)
		}
		out.WriteString(strings.Join(wrap(e.help, max(width-len(hanging), narrowest*2)), "\n"+hanging) + "\n")
	}
}

// documented is an operation and its page, without the options that every
// command has.
type documented struct {
	op.Operation
	page page
}

func (s *session) documented(root *cobra.Command, noun op.Noun) []documented {
	everywhere := options(root).entries
	command := s.noun(noun, nil)
	root.AddCommand(command)
	operations := noun.Operations()
	all := make([]documented, len(operations))
	for i, operation := range operations {
		c := s.operation(operation)
		command.AddCommand(c)
		p := operationPage(c, operation, operation.Call())
		for j := range p.sections {
			p.sections[j].entries = slices.DeleteFunc(p.sections[j].entries, func(e entry) bool { return slices.Contains(everywhere, e) })
		}
		all[i] = documented{operation, p}
	}
	return all
}

// manual is the manual page of the whole program, in roff.
func (s *session) manual(root *cobra.Command) []byte {
	var out bytes.Buffer
	line := func(macro string, args ...string) {
		out.WriteString("." + macro)
		for _, arg := range args {
			out.WriteString(` "` + strings.ReplaceAll(roff(arg), `"`, `\(dq`) + `"`)
		}
		out.WriteByte('\n')
	}
	entries := func(section section) {
		for _, e := range section.entries {
			line("TP")
			line("B", strings.TrimSpace(e.name))
			out.WriteString(roff(e.help) + "\n")
		}
	}
	top := s.rootPage(root)
	line("TH", strings.ToUpper(s.Name), "1", "", s.Name+" "+s.Version, "User Commands")
	line("SH", "NAME")
	out.WriteString(roff(s.Name+" - "+s.Summary) + "\n")
	line("SH", "SYNOPSIS")
	out.WriteString(roff(top.usage) + "\n")
	for _, noun := range s.Nouns {
		line("SH", strings.ToUpper(noun.Name))
		out.WriteString(roff(noun.Summary) + "\n")
		if help := compatHelp(noun); help != "" {
			line("PP")
			out.WriteString(roff(help) + "\n")
		}
		for _, d := range s.documented(root, noun) {
			p := d.page
			line("SS", p.usage)
			out.WriteString(roff(p.summary) + ".\n")
			if p.text != "" {
				out.WriteString(roff(p.text) + "\n")
			}
			for _, section := range p.sections {
				entries(section)
			}
		}
	}
	for _, section := range top.sections[len(top.sections)-2:] {
		line("SH", strings.ToUpper(section.title))
		entries(section)
	}
	return out.Bytes()
}

// roff is text for a line of a manual page.
func roff(text string) string {
	text = strings.NewReplacer(`\`, `\e`, "-", `\-`, "\n", " ").Replace(text)
	if strings.HasPrefix(text, ".") || strings.HasPrefix(text, "'") {
		return `\&` + text
	}
	return text
}
