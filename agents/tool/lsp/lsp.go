// Package lsp is the tool that asks language servers about code. A server may
// run code of the project it reads, so none starts before the user trusts the
// project and lets it, and what steers a server is part of what they let.
package lsp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/locale"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/internal/standing"
	"github.com/stubbedev/lys/agents/internal/steer"
	"github.com/stubbedev/lys/agents/tool"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/agents/toolname"
	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/i18n"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/mcp"
)

const (
	ruleLSP = toolname.LSP
	// maxServers is how many servers a session has at most.
	maxServers = 8
	// maxPlaces is how many places an answer names.
	maxPlaces = 100
	maxLine   = 200
)

type action string

const (
	actionProblems   action = "diagnostics"
	actionSymbols    action = "symbols"
	actionDefinition action = "definition"
	actionReferences action = "references"
	actionRename     action = "rename"
	actionRestart    action = "restart"
)

type args struct {
	Action action `json:"action" enum:"diagnostics,symbols,definition,references,rename,restart" doc:"diagnostics are the problems of a file. symbols are those of a file, or with a query those of the project. rename changes every file that uses a symbol. restart is for a server that missed changes made outside of your tools."`
	Path   string `json:"path" doc:"A file, absolute or from the workspace. Its type chooses the server, and the symbol is looked for in it."`
	Symbol string `json:"symbol,omitempty" doc:"The name to define, find the uses of or rename, as it stands in the file."`
	Line   int    `json:"line,omitempty" doc:"The line the symbol is on, from 1, where the file has it on several."`
	Query  string `json:"query,omitempty" doc:"Part of the names that symbols looks for in the whole project."`
	Name   string `json:"new_name,omitempty" doc:"The name that rename gives the symbol."`
}

// Effects are what the servers are started by and told the time with.
type Effects struct {
	Start process.Starter
	Now   func() time.Time
}

// Kit makes the tool for the user of env, who has own. Its renames change
// files through all.
func Kit(own Own, env xdg.Env, all *files.Files, with Effects) tool.Kit {
	return func(_ context.Context, place tool.Place) (tool.Set, error) {
		s := &servers{
			own: own, place: place, bounds: files.NewBounds(place, env), files: all, start: with.Start,
			board: standing.New[key](with.Now, place.Host.ServersChanged), running: map[key]*client{},
		}
		return tool.Set{Tools: []tool.Tool{s.tool()}, Languages: []tool.LanguageServers{s}, Closers: []io.Closer{s}, Wrote: []func(string){s.wrote}}, nil
	}
}

// key is a server and the directory it works in.
type key struct{ name, root string }

// servers are the language servers of a session.
type servers struct {
	own    Own
	place  tool.Place
	bounds files.Bounds
	files  *files.Files
	start  process.Starter
	board  *standing.Board[key]

	// beside is what goes on beside the calls: servers that are told of a
	// change, and those that are being ended.
	beside sync.WaitGroup

	// changing is held while a server is started or ended, before mu, which is
	// held for no longer than it takes to look.
	changing sync.Mutex

	mu      sync.Mutex
	running map[key]*client
	closed  bool
}

// wanted is a server that a call needs.
type wanted struct {
	key
	kind    kind
	program string
	start   steer.Start
}

func (w wanted) claim() tool.Claim {
	return w.start.Claim(ruleLSP + config.MCPNounSeparator + w.name)
}

func (s *servers) tool() tool.Tool {
	return tool.Define(tool.Spec{
		Name: ruleLSP, Description: "Ask a language server about code: more exact than a search by text for where a name is defined or used, and the safe way to rename. " +
			"Once a server runs, you are told of the problems that your changes bring without asking.",
		Public: mcp.Public{Arguments: []string{"action", "path"}},
	}, s.plan)
}

