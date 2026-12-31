package commands

import (
	"github.com/stubbedev/lys/agents/internal/tui/skills"
)

// Argument represents a command argument with its metadata.
type (
	Argument struct {
		ID          string
		Title       string
		Description string
		Required    bool
	}
)

// MCPPrompt represents a custom command loaded from an MCP server.
type (
	MCPPrompt struct {
		ID          string
		Title       string
		Description string
		PromptID    string
		ClientID    string
		Arguments   []Argument
	}
)

// CustomCommand represents a user-defined custom command loaded from markdown files.
type (
	CustomCommand struct {
		ID        string
		Name      string
		Content   string
		Arguments []Argument
		// Skill is set when this command represents a user-invocable skill
		Skill *skills.Skill
		// Description is shown under the command in the palette.
		Description string
		// ArgumentHint is an explicit usage hint (argument-hint frontmatter)
		// overriding the one Spec derives from the arguments.
		ArgumentHint string
	}
)
