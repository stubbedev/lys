package main

import (
	"github.com/stubbedev/lys/ctl/identity"
	"github.com/stubbedev/lys/ctl/internal/markdown"
	"github.com/stubbedev/lys/mcp"
	mcpidentity "github.com/stubbedev/lys/mcp/identity"
	"github.com/stubbedev/lys/mcp/toollist"
)

// toolPage is the page of the tools that lys-mcp serves, a table for each
// group.
func toolPage(groups []mcp.Group) []byte {
	page := markdown.New("Tools", "Tools")
	page.Paragraph("Every tool of " + markdown.Code(mcpidentity.Name) + " as a client is told of it. A " +
		markdown.Code("read") + " tool changes nothing, what a " + markdown.Code("write") + " tool changes can be changed back, and a " +
		markdown.Code("destructive") + " one asks before it runs, whatever the rules say. Each is the operation of " +
		markdown.Code(identity.Name) + " that its heading links to.")
	for _, group := range groups {
		page.Heading(group.Name)
		page.Paragraph(markdown.Link(markdown.Code(identity.Name+" "+group.Name), pages+group.Name))
		var rows [][]string
		for _, tool := range group.Tools {
			rows = append(rows, []string{markdown.Code(tool.Name), tool.Effect.String(), markdown.Text(tool.Description)})
		}
		page.Table([]string{"Tool", "Effect", "What it does"}, rows)
	}
	return page.End()
}

func toolNames(groups []mcp.Group) []toollist.Group {
	names := make([]toollist.Group, len(groups))
	for i, group := range groups {
		names[i].Name = group.Name
		for _, tool := range group.Tools {
			names[i].Tools = append(names[i].Tools, tool.Name)
		}
	}
	return names
}
