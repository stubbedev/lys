// Package toollist is the names of the tools that lys-mcp serves, for a
// program that shows them and links none of what they do. ctl/reference writes
// them from the operations.
package toollist

import (
	_ "embed"
	"strings"

	"github.com/stubbedev/lys/desktop/config"
)

// File is where the names are in the source tree.
const File = "mcp/toollist/tools.txt"

//go:embed tools.txt
var names string

// Group is a group of tools, called as the noun whose operations they are.
type Group struct {
	Name  string
	Tools []string
}

// Groups is the groups that lys-mcp serves while no rule denies one, by name.
func Groups() []Group {
	var groups []Group
	for tool := range strings.FieldsSeq(names) {
		noun, _, _ := strings.Cut(tool, config.MCPNounSeparator)
		if len(groups) == 0 || groups[len(groups)-1].Name != noun {
			groups = append(groups, Group{Name: noun})
		}
		last := &groups[len(groups)-1]
		last.Tools = append(last.Tools, tool)
	}
	return groups
}

// Format is the content of File for groups.
func Format(groups []Group) []byte {
	var text strings.Builder
	for _, group := range groups {
		for _, tool := range group.Tools {
			text.WriteString(tool + "\n")
		}
	}
	return []byte(text.String())
}
