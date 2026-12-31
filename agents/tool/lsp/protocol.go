package lsp

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// The methods of the protocol that are spoken.
const (
	methodInitialize    = "initialize"
	methodInitialized   = "initialized"
	methodShutdown      = "shutdown"
	methodExit          = "exit"
	methodCancel        = "$/cancelRequest"
	methodOpened        = "textDocument/didOpen"
	methodChanged       = "textDocument/didChange"
	methodClosed        = "textDocument/didClose"
	methodPublish       = "textDocument/publishDiagnostics"
	methodDefinition    = "textDocument/definition"
	methodReferences    = "textDocument/references"
	methodRename        = "textDocument/rename"
	methodSymbolsOfFile = "textDocument/documentSymbol"
	methodSymbols       = "workspace/symbol"
	methodConfiguration = "workspace/configuration"
	methodSettings      = "workspace/didChangeConfiguration"
	methodFolders       = "workspace/workspaceFolders"
	methodProgress      = "window/workDoneProgress/create"
	methodRegister      = "client/registerCapability"
	methodUnregister    = "client/unregisterCapability"
	methodWatched       = "workspace/didChangeWatchedFiles"
)

// refreshes ends the requests to ask again for what a client draws.
const refreshes = "/refresh"

type position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type span struct {
	Start position `json:"start"`
	End   position `json:"end"`
}

type location struct {
	URI   string `json:"uri"`
	Range span   `json:"range"`
}

// anyLocation is a Location or a LocationLink.
type anyLocation struct {
	location
	TargetURI   string `json:"targetUri"`
	TargetRange span   `json:"targetSelectionRange"`
}

// locations reads the answer to a definition: null, one location or a list.
func locations(data json.RawMessage) ([]location, error) {
	var many []anyLocation
	if err := json.Unmarshal(data, &many); err != nil {
		var one anyLocation
		if json.Unmarshal(data, &one) != nil {
			return nil, fmt.Errorf("read the locations: %w", err)
		}
		many = []anyLocation{one}
	}
	out := make([]location, len(many))
	for i, l := range many {
		if out[i] = l.location; l.TargetURI != "" {
			out[i] = location{URI: l.TargetURI, Range: l.TargetRange}
		}
	}
	return out, nil
}

type severity int

const (
	severityError   severity = 1
	severityWarning severity = 2
	severityInfo    severity = 3
)

func (s severity) String() string {
	switch s {
	case severityError:
		return "error"
	case severityWarning:
		return "warning"
	case severityInfo:
		return "info"
	}
	return "hint"
}

type diagnostic struct {
	Range    span     `json:"range"`
	Severity severity `json:"severity"`
	Source   string   `json:"source"`
	Message  string   `json:"message"`
}

type published struct {
	URI         string       `json:"uri"`
	Version     *int         `json:"version"`
	Diagnostics []diagnostic `json:"diagnostics"`
}

// symbol is a SymbolInformation, a WorkspaceSymbol or a DocumentSymbol.
type symbol struct {
	Name      string   `json:"name"`
	Kind      int      `json:"kind"`
	Container string   `json:"containerName"`
	Location  location `json:"location"`
	Selection *span    `json:"selectionRange"`
	Children  []symbol `json:"children"`
}

// symbolKinds are the names of the kinds of symbols, by their numbers.
var symbolKinds = []string{
	"symbol", "file", "module", "namespace", "package", "class", "method", "property", "field", "constructor", "enum", "interface", "function",
	"variable", "constant", "string", "number", "boolean", "array", "object", "key", "null", "enum member", "struct", "event", "operator", "type parameter",
}

func (s symbol) kind() string {
	if s.Kind < 0 || s.Kind >= len(symbolKinds) {
		return symbolKinds[0]
	}
	return symbolKinds[s.Kind]
}

type textEdit struct {
	Range   span   `json:"range"`
	NewText string `json:"newText"`
}

// workspaceEdit is what a rename changes.
type workspaceEdit struct {
	Changes         map[string][]textEdit `json:"changes"`
	DocumentChanges []documentChange      `json:"documentChanges"`
}

// documentChange is the edits of a file, or with a Kind the making, renaming
// or deleting of one.
type documentChange struct {
	Kind         string `json:"kind"`
	TextDocument struct {
		URI string `json:"uri"`
	} `json:"textDocument"`
	Edits []textEdit `json:"edits"`
}

func uriOf(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }

func pathOf(uri string) (string, error) {
	u, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("read the uri: %w", err)
	}
	if u.Scheme != "file" || u.Host != "" || !filepath.IsAbs(u.Path) {
		return "", fmt.Errorf("%q is no file here", uri)
	}
	return filepath.Clean(u.Path), nil
}

// offsets are the places in a text where its lines begin.
type offsets struct {
	text  string
	lines []int
}

func offsetsOf(text string) offsets {
	o := offsets{text: text, lines: []int{0}}
	for i := range len(text) {
		if text[i] == '\n' {
			o.lines = append(o.lines, i+1)
		}
	}
	return o
}

func (o offsets) line(n int) string {
	end := len(o.text)
	if n+1 < len(o.lines) {
		end = o.lines[n+1]
	}
	return strings.TrimRight(o.text[o.lines[n]:end], "\r\n")
}

// at is the byte that p, which counts in UTF-16, is at.
func (o offsets) at(p position) (int, error) {
	if p.Line == len(o.lines) && p.Character == 0 {
		return len(o.text), nil
	}
	if p.Line < 0 || p.Line >= len(o.lines) || p.Character < 0 {
		return 0, fmt.Errorf("line %d is not in the file", p.Line+1)
	}
	line, units := o.line(p.Line), 0
	for i, r := range line {
		if units >= p.Character {
			return o.lines[p.Line] + i, nil
		}
		units += max(1, utf16.RuneLen(r))
	}
	return o.lines[p.Line] + len(line), nil
}

// unitsOf is how long text is in UTF-16.
func unitsOf(text string) int {
	n := 0
	for _, r := range text {
		n += max(1, utf16.RuneLen(r))
	}
	return n
}

// column is where in a line the UTF-16 place character is, as people count:
// characters from 1.
func column(line string, character int) int {
	units, n := 0, 1
	for _, r := range line {
		if units >= character {
			break
		}
		units += max(1, utf16.RuneLen(r))
		n++
	}
	return n
}

// word reports a rune that names are made of.
func word(r rune) bool {
	return r == '_' || r >= utf8.RuneSelf || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}