func (s *servers) plan(ctx context.Context, a args) (tool.Plan, error) {
	if !s.place.Trusted() {
		return tool.Plan{}, errUntrusted
	}
	path, err := files.Resolve(s.place.Root, a.Path)
	if err != nil {
		return tool.Plan{}, err
	}
	if !files.Within(s.place.Root, path) {
		return tool.Plan{}, fmt.Errorf("%s is not in the workspace", path)
	}
	w, err := s.want(ctx, path)
	if err != nil {
		return tool.Plan{}, err
	}
	message := "agents-lsp"
	if !w.start.Known {
		message = "agents-lsp-start"
	}
	plan := tool.Plan{
		Action: locale.Text(message, i18n.Str("server", w.name), i18n.Str("path", s.shown(path)), i18n.Str("dir", w.root)),
		Claims: []tool.Claim{w.claim(), s.bounds.ReadClaim(path)},
	}
	do, err := s.action(a, path)
	if err != nil {
		return tool.Plan{}, err
	}
	if a.Action == actionRename {
		if !w.start.Known {
			return tool.Plan{}, fmt.Errorf("%s does not run yet; look up the references first, and rename then", w.name)
		}
		return s.planRename(ctx, w, plan, a, path)
	}
	plan.Run = func(ctx context.Context, _ func(string)) (tool.Output, error) {
		c, err := s.server(ctx, w, a.Action == actionRestart)
		if err != nil {
			return tool.Output{}, err
		}
		text, err := do(ctx, c)
		return tool.Output{Text: text}, err
	}
	return plan, nil
}

func (s *servers) shown(path string) string { return files.Shown(s.place.Root, path) }

func (s *servers) want(ctx context.Context, path string) (wanted, error) {
	known, err := load(s.own)
	if err != nil {
		return wanted{}, err
	}
	k, err := kindOf(known, path)
	if err != nil {
		return wanted{}, err
	}
	return s.wantIn(ctx, k, k.rootOf(s.place.Root, path))
}

// wantIn is the server k for the project at root.
func (s *servers) wantIn(ctx context.Context, k kind, root string) (w wanted, err error) {
	if s.place.Off(k.Name) {
		return wanted{}, tool.SwitchedOff(k.Name)
	}
	w = wanted{key: key{k.Name, root}, kind: k}
	if w.program, err = k.program(s.place.Root, s.place.Environ); err != nil {
		return wanted{}, err
	}
	w.start, err = steer.Plan(ctx, s.place.Consents, strings.Join([]string{ruleLSP, w.name, w.root}, " "), func() (string, error) {
		return k.digest(s.place.Root, w.root, w.program)
	})
	return w, err
}

// server is the server w, which the user has let start.
func (s *servers) server(ctx context.Context, w wanted, anew bool) (*client, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	c, others, closed := s.look(w.key)
	if closed {
		return nil, errors.New("the session has ended")
	}
	if s.place.Off(w.name) {
		return nil, tool.SwitchedOff(w.name)
	}
	if err := w.start.Allowed(ctx); err != nil {
		return nil, err
	}
	if c != nil {
		if !anew && !c.ended() && c.steered == w.start.Digest {
			return c, nil
		}
		s.drop(w.key, c, agentsapi.ServerIdle, "")
	}
	if others >= maxServers {
		return nil, fmt.Errorf("%d language servers run already, the most a session may have", maxServers)
	}
	s.board.Set(w.key, agentsapi.ServerStarting, "")
	c, err := s.dial(ctx, w)
	if err != nil {
		s.board.Set(w.key, agentsapi.ServerFailed, err.Error())
		return nil, err
	}
	s.mu.Lock()
	s.running[w.key] = c
	s.mu.Unlock()
	s.board.Set(w.key, agentsapi.ServerReady, "")
	s.beside.Go(func() { s.watch(w.key, c) })
	return c, nil
}

// look is the server at if it runs, how many others do, and whether the
// session has ended.
func (s *servers) look(at key) (c *client, others int, closed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, others = s.running[at], len(s.running)
	if c != nil {
		others--
	}
	return c, others, s.closed
}

// drop ends c, which runs as at and then stands as told, unless it was dropped
// before.
func (s *servers) drop(at key, c *client, state agentsapi.ServerState, problem string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running[at] != c {
		return
	}
	delete(s.running, at)
	s.board.Set(at, state, problem)
	s.beside.Go(func() { _ = c.Close() })
}

// watch waits until c, which runs as at, has ended. One that nobody ended has
// failed.
func (s *servers) watch(at key, c *client) {
	<-c.conn.Done()
	s.drop(at, c, agentsapi.ServerFailed, c.failed(fmt.Errorf("it ended: %w", c.conn.Err())).Error())
}

// telling is how long a server may take to hear of a change.
const telling = 10 * time.Second

