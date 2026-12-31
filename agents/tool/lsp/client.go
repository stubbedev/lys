package lsp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/lys/agents/agentsapi"
	"github.com/stubbedev/lys/agents/internal/process"
	"github.com/stubbedev/lys/agents/tool/files"
	"github.com/stubbedev/lys/lib/jsonrpc"
)

const (
	// maxMessage is the longest message a server may send.
	maxMessage = 32 << 20
	// starting is how long a server may take to begin, and ending to be told
	// that it is over.
	starting = 30 * time.Second
	ending   = 2 * time.Second
	// maxOpen is how many files a server is held to have open.
	maxOpen = 64
	// maxPublished is of how many files the problems are kept.
	maxPublished = 2_000
)

// document is a file as the server was told of it.
type document struct {
	version int
	text    string
	used    int
	// heard is that the server told of the problems of this version.
	heard bool
}

// client is a language server that runs.
type client struct {
	// steered is the digest it was started with.
	steered string
	kind    kind
	root    string
	server  process.Server
	conn    *jsonrpc.Conn
	note    func(text string)
	shown   func(path string) string
	// found hears that a file has more or fewer problems of a kind.
	found func()

	// syncing keeps what the server is told of files in order.
	syncing sync.Mutex

	mu        sync.Mutex
	open      map[string]*document
	uses      int
	published map[string][]diagnostic
	// wrote is that a file was changed, after which new problems are told of.
	wrote bool
	// news is closed and made anew each time problems are published.
	news chan struct{}
}

var _ jsonrpc.Handler = (*client)(nil)

// dial starts the server w and has it begin.
func (s *servers) dial(ctx context.Context, w wanted) (*client, error) {
	server, err := s.start(process.Command{Path: w.program, Args: w.kind.Command[1:], Dir: w.root, Env: append(slices.Clone(s.place.Environ), w.kind.Env...)})
	if err != nil {
		return nil, err
	}
	k := w.kind
	c := &client{
		steered: w.start.Digest, kind: k, root: w.root, server: server, note: s.place.Host.Note, shown: s.shown, found: s.place.Host.ServersChanged,
		open: map[string]*document{}, published: map[string][]diagnostic{}, news: make(chan struct{}),
	}
	c.conn = jsonrpc.Open(context.WithoutCancel(ctx), jsonrpc.Headers(server, server, maxMessage), c, func(id int64) (string, any) {
		return methodCancel, map[string]any{"id": id}
	})
	ctx, cancel := context.WithTimeoutCause(ctx, starting, fmt.Errorf("it did not begin within %v", starting))
	defer cancel()
	if err := c.conn.Call(ctx, methodInitialize, c.greeting(), nil); err != nil {
		return nil, errors.Join(c.failed(err), server.Close())
	}
	if err := c.conn.Notify(ctx, methodInitialized, struct{}{}); err != nil {
		return nil, errors.Join(c.failed(err), server.Close())
	}
	if k.Settings != nil {
		if err := c.conn.Notify(ctx, methodSettings, map[string]any{"settings": k.Settings}); err != nil {
			return nil, errors.Join(c.failed(err), server.Close())
		}
	}
	return c, nil
}

func (c *client) greeting() map[string]any {
	uri := uriOf(c.root)
	return map[string]any{
		"processId": os.Getpid(), "rootUri": uri, "workspaceFolders": []any{c.folder()}, "initializationOptions": c.kind.Options,
		"capabilities": map[string]any{
			"general": map[string]any{"positionEncodings": []string{"utf-16"}},
			"workspace": map[string]any{
				"configuration": true, "workspaceFolders": true, "workspaceEdit": map[string]any{"documentChanges": true},
				"didChangeWatchedFiles": map[string]any{"dynamicRegistration": true},
			},
			"textDocument": map[string]any{
				"publishDiagnostics": map[string]any{"versionSupport": true},
				"definition":         map[string]any{"linkSupport": true},
				"documentSymbol":     map[string]any{"hierarchicalDocumentSymbolSupport": true},
			},
			"window": map[string]any{"workDoneProgress": true},
		},
	}
}

func (c *client) folder() map[string]any {
	return map[string]any{"uri": uriOf(c.root), "name": c.kind.Name}
}

// failed is err with the end of what the server had to say, when it ended.
func (c *client) failed(err error) error {
	if said := c.server.Said(); said != "" && c.conn.Err() != nil {
		return fmt.Errorf("%s: %w; it wrote: %s", c.kind.Name, err, said)
	}
	return fmt.Errorf("%s: %w", c.kind.Name, err)
}

func (c *client) ended() bool { return c.conn.Err() != nil }

// Close ends the server, which is asked to first.
func (c *client) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), ending)
	defer cancel()
	if c.conn.Call(ctx, methodShutdown, nil, nil) == nil {
		_ = c.conn.Notify(ctx, methodExit, nil)
	}
	return c.server.Close()
}

