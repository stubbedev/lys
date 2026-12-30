package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/stubbedev/lys/ctl/locale"
	"github.com/stubbedev/lys/ctl/op"
	"github.com/stubbedev/lys/desktop/formercommand"
	"github.com/stubbedev/lys/lib/jsontype"
)

const (
	yesFlag = "--yes"

	// suggestWithin is how many letters a command may be off to be meant.
	suggestWithin = 2

	completionTimeout = 2 * time.Second
)

// tree is the commands args may name. Only a noun args mentions gets its
// operations, and only an operation args mentions its parameters: the rest
// are there to be listed.
func (s *session) tree(args []string) *cobra.Command {
	root := s.group(s.Name)
	root.CompletionOptions.DisableDefaultCmd = true
	root.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)
	root.SetFlagErrorFunc(s.flagError)
	root.PersistentFlags().BoolVar(&s.asJSON, "json", false, "ctl-option-json")
	root.PersistentFlags().BoolP("help", "h", false, "ctl-option-help")
	root.Flags().BoolVar(&s.printVersion, "version", false, "ctl-option-version")
	s.describeFlags(root.PersistentFlags())
	s.describeFlags(root.Flags())
	s.helped(root, func(c *cobra.Command) page { return s.rootPage(c) })
	for _, noun := range s.Nouns {
		root.AddCommand(s.noun(noun, args))
	}
	root.SetHelpCommand(s.helpCommand())
	root.AddCommand(s.completionCommand(), s.manCommand())
	if s.completing {
		s.describe(root)
	}
	return root
}

// The commands that are no nouns.
const (
	helpCommand       = "help"
	completionCommand = "completion"
	manCommand        = "man"
)

// describeFlags gives the options their help where a shell completes them:
// anything else asks for it only for a page of help. Until then the usage of
// an option that is no parameter is the key of its help.
func (s *session) describeFlags(flags *pflag.FlagSet) {
	if !s.completing {
		return
	}
	flags.VisitAll(func(f *pflag.Flag) {
		if value, ok := f.Value.(flagValue); ok {
			f.Usage = value.param.Help.In(s.Words)
			return
		}
		f.Usage = s.say(locale.Key(f.Usage))
	})
}

// flagUsage is what the help says of an option.
func (s *session) flagUsage(f *pflag.Flag) string {
	if value, ok := f.Value.(flagValue); ok {
		return s.paramHelp(value.param)
	}
	return s.say(locale.Key(f.Usage))
}

// summary is what the command c of the tree does, put in words only for a
// page of help or a shell that completes it.
func (s *session) summary(c *cobra.Command) locale.Text {
	if !c.HasParent() {
		return s.Summary
	}
	if c.Parent().HasParent() {
		noun, _ := s.findNoun(c.Parent().Name())
		for _, operation := range noun.Operations() {
			if operation.Verb == c.Name() {
				return operation.Summary
			}
		}
	}
	if noun, ok := s.findNoun(c.Name()); ok {
		return noun.Summary
	}
	return commandHelp(c.Name())
}

// commandHelp is what the help says of a command that is no noun.
func commandHelp(name string) locale.Key {
	switch name {
	case helpCommand:
		return "ctl-command-help"
	case completionCommand:
		return "ctl-command-completion"
	case manCommand:
		return "ctl-command-man"
	}
	panic("cli: no command " + name)
}

// describe gives every command of a tree its summary in words, for a shell
// that completes them.
func (s *session) describe(c *cobra.Command) {
	c.Short = s.summary(c).In(s.Words)
	for _, sub := range c.Commands() {
		s.describe(sub)
	}
}

// group is a command that is nothing but the commands under it.
func (s *session) group(name string) *cobra.Command {
	c := &cobra.Command{
		Use:           name,
		SilenceErrors: true, SilenceUsage: true,
		SuggestionsMinimumDistance: suggestWithin,
		Args:                       cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if s.printVersion && !c.HasParent() {
				_, err := fmt.Fprintln(s.Out, s.say("ctl-version", locale.Str("program", s.Name), locale.Str("version", s.Version)))
				return err
			}
			if len(args) == 0 {
				return c.Help()
			}
			return s.unknown(c, args[0])
		},
	}
	return c
}

func (s *session) unknown(c *cobra.Command, name string) error {
	command := locale.Str("command", strconv.Quote(unshield(name)))
	if former, gone := formercommand.Find(c.CommandPath() + " " + name); gone {
		return s.misuse(c, locale.Fail("ctl-error-no-command-near", command, locale.Str("near", former.Current)))
	}
	if near := c.SuggestionsFor(name); len(near) > 0 {
		return s.misuse(c, locale.Fail("ctl-error-no-command-near", command, locale.Str("near", strings.Join(near, ", "))))
	}
	return s.misuse(c, locale.Fail("ctl-error-no-command", command))
}

