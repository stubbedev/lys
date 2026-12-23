package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/stubbedev/lys/ctl/op"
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
	root := s.group(s.Name, s.Summary)
	root.Version = s.Version
	root.CompletionOptions.DisableDefaultCmd = true
	root.CompletionOptions.SetDefaultShellCompDirective(cobra.ShellCompDirectiveNoFileComp)
	root.SetFlagErrorFunc(s.flagError)
	root.PersistentFlags().BoolVar(&s.asJSON, "json", false, "Print the result as JSON, a watch as one line for each value")
	root.PersistentFlags().BoolP("help", "h", false, "Show how to use the command")
	root.Flags().Bool("version", false, "Print the version")
	s.helped(root, func(c *cobra.Command) page { return s.rootPage(c) })
	for _, noun := range s.Nouns {
		root.AddCommand(s.noun(noun, args))
	}
	root.SetHelpCommand(s.helpCommand())
	root.AddCommand(s.completionCommand(), s.manCommand())
	return root
}

// group is a command that is nothing but the commands under it.
func (s *session) group(name, summary string) *cobra.Command {
	return &cobra.Command{
		Use: name, Short: summary,
		SilenceErrors: true, SilenceUsage: true,
		SuggestionsMinimumDistance: suggestWithin,
		Args:                       cobra.ArbitraryArgs,
		RunE: func(c *cobra.Command, args []string) error {
			if len(args) == 0 {
				return c.Help()
			}
			return s.unknown(c, args[0])
		},
	}
}

func (s *session) unknown(c *cobra.Command, name string) error {
	reason := fmt.Sprintf("there is no command %q", unshield(name))
	if near := c.SuggestionsFor(name); len(near) > 0 {
		reason += "; did you mean " + strings.Join(near, " or ") + "?"
	}
	return s.misuse(c, errors.New(reason))
}

func (s *session) misuse(c *cobra.Command, err error) error {
	return &op.Error{Kind: op.Misused, Operation: strings.TrimPrefix(strings.TrimPrefix(c.CommandPath(), s.Name), " "), Err: err}
}

func (s *session) flagError(c *cobra.Command, err error) error {
	if invalid, ok := errors.AsType[*pflag.InvalidValueError](err); ok {
		if _, ours := invalid.GetFlag().Value.(flagValue); ours {
			err = invalid.Unwrap()
		}
	}
	return s.misuse(c, err)
}

func (s *session) noun(noun op.Noun, args []string) *cobra.Command {
	command := s.group(noun.Name, noun.Summary)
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
				commands = append(commands, s.group(operation.Verb, operation.Summary))
			}
		}
	}
	command.AddCommand(commands...)
	s.helped(command, func(c *cobra.Command) page { return nounPage(c, noun, commands) })
	return command
}

func (s *session) operation(operation op.Operation) *cobra.Command {
	call := operation.Call()
	var confirmed bool
	command := &cobra.Command{
		Use: usage(operation.Verb, call.Params), Short: operation.Summary,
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
		command.Flags().BoolVarP(&confirmed, strings.TrimPrefix(yesFlag, "--"), "y", false, "Do it without asking")
	}
	s.helped(command, func(c *cobra.Command) page { return operationPage(c, operation, call) })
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
		return call.Misuse(fmt.Errorf("%q is one argument too many", unshield(args[0])))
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
	flag := command.Flags().VarPF(flagValue{session: s, param: p}, p.Name, p.Shorthand, p.Help)
	if p.Type == op.Boolean {
		flag.NoOptDefVal = "true"
	}
	if !s.completing {
		return
	}
	if err := command.RegisterFlagCompletionFunc(p.Name, func(c *cobra.Command, args []string, _ string) ([]cobra.Completion, cobra.ShellCompDirective) {
		if err := s.arguments(call, args); err != nil {
			return failedCompletion(err)
		}
		return complete(c.Context(), p)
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
			return complete(ctx, p)
		}
		if err := s.set(p, args[0]); err != nil {
			return failedCompletion(err)
		}
		args = args[1:]
	}
	return nil, cobra.ShellCompDirectiveNoFileComp
}

func failedCompletion(err error) ([]cobra.Completion, cobra.ShellCompDirective) {
	cobra.CompErrorln(err.Error())
	return nil, cobra.ShellCompDirectiveError
}

func complete(ctx context.Context, p *op.Param) ([]cobra.Completion, cobra.ShellCompDirective) {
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
		return failedCompletion(err)
	}
	completions := make([]cobra.Completion, len(candidates))
	for i, c := range candidates {
		completions[i] = cobra.CompletionWithDesc(op.Clean(c.Value), op.Clean(c.Help))
	}
	return completions, cobra.ShellCompDirectiveNoFileComp
}

func (s *session) helpCommand() *cobra.Command {
	return &cobra.Command{
		Use: "help [COMMAND]...", Short: "Show how to use a command",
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
		Use: "completion SHELL", Short: "Print the completions of a shell",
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
				return s.misuse(c, fmt.Errorf("SHELL is one of %s", strings.Join(shellNames(), ", ")))
			}
			if err := shells[i].write(c.Root(), s.Out); err != nil {
				return fmt.Errorf("write the %s completions: %w", args[0], err)
			}
			return nil
		},
	}
}

func (s *session) manCommand() *cobra.Command {
	return &cobra.Command{
		Use: "man", Short: "Print the manual page", Hidden: true,
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			if _, err := s.Out.Write(s.manual(c.Root())); err != nil {
				return fmt.Errorf("write the manual page: %w", err)
			}
			return nil
		},
	}
}
