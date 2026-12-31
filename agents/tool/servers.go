package tool

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"

	"github.com/stubbedev/lys/agents/agentsapi"
)

// NoServer is that there is no server called name.
func NoServer(name string) error {
	return agentsapi.Errorf(agentsapi.CodeNotFound, "the session has no server %q", name)
}

// SwitchedOff is why the server called name is not started.
func SwitchedOff(name string) error {
	return agentsapi.Errorf(agentsapi.CodeInvalid, "the user switched %s off for this session", name)
}

// Allows reports as an error that the user's rules deny a plan that the user
// makes themselves.
type Allows func(ctx context.Context, plan Plan) error

// Servers are what a kit starts for its tools, for the user to look after.
type Servers interface {
	// Restart ends the server called name if it runs, and starts it once
	// allows has let it. It is ErrNotFound for one there is not.
	Restart(ctx context.Context, name string, allows Allows) error
	// Switched is that Place.Off has another answer for the server called
	// name. One that is off is ended, which is not waited for.
	Switched(name string)
}

// LanguageServers are the language servers of a session.
type LanguageServers interface {
	Servers
	States(ctx context.Context) ([]agentsapi.LanguageServer, error)
	// Diagnostics are what each server that runs finds in each file, so a file
	// may be there more than once.
	Diagnostics() []agentsapi.FileDiagnostics
}

// ContextServers are the MCP servers of a session.
type ContextServers interface {
	Servers
	States(ctx context.Context) ([]agentsapi.ContextServer, error)
	// Resources are those of the servers that run.
	Resources(ctx context.Context) ([]agentsapi.Resource, error)
	// Read reads a resource of a server that runs, once allows has let it.
	Read(ctx context.Context, server, uri string, allows Allows) (agentsapi.File, error)
}

// Servers are all that the tools started, or may.
func (s Set) Servers() []Servers {
	out := make([]Servers, 0, len(s.Languages)+len(s.Contexts))
	for _, l := range s.Languages {
		out = append(out, l)
	}
	for _, c := range s.Contexts {
		out = append(out, c)
	}
	return out
}

func servedBy[Kit Servers, Item any](kits []Kit, list func(Kit) ([]Item, error)) ([]Item, error) {
	var all []Item
	for _, kit := range kits {
		some, err := list(kit)
		if err != nil {
			return nil, err
		}
		all = append(all, some...)
	}
	return all, nil
}

// LanguageServers are how the language servers of all the tools stand.
func (s Set) LanguageServers(ctx context.Context) ([]agentsapi.LanguageServer, error) {
	return servedBy(s.Languages, func(l LanguageServers) ([]agentsapi.LanguageServer, error) { return l.States(ctx) })
}

// ContextServers are how the MCP servers of all the tools stand.
func (s Set) ContextServers(ctx context.Context) ([]agentsapi.ContextServer, error) {
	return servedBy(s.Contexts, func(c ContextServers) ([]agentsapi.ContextServer, error) { return c.States(ctx) })
}

// Resources are those of all the MCP servers that run.
func (s Set) Resources(ctx context.Context) ([]agentsapi.Resource, error) {
	return servedBy(s.Contexts, func(c ContextServers) ([]agentsapi.Resource, error) { return c.Resources(ctx) })
}

// RestartLanguageServer starts a language server of any of the tools anew.
func (s Set) RestartLanguageServer(ctx context.Context, name string, allows Allows) error {
	return restart(ctx, s.Languages, name, allows)
}

// ReconnectServer starts an MCP server of any of the tools anew.
func (s Set) ReconnectServer(ctx context.Context, name string, allows Allows) error {
	return restart(ctx, s.Contexts, name, allows)
}

func restart[Kit Servers](ctx context.Context, kits []Kit, name string, allows Allows) error {
	err := NoServer(name)
	for _, kit := range kits {
		if err = kit.Restart(ctx, name, allows); !errors.Is(err, agentsapi.ErrNotFound) {
			return err
		}
	}
	return err
}

// ReadResource reads a resource of an MCP server of any of the tools.
func (s Set) ReadResource(ctx context.Context, server, uri string, allows Allows) (agentsapi.File, error) {
	err := NoServer(server)
	for _, c := range s.Contexts {
		var f agentsapi.File
		if f, err = c.Read(ctx, server, uri, allows); !errors.Is(err, agentsapi.ErrNotFound) {
			return f, err
		}
	}
	return agentsapi.File{}, err
}

// FileDiagnostics are the files in which the language servers that run find
// anything, summed over the servers, by their paths.
func (s Set) FileDiagnostics() []agentsapi.FileDiagnostics {
	found := map[string]agentsapi.FileDiagnostics{}
	for _, l := range s.Languages {
		for _, f := range l.Diagnostics() {
			sum := found[f.Path]
			sum.Path = f.Path
			sum.Errors += f.Errors
			sum.Warnings += f.Warnings
			sum.Infos += f.Infos
			sum.Hints += f.Hints
			found[f.Path] = sum
		}
	}
	maps.DeleteFunc(found, func(path string, f agentsapi.FileDiagnostics) bool { return f == agentsapi.FileDiagnostics{Path: path} })
	return slices.SortedFunc(maps.Values(found), func(a, b agentsapi.FileDiagnostics) int { return cmp.Compare(a.Path, b.Path) })
}