func (s *session) misuse(c *cobra.Command, err error) error {
	return &op.Error{Kind: op.Misused, Operation: strings.TrimPrefix(strings.TrimPrefix(c.CommandPath(), s.Name), " "), Err: err}
}

// flagError is why the options of c are not taken: they may be those of a
// command that is not there.
func (s *session) flagError(c *cobra.Command, err error) error {
	if args := c.Flags().Args(); c.HasSubCommands() && len(args) > 0 {
		return s.unknown(c, args[0])
	}
	return s.misuse(c, flagFailure(err))
}

// flagFailure is the error pflag gives in words of the catalogue.
func flagFailure(err error) error {
	if invalid, ok := errors.AsType[*pflag.InvalidValueError](err); ok {
		if _, ours := invalid.GetFlag().Value.(flagValue); ours {
			return invalid.Unwrap()
		}
		return locale.Wrap(invalid.Unwrap(), "ctl-error-flag-value", locale.Str("flag", "--"+invalid.GetFlag().Name), locale.Str("value", strconv.Quote(invalid.GetValue())))
	}
	if missing, ok := errors.AsType[*pflag.NotExistError](err); ok {
		return locale.Fail("ctl-error-no-flag", locale.Str("flag", flagName(missing.GetSpecifiedName(), missing.GetSpecifiedShortnames())))
	}
	if needs, ok := errors.AsType[*pflag.ValueRequiredError](err); ok {
		return locale.Fail("ctl-error-flag-needs-value", locale.Str("flag", flagName(needs.GetSpecifiedName(), needs.GetSpecifiedShortnames())))
	}
	if syntax, ok := errors.AsType[*pflag.InvalidSyntaxError](err); ok {
		return locale.Fail("ctl-error-flag-syntax", locale.Str("flag", strconv.Quote(syntax.GetSpecifiedFlag())))
	}
	return err
}

// flagName is a flag as it was typed: --name, or -n for one among
// shorthands.
func flagName(name, shorthands string) string {
	if shorthands != "" {
		return "-" + name
	}
	return "--" + name
}

func (s *session) noun(noun op.Noun, args []string) *cobra.Command {
	command := s.group(noun.Name)
	var commands []*cobra.Command
	if slices.Contains(args, noun.Name) {
		operations := noun.Operations()
		mentioned := func(o op.Operation) bool { return slices.Contains(args, o.Verb) }
		// Without a verb the help lists what each operation takes.
		all := !slices.ContainsFunc(operations, mentioned)
		for _, operation := range operations {
			if all || mentioned(operation) {
				commands = append(commands, s.operation(operation))
			} else {
				commands = append(commands, s.group(operation.Verb))
			}
		}
	}
	command.AddCommand(commands...)
	s.helped(command, func(c *cobra.Command) page { return s.nounPage(c, noun, commands) })
	return command
}

func (s *session) operation(operation op.Operation) *cobra.Command {
	call := operation.Call()
	var confirmed bool
	command := &cobra.Command{
		Use:  usage(operation.Verb, call.Params),
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if err := s.arguments(call, args); err != nil {
				return err
			}
			return s.run(c.Context(), operation, call, confirmed)
		},
		ValidArgsFunction: func(c *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			return s.completeArgument(c.Context(), call, args)
		},
	}
	for i := range call.Params {
		if p := &call.Params[i]; !p.Positional {
			s.flag(command, call, p)
		}
	}
	if operation.Confirms {
		command.Flags().BoolVarP(&confirmed, strings.TrimPrefix(yesFlag, "--"), "y", false, "ctl-option-yes")
	}
	s.describeFlags(command.Flags())
	s.helped(command, func(c *cobra.Command) page { return s.operationPage(c, operation, call) })
	return command
}

func usage(verb string, params []op.Param) string {
	words := []string{verb}
	for i := range params {
		p := &params[i]
		if !p.Positional {
			continue
		}
		label := p.Label()
		if p.Repeats {
			label += "..."
		}
		if !p.Required {
			label = "[" + label + "]"
		}
		words = append(words, label)
	}
	return strings.Join(words, " ")
}

func (s *session) arguments(call *op.Call, args []string) error {
	for i := range call.Params {
		p := &call.Params[i]
		if !p.Positional {
			continue
		}
		for len(args) > 0 {
			if err := s.set(p, args[0]); err != nil {
				return call.Misuse(err)
			}
			args = args[1:]
			if !p.Repeats {
				break
			}
		}
	}
	if len(args) > 0 {
		return call.Misuse(locale.Fail("ctl-error-too-many", locale.Str("value", strconv.Quote(unshield(args[0])))))
	}
	return nil
}