// Request implements jsonrpc.Handler.
func (c *client) Request(_ context.Context, method string, params json.RawMessage) (any, error) {
	switch {
	case method == methodConfiguration:
		var asked struct {
			Items []struct {
				Section string `json:"section"`
			} `json:"items"`
		}
		if err := json.Unmarshal(params, &asked); err != nil {
			return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: err.Error()}
		}
		settings := make([]any, len(asked.Items))
		for i, item := range asked.Items {
			settings[i] = section(c.kind.Settings, item.Section)
		}
		return settings, nil
	case method == methodFolders:
		return []any{c.folder()}, nil
	case method == methodProgress, method == methodRegister, method == methodUnregister, strings.HasSuffix(method, refreshes):
		return nil, nil
	}
	return nil, &jsonrpc.Error{Code: jsonrpc.CodeMethodNotFound, Message: "this client does not know " + method}
}

// Notified implements jsonrpc.Handler.
func (c *client) Notified(method string, params json.RawMessage) {
	if method != methodPublish {
		return
	}
	var p published
	if json.Unmarshal(params, &p) != nil {
		return
	}
	path, err := pathOf(p.URI)
	if err != nil {
		return
	}
	slices.SortStableFunc(p.Diagnostics, func(a, b diagnostic) int {
		return cmp.Or(cmp.Compare(a.Severity, b.Severity), cmp.Compare(a.Range.Start.Line, b.Range.Start.Line), cmp.Compare(a.Range.Start.Character, b.Range.Start.Character))
	})
	c.mu.Lock()
	before, known := c.published[path]
	switch {
	case len(p.Diagnostics) == 0:
		delete(c.published, path)
	case known || len(c.published) < maxPublished:
		c.published[path] = p.Diagnostics
	}
	if doc := c.open[path]; doc != nil && (p.Version == nil || *p.Version == doc.version) {
		doc.heard = true
	}
	close(c.news)
	c.news = make(chan struct{})
	tell := c.wrote
	c.mu.Unlock()
	if counted(path, before) != counted(path, p.Diagnostics) {
		c.found()
	}
	if tell {
		if text := c.problems(path, added(before, p.Diagnostics)); text != "" {
			c.note(fmt.Sprintf("%s finds what was not there before:\n%s", c.kind.Name, text))
		}
	}
}

// counted is how many problems of each kind found has for the file at path.
func counted(path string, found []diagnostic) agentsapi.FileDiagnostics {
	out := agentsapi.FileDiagnostics{Path: path}
	for _, d := range found {
		switch d.Severity {
		case severityError:
			out.Errors++
		case severityWarning:
			out.Warnings++
		case severityInfo:
			out.Infos++
		default:
			out.Hints++
		}
	}
	return out
}

// diagnostics are the files in which it finds problems.
func (c *client) diagnostics() []agentsapi.FileDiagnostics {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]agentsapi.FileDiagnostics, 0, len(c.published))
	for path, found := range c.published {
		out = append(out, counted(path, found))
	}
	return out
}

// added are the errors and warnings in now that were not in before, wherever
// in the file they were.
func added(before, now []diagnostic) []diagnostic {
	type same struct {
		severity severity
		message  string
	}
	had := map[same]int{}
	for _, d := range before {
		had[same{d.Severity, d.Message}]++
	}
	var out []diagnostic
	for _, d := range now {
		key := same{d.Severity, d.Message}
		if had[key]--; had[key] < 0 && d.Severity <= severityWarning {
			out = append(out, d)
		}
	}
	return out
}

// maxProblems is how many problems of one file are told.
const maxProblems = 10

func (c *client) problems(path string, found []diagnostic) string {
	if len(found) == 0 {
		return ""
	}
	var text offsets
	if held, err := files.Text(path); err == nil {
		text = offsetsOf(held)
	}
	lines := make([]string, 0, min(len(found), maxProblems)+1)
	for i, d := range found {
		if i == maxProblems {
			lines = append(lines, fmt.Sprintf("[and %d more in %s]", len(found)-i, c.shown(path)))
			break
		}
		at := d.Range.Start.Character + 1
		if d.Range.Start.Line >= 0 && d.Range.Start.Line < len(text.lines) {
			at = column(text.line(d.Range.Start.Line), d.Range.Start.Character)
		}
		lines = append(lines, fmt.Sprintf("%s:%d:%d: %s: %s", c.shown(path), d.Range.Start.Line+1, at, d.Severity, strings.ReplaceAll(d.Message, "\n", "\n    ")))
	}
	return strings.Join(lines, "\n")
}

