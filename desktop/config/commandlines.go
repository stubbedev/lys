package config

import (
	"iter"
	"reflect"

	"github.com/stubbedev/lys/desktop/formercommand"
)

// commandHolder is a value that may be a command line.
type commandHolder interface {
	String() string
	commandLine() string
}

var commandHolderType = reflect.TypeFor[commandHolder]()

const commandSemantic = "Command"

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

// command is one command line of a config, the key it is at and the value
// that holds it.
type command struct {
	path  string
	line  string
	value reflect.Value
}

// Commands yields every command line c runs, a click action's included, with
// the key it is at.
func Commands(c *Config) iter.Seq2[string, string] {
	return func(yield func(path, line string) bool) {
		walkCommands(valueOf(c), "", "", func(c command) bool { return yield(c.path, c.line) })
	}
}

// replaceFormerCommands puts what took over in the place of each command
// line in v, the decoded value at path, that names a command lys no longer
// has, where formercommand rewrites it. It reports the ones it leaves, and
// those in the config file, which it does not write.
func (a *layerApply) replaceFormerCommands(v reflect.Value, path, semantic string) error {
	var failed error
	walkCommands(v, path, semantic, func(c command) bool {
		current, rewritten := formercommand.Rewrite(c.line)
		if rewritten {
			failed = decodeInto(c.value, current)
		}
		if former, found := formercommand.Find(c.line); found && (!rewritten || a.kind == configLayer) {
			d := Diagnostic{Kind: DiagnosticError, Title: "former command"}
			if rewritten {
				d.Kind = DiagnosticWarning
			}
			d = d.field("Field", c.path).field("Value", c.line)
			d.Hint = former.String()
			a.sink(d)
		}
		return failed == nil
	})
	return failed
}

func walkCommands(v reflect.Value, path, semantic string, yield func(command) bool) bool {
	t := v.Type()
	if t.Implements(commandHolderType) {
		holder, _ := reflect.TypeAssert[commandHolder](v)
		line := holder.commandLine()
		return line == "" || yield(command{path: path, line: line, value: v})
	}
	if t.Implements(marshalerType) || reflect.PointerTo(t).Implements(marshalerType) {
		return true
	}
	switch t.Kind() {
	case reflect.String:
		return semantic != commandSemantic || v.String() == "" || yield(command{path: path, line: v.String(), value: v})
	case reflect.Pointer:
		return v.IsNil() || walkCommands(v.Elem(), path, semantic, yield)
	case reflect.Slice:
		for i := range v.Len() {
			if !walkCommands(v.Index(i), (&indexError{Index: i}).under(path), semantic, yield) {
				return false
			}
		}
	case reflect.Struct:
		for _, f := range fieldsOf(t) {
			if !walkCommands(v.FieldByIndex(f.index), joinPath(path, f.key), f.semantic, yield) {
				return false
			}
		}
	}
	return true
}
