package main

import (
	"github.com/stubbedev/lys/shell/internal/cli"
)

// completionsCommand prints the completion script for the named shell, generated from the same tree that parses.
func completionsCommand(root *cli.Command) *cli.Command {
	return &cli.Command{
		Name:  "completions",
		About: "Generate shell completions",
		Args: []*cli.Arg{
			{ID: "shell", Required: true, Value: cli.Enum(cli.CompletionShells...), Help: "Shell to generate completions for"},
		},
		Run: func(m *cli.Matches) error {
			shell, _ := cli.Value[string](m, "shell")
			return cli.WriteCompletions(m.Stdout(), root, shell)
		},
	}
}