// sync tells the server what the file at path holds now, and is that text.
func (c *client) sync(ctx context.Context, path string) (string, error) {
	c.syncing.Lock()
	defer c.syncing.Unlock()
	return c.tell(ctx, path)
}

// tell is sync for a caller that holds c.syncing.
func (c *client) tell(ctx context.Context, path string) (string, error) {
	text, err := files.Text(path)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.uses++
	doc := c.open[path]
	if doc != nil {
		doc.used = c.uses
	}
	c.mu.Unlock()
	if doc != nil && doc.text == text {
		return text, nil
	}
	if doc == nil {
		language, _ := c.kind.Language(path)
		if err := c.forget(ctx); err != nil {
			return "", err
		}
		c.mu.Lock()
		c.open[path] = &document{version: 1, text: text, used: c.uses}
		c.mu.Unlock()
		return text, c.conn.Notify(ctx, methodOpened, map[string]any{
			"textDocument": map[string]any{"uri": uriOf(path), "languageId": language, "version": 1, "text": text},
		})
	}
	c.mu.Lock()
	doc.text, doc.heard = text, false
	doc.version++
	version := doc.version
	c.mu.Unlock()
	return text, c.conn.Notify(ctx, methodChanged, map[string]any{
		"textDocument": map[string]any{"uri": uriOf(path), "version": version}, "contentChanges": []any{map[string]any{"text": text}},
	})
}

// forget closes the file that was not used the longest when too many are
// open.
func (c *client) forget(ctx context.Context) error {
	c.mu.Lock()
	if len(c.open) < maxOpen {
		c.mu.Unlock()
		return nil
	}
	oldest := slices.MinFunc(slices.Collect(maps.Keys(c.open)), func(a, b string) int { return cmp.Compare(c.open[a].used, c.open[b].used) })
	delete(c.open, oldest)
	c.mu.Unlock()
	return c.conn.Notify(ctx, methodClosed, map[string]any{"textDocument": map[string]any{"uri": uriOf(oldest)}})
}

// syncOpen tells the server of the open files that changed. One that is gone
// is closed.
func (c *client) syncOpen(ctx context.Context) error {
	c.syncing.Lock()
	defer c.syncing.Unlock()
	c.mu.Lock()
	paths := slices.Sorted(maps.Keys(c.open))
	c.mu.Unlock()
	for _, path := range paths {
		if _, err := os.Stat(path); err == nil {
			if _, err := c.tell(ctx, path); err != nil {
				return err
			}
			continue
		}
		c.mu.Lock()
		delete(c.open, path)
		c.mu.Unlock()
		if err := c.conn.Notify(ctx, methodClosed, map[string]any{"textDocument": map[string]any{"uri": uriOf(path)}}); err != nil {
			return err
		}
	}
	return nil
}

// changedKind is a file that changed, as the protocol counts.
const changedKind = 2

// changed tells the server of a file that a tool wrote, after which new
// problems are told to the model.
func (c *client) changed(ctx context.Context, path string) error {
	c.mu.Lock()
	c.wrote = true
	c.mu.Unlock()
	if _, err := c.sync(ctx, path); err != nil {
		return err
	}
	return c.conn.Notify(ctx, methodWatched, map[string]any{"changes": []any{map[string]any{"uri": uriOf(path), "type": changedKind}}})
}

const (
	// checking is how long problems are waited for, and settled how long
	// nothing new must come for them to be all.
	checking = 30 * time.Second
	settled  = 500 * time.Millisecond
)

// check is the problems of the file at path. Done is false when the server
// did not tell in time.
func (c *client) check(ctx context.Context, path string) (found []diagnostic, done bool, err error) {
	if _, err := c.sync(ctx, path); err != nil {
		return nil, false, err
	}
	late := time.After(checking)
	for {
		c.mu.Lock()
		doc := c.open[path]
		heard, news := doc != nil && doc.heard, c.news
		found = c.published[path]
		c.mu.Unlock()
		var quiet <-chan time.Time
		if heard {
			quiet = time.After(settled)
		}
		select {
		case <-news:
		case <-quiet:
			return found, true, nil
		case <-late:
			return found, heard, nil
		case <-c.conn.Done():
			return nil, false, c.failed(c.conn.Err())
		case <-ctx.Done():
			return nil, false, context.Cause(ctx)
		}
	}
}

// asking is how long a server may take to answer.
const asking = time.Minute

func ask[Result any](ctx context.Context, c *client, method string, params any) (Result, error) {
	var out Result
	ctx, cancel := context.WithTimeoutCause(ctx, asking, fmt.Errorf("it did not answer in %v", asking))
	defer cancel()
	if err := c.syncOpen(ctx); err != nil {
		return out, c.failed(err)
	}
	if err := c.conn.Call(ctx, method, params, &out); err != nil {
		return out, c.failed(err)
	}
	return out, nil
}