// flagValue is a parameter as pflag sets it.
type flagValue struct {
	session *session
	param   *op.Param
}

func (f flagValue) Set(text string) error { return f.session.set(f.param, text) }
func (f flagValue) String() string {
	if f.param == nil {
		return ""
	}
	return f.param.Default
}

func (f flagValue) Type() string {
	if f.param.Repeats {
		return string(f.param.Type) + "Slice"
	}
	return string(f.param.Type)
}

func (s *session) flag(command *cobra.Command, call *op.Call, p *op.Param) {
	flag := command.Flags().VarPF(flagValue{session: s, param: p}, p.Name, p.Shorthand, "")
	if p.Type == jsontype.Boolean {
		flag.NoOptDefVal = "true"
	}
	if !s.completing {
		return
	}
	if err := command.RegisterFlagCompletionFunc(p.Name, func(c *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if err := s.arguments(call, args); err != nil {
			return s.failedCompletion(err)
		}
		return s.complete(c.Context(), p)
	}); err != nil {
		panic(fmt.Sprintf("cli: complete --%s: %v", p.Name, err))
	}
}

func (s *session) completeArgument(ctx context.Context, call *op.Call, args []string) ([]cobra.Completion, cobra.ShellCompDirective) {
	for i := range call.Params {
		p := &call.Params[i]
		if !p.Positional {
			continue
		}
		if len(args) == 0 || p.Repeats {
			return s.complete(ctx, p)
		}
		if err := s.set(p, args[0]); err != nil {
			return s.failedCompletion(err)
		}
		args = args[1:]
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

func (s *session) failedCompletion(err error) ([]cobra.Completion, cobra.ShellCompDirective) {
	cobra.CompErrorln(locale.ErrorIn(err, s.Words))
	return nil, cobra.ShellCompDirectiveError
}

func (s *session) complete(ctx context.Context, p *op.Param) ([]cobra.Completion, cobra.ShellCompDirective) {
	switch {
	case p.Values != nil:
		return p.Values, cobra.ShellCompDirectiveNoFileComp
	case p.Files:
		return nil, cobra.ShellCompDirectiveDefault
	case p.Complete == nil:
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	ctx, cancel := context.WithTimeout(ctx, completionTimeout)
	defer cancel()
	candidates, err := p.Complete(ctx)
	if err != nil {
		return s.failedCompletion(err)
	}
	completions := make([]cobra.Completion, len(candidates))
	for i, c := range candidates {
		completions[i] = cobra.CompletionWithDesc(op.Clean(c.Value), op.Clean(locale.In(c.Help, s.Words)))
	}
	return completions, cobra.ShellCompDirectiveNoFileComp
}

func (s *session) helpCommand() *cobra.Command {
	return &cobra.Command{
		Use:  helpCommand + " [COMMAND]...",
		Args: cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			found, rest, err := c.Root().Find(args)
			if err != nil {
				return s.misuse(c, err)
			}
			if len(rest) > 0 {
				return s.unknown(found, rest[0])
			}
			return found.Help()
		},
	}
}

type shell struct {
	name  string
	write func(root *cobra.Command, to io.Writer) error
}

var shells = [...]shell{
	{"bash", func(root *cobra.Command, to io.Writer) error { return root.GenBashCompletionV2(to, true) }},
	{"fish", func(root *cobra.Command, to io.Writer) error { return root.GenFishCompletion(to, true) }},
	{"zsh", (*cobra.Command).GenZshCompletion},
}

func shellNames() []string {
	names := make([]string, len(shells))
	for i, s := range shells {
		names[i] = s.name
	}
	return names
}

func (s *session) completionCommand() *cobra.Command {
	return &cobra.Command{
		Use:  completionCommand + " SHELL",
		Args: cobra.ArbitraryArgs,
		ValidArgsFunction: func(_ *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
			if len(args) > 0 {
				return nil, cobra.ShellCompDirectiveNoFileComp
			}
			return shellNames(), cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(c *cobra.Command, args []string) error {
			wanted := func(shell shell) bool { return len(args) == 1 && shell.name == args[0] }
			i := slices.IndexFunc(shells[:], wanted)
			if i < 0 {
				return s.misuse(c, locale.Fail("ctl-error-shell", locale.Str("shells", strings.Join(shellNames(), ", "))))
			}
			if err := shells[i].write(c.Root(), s.Out); err != nil {
				return locale.Wrap(err, "ctl-error-write-completions", locale.Str("shell", args[0]))
			}
			return nil
		},
	}
}

func (s *session) manCommand() *cobra.Command {
	return &cobra.Command{
		Use: manCommand, Hidden: true,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if _, err := s.Out.Write(s.manual(c.Root())); err != nil {
				return locale.Wrap(err, "ctl-error-write-manual")
			}
			return nil
		},
	}
}
