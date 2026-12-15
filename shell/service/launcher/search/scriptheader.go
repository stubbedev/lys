package search

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

const (
	// scriptHeaderBytes is how far into a file its directives may sit.
	scriptHeaderBytes = 8 << 10
	// scriptDirective leads each header line.
	scriptDirective = "@lys."
	// scriptRefreshMin is the shortest refresh an inline script takes, so
	// a typo does not run it every second.
	scriptRefreshMin = 10 * time.Second
)

// ScriptMode is how a script command takes part in the list.
type ScriptMode uint8

// The script modes.
const (
	// ScriptCommand is a row that runs the script when chosen.
	ScriptCommand ScriptMode = iota
	// ScriptList opens a level of its own listing the rows the script
	// prints as JSON for each query.
	ScriptList
	// ScriptInline shows the first line the script prints as its row's
	// subtitle, run again on its refresh schedule.
	ScriptInline
)

// ScriptOutput says what happens to a script command's run.
type ScriptOutput uint8

// The script output modes.
const (
	// ScriptSilent runs it detached; nobody reads its output.
	ScriptSilent ScriptOutput = iota
	// ScriptTerminal runs it in a terminal.
	ScriptTerminal
	// ScriptCopy waits for it and copies its stdout.
	ScriptCopy
	// ScriptDetail waits for it and shows its stdout in the preview pane
	// as Markdown.
	ScriptDetail
)

// ScriptArgKind is the kind of value an argument takes, and the field
// its form shows for it.
type ScriptArgKind uint8

// The argument kinds.
const (
	ArgText ScriptArgKind = iota
	ArgPassword
	ArgDropdown
	ArgFile
	ArgDate
	ArgCheckbox
	// ArgSelection is text, given the primary selection when the script
	// runs from `lys-shell launcher -show selection`.
	ArgSelection
)

// scriptModes, scriptOutputs and scriptArgKinds are each directive's
// words, in the order its error lists them.
var (
	scriptModes    = []named[ScriptMode]{{"command", ScriptCommand}, {"list", ScriptList}, {"inline", ScriptInline}}
	scriptOutputs  = []named[ScriptOutput]{{"silent", ScriptSilent}, {"terminal", ScriptTerminal}, {"copy", ScriptCopy}, {"detail", ScriptDetail}}
	scriptArgKinds = []named[ScriptArgKind]{
		{"text", ArgText}, {"password", ArgPassword}, {"dropdown", ArgDropdown}, {"file", ArgFile}, {"date", ArgDate}, {"checkbox", ArgCheckbox}, {"selection", ArgSelection},
	}
)

// named is a value and the word a header names it by.
type named[T comparable] struct {
	word  string
	value T
}

// lookup is the value word names among values.
func lookup[T comparable](values []named[T], word string) (T, bool) {
	for _, n := range values {
		if n.word == word {
			return n.value, true
		}
	}
	var none T
	return none, false
}

// wordsOf lists values' words, for an error.
func wordsOf[T comparable](values []named[T]) string {
	out := make([]string, len(values))
	for i, n := range values {
		out[i] = n.word
	}
	return strings.Join(out, ", ")
}

// ScriptArg is one argument a script asks for: its name, the kind of
// value it takes, whether it may be left empty, and a dropdown's
// options.
type ScriptArg struct {
	Name     string
	Kind     ScriptArgKind
	Optional bool
	Options  []string
}

// Script is one script command, as its header says.
type Script struct {
	Path, Title, Subtitle, Keywords, Icon string
	Mode                                  ScriptMode
	Output                                ScriptOutput
	// Refresh is how often an inline script runs again.
	Refresh time.Duration
	Args    []ScriptArg
}

// scriptHeader is a header as it is read: the script, and which of the
// directives that must agree were given.
type scriptHeader struct {
	s         Script
	outputSet bool
}

// directive reads one directive into h, value its text.
type directive func(h *scriptHeader, value string) error

// directives are the header's directives by name.
var directives = map[string]directive{
	"title":    func(h *scriptHeader, v string) error { h.s.Title = v; return nil },
	"subtitle": func(h *scriptHeader, v string) error { h.s.Subtitle = v; return nil },
	"keywords": func(h *scriptHeader, v string) error { h.s.Keywords = v; return nil },
	"icon":     func(h *scriptHeader, v string) error { h.s.Icon = v; return nil },
	"mode": func(h *scriptHeader, v string) error {
		m, ok := lookup(scriptModes, v)
		if !ok {
			return fmt.Errorf("@lys.mode must be one of %s, not %q", wordsOf(scriptModes), v)
		}
		h.s.Mode = m
		return nil
	},
	"output": func(h *scriptHeader, v string) error {
		o, ok := lookup(scriptOutputs, v)
		if !ok {
			return fmt.Errorf("@lys.output must be one of %s, not %q", wordsOf(scriptOutputs), v)
		}
		h.s.Output, h.outputSet = o, true
		return nil
	},
	"refresh": func(h *scriptHeader, v string) error {
		d, ok := parseLength(v, timerUnits)
		if !ok || d < scriptRefreshMin {
			return fmt.Errorf("@lys.refresh takes a length of at least %s such as 10m or 1h30m, not %q", scriptRefreshMin, v)
		}
		h.s.Refresh = d
		return nil
	},
	"argument": parseArgument,
	"option":   parseOption,
}