// wrote tells the servers of a file that a tool wrote. A change of what
// steers a server ends it, for the user to be asked again before it reads
// that.
func (s *servers) wrote(path string) {
	s.changing.Lock()
	defer s.changing.Unlock()
	for at, c := range s.runs() {
		if !files.Within(at.root, path) && !files.Within(filepath.Dir(path), at.root) {
			continue
		}
		if slices.ContainsFunc(c.kind.Steers, func(name string) bool { return path == filepath.Join(filepath.Dir(path), filepath.Base(name)) }) {
			s.drop(at, c, agentsapi.ServerIdle, "")
			continue
		}
		if _, ok := c.kind.Language(path); !ok || !files.Within(at.root, path) {
			continue
		}
		s.tellOf(c, path)
	}
}

// tellOf tells c beside the caller that a tool wrote the file at path.
func (s *servers) tellOf(c *client, path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.beside.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), telling)
		defer cancel()
		if err := c.changed(ctx, path); err != nil && !c.ended() {
			s.place.Host.Note(fmt.Sprintf("%s was not told of the change of %s: %v", c.kind.Name, s.shown(path), err))
		}
	})
}

// runs are the servers that run.
func (s *servers) runs() map[key]*client {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.running)
}

// Close implements io.Closer: the servers end with the session.
func (s *servers) Close() error {
	s.changing.Lock()
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	for at, c := range s.runs() {
		s.drop(at, c, agentsapi.ServerIdle, "")
	}
	s.changing.Unlock()
	s.beside.Wait()
	return nil
}

// action is what a call asks of its server, checked.
func (s *servers) action(a args, path string) (func(ctx context.Context, c *client) (string, error), error) {
	if a.Line < 0 {
		return nil, fmt.Errorf("there is no line %d", a.Line)
	}
	needs := func(name, value string) error {
		if value == "" {
			return fmt.Errorf("%s needs %s", a.Action, name)
		}
		return nil
	}
	switch a.Action {
	case actionProblems:
		return func(ctx context.Context, c *client) (string, error) { return s.problems(ctx, c, path) }, nil
	case actionSymbols:
		return func(ctx context.Context, c *client) (string, error) { return s.symbols(ctx, c, path, a.Query) }, nil
	case actionDefinition:
		return func(ctx context.Context, c *client) (string, error) {
			return s.places(ctx, c, methodDefinition, a, path)
		}, needs("symbol", a.Symbol)
	case actionReferences:
		return func(ctx context.Context, c *client) (string, error) {
			return s.places(ctx, c, methodReferences, a, path)
		}, needs("symbol", a.Symbol)
	case actionRename:
		return nil, errors.Join(needs("symbol", a.Symbol), needs("new_name", a.Name))
	case actionRestart:
		return func(_ context.Context, c *client) (string, error) { return c.kind.Name + " runs anew.", nil }, nil
	}
	return nil, fmt.Errorf("there is no action %q", a.Action)
}

func (s *servers) problems(ctx context.Context, c *client, path string) (string, error) {
	found, done, err := c.check(ctx, path)
	if err != nil {
		return "", err
	}
	text := c.problems(path, found)
	switch {
	case !done:
		return strings.TrimSpace(text + fmt.Sprintf("\n[%s has not finished in %v; ask again later.]", c.kind.Name, checking)), nil
	case text == "":
		return fmt.Sprintf("%s finds no problems in %s.", c.kind.Name, s.shown(path)), nil
	}
	return text, nil
}

func (s *servers) symbols(ctx context.Context, c *client, path, query string) (string, error) {
	var out []string
	if query != "" {
		found, err := ask[[]symbol](ctx, c, methodSymbols, map[string]any{"query": query})
		if err != nil {
			return "", err
		}
		for _, f := range found {
			at, err := pathOf(f.Location.URI)
			if err != nil {
				continue
			}
			name := f.Name
			if f.Container != "" {
				name += " in " + f.Container
			}
			out = append(out, fmt.Sprintf("%s:%d: %s %s", s.shown(at), f.Location.Range.Start.Line+1, f.kind(), name))
		}
		return listed(out, fmt.Sprintf("No symbol matches %q.", query)), nil
	}
	if _, err := c.sync(ctx, path); err != nil {
		return "", err
	}
	found, err := ask[[]symbol](ctx, c, methodSymbolsOfFile, named(path))
	if err != nil {
		return "", err
	}
	return listed(outline(nil, found, ""), s.shown(path)+" has no symbols."), nil
}

const maxNested = 8

func outline(out []string, found []symbol, indent string) []string {
	for _, f := range found {
		at := f.Location.Range
		if f.Selection != nil {
			at = *f.Selection
		}
		out = append(out, fmt.Sprintf("%s%d: %s %s", indent, at.Start.Line+1, f.kind(), f.Name))
		if len(indent) < 2*maxNested {
			out = outline(out, f.Children, indent+"  ")
		}
	}
	return out
}

