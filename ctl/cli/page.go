package cli

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/jsontype"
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
	helpWidth  = 100
	helpIndent = "  "
	widestName = 32
)

func (s *session) exitStatuses() section {
	return section{title: s.say("ctl-title-exit-status"), entries: []entry{
		{strconv.Itoa(done), s.say("ctl-exit-done")},
		{strconv.Itoa(int(op.Failed)), s.say("ctl-exit-failed")},
		{strconv.Itoa(int(op.Misused)), s.say("ctl-exit-misused")},
		{strconv.Itoa(int(op.NotRunning)), s.say("ctl-exit-not-running")},
		{strconv.Itoa(int(op.Refused)), s.say("ctl-exit-refused")},
		{strconv.Itoa(int(op.OtherVersion)), s.say("ctl-exit-other-version")},
	}}
}

func (s *session) helped(command *cobra.Command, of func(*cobra.Command) page) {
	command.SetHelpFunc(func(c *cobra.Command, _ []string) {
		if c != command {
			fmt.Fprint(s.Out, s.Out.help(s.plainPage(c), s.Words))
			return
		}
		fmt.Fprint(s.Out, s.Out.help(of(c), s.Words))
	})
}

func (s *session) rootPage(c *cobra.Command) page {
	p := page{summary: s.Summary.In(s.Words), usage: s.Name + " NOUN VERB [ARGUMENT]... [OPTION]..."}
	for _, area := range op.Areas() {
		var nouns section
		for _, noun := range s.Nouns {
			if noun.Area == area {
				nouns.entries = append(nouns.entries, entry{noun.Name, noun.Summary.In(s.Words)})
			}
		}
		if len(nouns.entries) > 0 {
			nouns.title = area.Title().In(s.Words)
			p.sections = append(p.sections, nouns)
		}
	}
	var more section
	for _, command := range c.Commands() {
		if s.isNoun(command.Name()) || !command.IsAvailableCommand() && command.Name() != helpCommand {
			continue
		}
		more.entries = append(more.entries, entry{command.Name(), s.summary(command).In(s.Words)})
	}
	more.title = s.say("ctl-title-more")
	p.sections = append(p.sections, more, s.options(c), s.exitStatuses())
	return p
}

func (s *session) isNoun(name string) bool {
	_, ok := s.findNoun(name)
	return ok
}

func (s *session) findNoun(name string) (op.Noun, bool) {
	for _, noun := range s.Nouns {
		if noun.Name == name {
			return noun, true
		}
	}
	return op.Noun{}, false
}

func (s *session) nounPage(c *cobra.Command, noun op.Noun, commands []*cobra.Command) page {
	verbs := section{title: s.say("ctl-title-commands")}
	operations := noun.Operations()
	for i, command := range commands {
		verbs.entries = append(verbs.entries, entry{command.Use, operations[i].Summary.In(s.Words)})
	}
	return page{
		summary: noun.Summary.In(s.Words), usage: c.CommandPath() + " VERB [ARGUMENT]... [OPTION]...",
		text: s.compatHelp(noun), sections: []section{verbs, s.options(c)},
	}
}

func (s *session) compatHelp(noun op.Noun) string {
	if noun.Compat == nil {
		return ""
	}
	return noun.Compat.Help.In(s.Words)
}

func (s *session) plainPage(c *cobra.Command) page {
	return page{summary: s.summary(c).In(s.Words), usage: c.CommandPath() + strings.TrimPrefix(c.Use, c.Name()), sections: []section{s.options(c)}}
}

func (s *session) operationPage(c *cobra.Command, operation op.Operation, call *op.Call) page {
	p := page{summary: operation.Summary.In(s.Words), usage: c.CommandPath() + strings.TrimPrefix(c.Use, c.Name()) + " [OPTION]...", sections: []section{s.options(c)}}
	p.text = locale.In(operation.Help, s.Words)
	arguments := section{title: s.say("ctl-title-arguments")}
	for i := range call.Params {
		if param := &call.Params[i]; param.Positional {
			arguments.entries = append(arguments.entries, entry{param.Label(), s.paramHelp(param)})
		}
	}
	examples := section{title: s.say("ctl-title-examples")}
	for _, example := range operation.Examples {
		examples.entries = append(examples.entries, entry{strings.TrimSpace(c.CommandPath() + " " + example.Args), example.Does.In(s.Words)})
	}
	p.sections = append([]section{arguments}, append(p.sections, examples)...)
	return p
}

func (s *session) paramHelp(p *op.Param) string {
	help := p.Help.In(s.Words)
	if p.Values != nil {
		help = s.say("ctl-param-values", locale.Str("help", help), locale.Str("values", strings.Join(p.Values, ", ")))
	}
	if p.Default != "" {
		help = s.say("ctl-param-default", locale.Str("help", help), locale.Str("default", p.Default))
	}
	switch {
	case p.Secret:
		help = s.say("ctl-param-secret", locale.Str("help", help), locale.Str("stdin", standardInput))
	case p.Stdin:
		help = s.say("ctl-param-stdin", locale.Str("help", help), locale.Str("stdin", standardInput))
	}
	return help
}

func (s *session) options(c *cobra.Command) section {
	options := section{title: s.say("ctl-title-options")}
	c.InheritedFlags()
	c.Flags().VisitAll(func(f *pflag.Flag) {
		name, help := "    --"+f.Name, s.flagUsage(f)
		if f.Shorthand != "" {
			name = "-" + f.Shorthand + ", --" + f.Name
		}
		if value, ok := f.Value.(flagValue); ok {
			switch {
			case value.param.Secret:
				name += " " + standardInput
			case value.param.Type != jsontype.Boolean:
				name += " " + strings.ToUpper(string(value.param.Type))
			}
		}
		options.entries = append(options.entries, entry{name, help})
	})
	return options
}

func (s Screen) help(p page, words *i18n.Loader) string {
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
	out.WriteString("\n" + s.paint(heading, locale.Key("ctl-title-usage").In(words)) + " " + p.usage + "\n")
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
	everywhere := s.options(root).entries
	command := s.noun(noun, nil)
	root.AddCommand(command)
	operations := noun.Operations()
	all := make([]documented, len(operations))
	for i, operation := range operations {
		c := s.operation(operation)
		command.AddCommand(c)
		p := s.operationPage(c, operation, operation.Call())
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
	line("TH", strings.ToUpper(s.Name), "1", "", s.Name+" "+s.Version, s.say("ctl-man-section"))
	line("SH", strings.ToUpper(s.say("ctl-man-name")))
	out.WriteString(roff(s.Name+" - "+s.Summary.In(s.Words)) + "\n")
	line("SH", strings.ToUpper(s.say("ctl-man-synopsis")))
	out.WriteString(roff(top.usage) + "\n")
	for _, noun := range s.Nouns {
		line("SH", strings.ToUpper(noun.Name))
		out.WriteString(roff(noun.Summary.In(s.Words)) + "\n")
		if help := s.compatHelp(noun); help != "" {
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
