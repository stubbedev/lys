package mcpserver

import (
	"context"
	"fmt"
	"net/http"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/signin"
)

// asker is the user as a server reaches them, which tool.Host is.
type asker interface {
	Ask(ctx context.Context, questions []agentsapi.Question) (replies []agentsapi.Reply, answered bool, err error)
	Note(text string)
}

// nobody is there to be asked.
type nobody struct{}

func (nobody) Ask(context.Context, []agentsapi.Question) ([]agentsapi.Reply, bool, error) {
	return nil, false, nil
}

func (nobody) Note(string) {}

// Lister lists the tools of the servers of the user outside of a session.
type Lister struct {
	own Own
	dialer
	dir     string
	environ []string
}

// NewLister lists for the user who has own. The programs it starts work in dir
// with the variables of environ.
func NewLister(own Own, start process.Starter, over http.RoundTripper, signer *signin.Signer, dir string, environ []string) Lister {
	return Lister{own: own, dialer: dialer{start, over, nobody{}, signer}, dir: dir, environ: environ}
}

// Tools starts the server of the user called name, on or off, and are all its
// tools, those among them that the user left out.
func (l Lister) Tools(ctx context.Context, name string) (tools []agentsapi.ServerTool, err error) {
	named, err := l.own()
	if err != nil {
		return nil, err
	}
	one, ok := named[name]
	if !ok {
		return nil, agentsapi.Errorf(agentsapi.CodeNotFound, "you have no MCP server %q", name)
	}
	one.OnlyTools, one.WithoutTools = nil, nil
	c, err := l.dial(ctx, server{name: name, entry: entryOf(one)}, "", l.dir, l.dir, l.environ, false)
	if err != nil {
		return nil, fmt.Errorf("start the MCP server %s: %w", name, err)
	}
	defer func() { _ = c.Close() }()
	found, err := c.list(ctx)
	if err != nil {
		return nil, fmt.Errorf("list the tools of the MCP server %s: %w", name, err)
	}
	tools = make([]agentsapi.ServerTool, len(found))
	for i, t := range found {
		tools[i] = agentsapi.ServerTool{Name: t.Name, Description: plainly(t.Description, maxText)}
	}
	return tools, nil
}
