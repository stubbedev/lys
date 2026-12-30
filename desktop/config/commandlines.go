package config

import (
	"iter"
	"reflect"
	"slices"
	"strings"

	"github.com/stubbedev/lys/desktop/formercommand"
)

// commandHolder is a value that may be a command line.
type commandHolder interface {
	String() string
	commandLine() string
}

var commandHolderType = reflect.TypeFor[commandHolder]()

// openMarshaler is a Marshaler that writes the fields of its struct, or of
// the structs in it, only shorter than they are.
type openMarshaler interface {
	Marshaler
	configFields()
}

var openMarshalerType = reflect.TypeFor[openMarshaler]()

// closed reports a type whose fields are not what it writes.
func closed(t reflect.Type) bool {
	return (t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType)) && !t.Implements(openMarshalerType)
}

func (AIBackendList) configFields()      {}
func (LauncherAIBackend) configFields()  {}
func (AIProviderList) configFields()     {}
func (LauncherAIProvider) configFields() {}

// execution is how lys runs what a string holds.
type execution int

const (
	never execution = iota
	// asLine is a command line.
	asLine
	// asProgram is a program, an argument of one or a directory of them.
	asProgram
)

// commandLine is the command line a runs, empty for any other action.
func (a ClickAction) commandLine() string {
	switch a.Kind {
	case ClickShell, ClickShellBuiltin, ClickScreenshot, ClickScreenRead:
		return a.String()
	}
	return ""
}

func (a WorkspaceClickAction) commandLine() string {
	if a.Kind == WorkspaceClickShell {
		return a.Arg
	}
	return ""
}

func (c PowerCommand) commandLine() string { return c.command }

// command is one text of a config that lys runs, the key it is at and the
// value that holds it.
type command struct {
	path  string
	text  string
	as    execution
	value reflect.Value
}

// Commands yields every command line c runs, a click action's included, with
// the key it is at.
func Commands(c *Config) iter.Seq2[string, string] {
	return func(yield func(path, line string) bool) {
		walkCommands(valueOf(c), "", never, func(c command) bool { return c.as != asLine || yield(c.path, c.text) })
	}
}

// Executes reports whether value, set at a dot path as SetByPath does, holds a
// command line or a program for lys to run. The error is why it cannot be set.
func Executes(path string, value any) (bool, error) {
	cfg, touched, err := changed(defaultConfig(), path, value, DiscardDiagnostics)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(stagedPaths(touched, typeOf[Config]()), func(at string) bool {
		_, f, _ := fieldAtPath(typeOf[Config](), at)
		return !walkCommands(fieldAt(valueOf(cfg), at), at, f.runs, func(command) bool { return false })
	}), nil
}

// replaceFormerCommands puts what took over in the place of each command
// line in v, the decoded value at path, that names a command lys no longer
// has, where formercommand rewrites it. It reports the ones it leaves, and
// those in the config file, which it does not write.
func (a *layerApply) replaceFormerCommands(v reflect.Value, path string, as execution) error {
	var failed error
	walkCommands(v, path, as, func(c command) bool {
		if c.as != asLine {
			return true
		}
		current, rewritten := formercommand.Rewrite(c.text)
		if rewritten {
			failed = decodeInto(c.value, current)
		}
		if former, found := formercommand.Find(c.text); found && (!rewritten || a.kind == configLayer) {
			d := Diagnostic{Kind: DiagnosticError, Title: "former command"}
			if rewritten {
				d.Kind = DiagnosticWarning
			}
			d = d.field("Field", c.path).field("Value", c.text)
			d.Hint = former.String()
			a.sink(d)
		}
		return failed == nil
	})
	return failed
}

// walkCommands yields what lys runs of v, which it runs itself as given. It is
// false once yield is.
func walkCommands(v reflect.Value, path string, as execution, yield func(command) bool) bool {
	t := v.Type()
	if t.Implements(commandHolderType) {
		holder, _ := reflect.TypeAssert[commandHolder](v)
		line := holder.commandLine()
		return line == "" || yield(command{path: path, text: line, as: asLine, value: v})
	}
	if closed(t) {
		return true
	}
	switch t.Kind() {
	case reflect.String:
		return as == never || v.String() == "" || yield(command{path: path, text: v.String(), as: as, value: v})
	case reflect.Pointer, reflect.Interface:
		return v.IsNil() || walkCommands(v.Elem(), path, as, yield)
	case reflect.Slice:
		for i := range v.Len() {
			if !walkCommands(v.Index(i), itemPath(path, i), as, yield) {
				return false
			}
		}
	case reflect.Map:
		for _, key := range slices.SortedFunc(v.Seq(), func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) }) {
			if !walkCommands(v.MapIndex(key), joinPath(path, key.String()), as, yield) {
				return false
			}
		}
	case reflect.Struct:
		for _, f := range fieldsOf(t) {
			if !walkCommands(v.FieldByIndex(f.index), joinPath(path, f.key), f.runs, yield) {
				return false
			}
		}
	}
	return true
}