// parseArgument reads `name [kind] [optional]`.
func parseArgument(h *scriptHeader, v string) error {
	fields := strings.Fields(v)
	if len(fields) == 0 || len(fields) > 3 {
		return fmt.Errorf("@lys.argument takes a name, optionally a kind (%s) and the word optional: %q", wordsOf(scriptArgKinds), v)
	}
	arg := ScriptArg{Name: fields[0]}
	if slices.ContainsFunc(h.s.Args, func(a ScriptArg) bool { return a.Name == arg.Name }) {
		return fmt.Errorf("@lys.argument %s is named twice", arg.Name)
	}
	for _, f := range fields[1:] {
		if f == "optional" && !arg.Optional {
			arg.Optional = true
			continue
		}
		kind, ok := lookup(scriptArgKinds, f)
		if !ok || arg.Kind != ArgText {
			return fmt.Errorf("@lys.argument takes a name, optionally a kind (%s) and the word optional: %q", wordsOf(scriptArgKinds), v)
		}
		arg.Kind = kind
	}
	h.s.Args = append(h.s.Args, arg)
	return nil
}

// parseOption reads `name value`: an option of the dropdown argument
// name, declared before it.
func parseOption(h *scriptHeader, v string) error {
	name, value, _ := strings.Cut(v, " ")
	value = strings.TrimSpace(value)
	i := slices.IndexFunc(h.s.Args, func(a ScriptArg) bool { return a.Name == name })
	if i < 0 || h.s.Args[i].Kind != ArgDropdown || value == "" {
		return fmt.Errorf("@lys.option takes a dropdown argument declared above it and an option: %q", v)
	}
	h.s.Args[i].Options = append(h.s.Args[i].Options, value)
	return nil
}

// check reports what the directives say together that none says alone.
func (h *scriptHeader) check() error {
	s := h.s
	for _, a := range s.Args {
		if a.Kind == ArgDropdown && len(a.Options) == 0 {
			return fmt.Errorf("@lys.argument %s is a dropdown without an @lys.option", a.Name)
		}
	}
	switch s.Mode {
	case ScriptCommand:
		if s.Refresh != 0 {
			return errors.New("@lys.refresh is for @lys.mode inline")
		}
	case ScriptList, ScriptInline:
		if h.outputSet || len(s.Args) > 0 {
			return errors.New("@lys.output and @lys.argument are for @lys.mode command: a list script is given the query, an inline one nothing")
		}
		if (s.Mode == ScriptInline) != (s.Refresh != 0) {
			return errors.New("@lys.mode inline takes an @lys.refresh, and only it does")
		}
	}
	return nil
}

// ParseScript reads a script's directives from its leading comment
// lines. A file with no @lys.title is not a command; a directive it
// cannot read is an error naming the line, and directives that do not
// go together an error naming the file, so a typo does not silently run
// the script differently.
func ParseScript(path string, head io.Reader) (Script, bool, error) {
	h := scriptHeader{s: Script{Path: path}}
	scan := bufio.NewScanner(head)
	for line := 1; scan.Scan(); line++ {
		text := strings.TrimSpace(scan.Text())
		if text == "" || (line == 1 && strings.HasPrefix(text, "#!")) {
			continue
		}
		comment := strings.TrimLeft(text, "#/-; ")
		if comment == text {
			break
		}
		rest, ok := strings.CutPrefix(comment, scriptDirective)
		if !ok {
			continue
		}
		key, value, _ := strings.Cut(rest, " ")
		read, known := directives[key]
		if !known {
			return h.s, false, fmt.Errorf("%s:%d: unknown directive @lys.%s", path, line, key)
		}
		if err := read(&h, strings.TrimSpace(value)); err != nil {
			return h.s, false, fmt.Errorf("%s:%d: %w", path, line, err)
		}
	}
	if h.s.Title == "" {
		return h.s, false, nil
	}
	if err := h.check(); err != nil {
		return h.s, false, fmt.Errorf("%s: %w", path, err)
	}
	return h.s, true, nil
}