func listed(lines []string, none string) string {
	if len(lines) == 0 {
		return none
	}
	if over := len(lines) - maxPlaces; over > 0 {
		lines = append(lines[:maxPlaces:maxPlaces], fmt.Sprintf("[and %d more]", over))
	}
	return strings.Join(lines, "\n")
}

func named(path string) map[string]any {
	return map[string]any{"textDocument": map[string]any{"uri": uriOf(path)}}
}

// at is the params of a question about a symbol in the file at path.
func (s *servers) at(ctx context.Context, c *client, a args, path string, once bool) (map[string]any, error) {
	text, err := c.sync(ctx, path)
	if err != nil {
		return nil, err
	}
	found, err := occurrence(text, a.Symbol, a.Line, once)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", s.shown(path), err)
	}
	params := named(path)
	params["position"] = found
	return params, nil
}

// occurrence is where symbol is in text: on line, or without one on the
// first line that has it, and with once only when no other has.
func occurrence(text, symbol string, line int, once bool) (position, error) {
	if i := strings.LastIndexAny(symbol, ".:"); i >= 0 {
		symbol = symbol[i+1:]
	}
	if symbol == "" {
		return position{}, errors.New("the symbol has no name")
	}
	var found []position
	n := 0
	for held := range strings.Lines(text) {
		n++
		if line != 0 && n != line {
			continue
		}
		if at := nameIn(held, symbol); at >= 0 {
			found = append(found, position{Line: n - 1, Character: unitsOf(held[:at])})
		}
	}
	switch {
	case len(found) == 0 && line != 0:
		return position{}, fmt.Errorf("line %d does not have the name %q", line, symbol)
	case len(found) == 0:
		return position{}, fmt.Errorf("the name %q is not in the file", symbol)
	case once && len(found) > 1:
		lines := make([]string, 0, maxProblems)
		for _, f := range found[:min(len(found), maxProblems)] {
			lines = append(lines, strconv.Itoa(f.Line+1))
		}
		return position{}, fmt.Errorf("the name %q is on several lines (%s); say which line", symbol, strings.Join(lines, ", "))
	}
	return found[0], nil
}

// nameIn is where name is in line as a whole word, -1 for nowhere.
func nameIn(line, name string) int {
	for from := 0; ; {
		i := strings.Index(line[from:], name)
		if i < 0 {
			return -1
		}
		i += from
		before, _ := utf8.DecodeLastRuneInString(line[:i])
		after, _ := utf8.DecodeRuneInString(line[i+len(name):])
		if (i == 0 || !word(before)) && (i+len(name) == len(line) || !word(after)) {
			return i
		}
		from = i + len(name)
	}
}

func (s *servers) places(ctx context.Context, c *client, method string, a args, path string) (string, error) {
	params, err := s.at(ctx, c, a, path, false)
	if err != nil {
		return "", err
	}
	if method == methodReferences {
		params["context"] = map[string]any{"includeDeclaration": true}
	}
	data, err := ask[json.RawMessage](ctx, c, method, params)
	if err != nil {
		return "", err
	}
	found, err := locations(data)
	if err != nil {
		return "", err
	}
	texts := map[string]offsets{}
	out := make([]string, 0, len(found))
	for _, l := range found {
		at, err := pathOf(l.URI)
		if err != nil {
			continue
		}
		out = append(out, s.placed(texts, at, l.Range.Start))
	}
	return listed(out, fmt.Sprintf("%s finds no such place for %s.", c.kind.Name, a.Symbol)), nil
}

// placed is a place with its line, which is shown of files in the workspace
// alone.
func (s *servers) placed(texts map[string]offsets, path string, at position) string {
	where := fmt.Sprintf("%s:%d", s.shown(path), at.Line+1)
	if !files.Within(s.place.Root, path) {
		return where
	}
	text, ok := texts[path]
	if !ok {
		held, err := files.Text(path)
		if err != nil {
			return where
		}
		text = offsetsOf(held)
		texts[path] = text
	}
	if at.Line < 0 || at.Line >= len(text.lines) {
		return where
	}
	line := strings.TrimSpace(text.line(at.Line))
	if len(line) > maxLine {
		line = strings.ToValidUTF8(line[:maxLine], "") + "…"
	}
	return where + ": " + line
}
