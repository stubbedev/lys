package config

import (
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"
)

// Layer application: a parsed tree applied onto a typed config, field
// by field:
//
//   - keys are matched canonical first, then aliases, then deprecated
//     aliases (which log a deprecation warning);
//   - a key no field of its section reads is a warning diagnostic at its
//     path, but an unknown key inside a leaf's value struct fails that
//     leaf's decode; a key the shell no longer reads (removedKeys) is an
//     error diagnostic naming where its setting went;
//   - a command line that names a command lys no longer has is a
//     diagnostic with what took over, which it is read as where lys itself
//     wrote the line (formercommand);
//   - a leaf that fails to decode, and a section given a value that is no
//     table, is a diagnostic and keeps its lower layer's value. The rest
//     still applies.
//
// Effective values follow runtime > config > default because layers
// apply in that order and each leaf replaces its value wholesale.

type layerKind int

const (
	configLayer layerKind = iota
	runtimeLayer
	// runtimeChange is one change of the runtime layer: whoever makes it
	// is told of an unknown key by the error that refuses it.
	runtimeChange
)

type layerApply struct {
	kind layerKind
	sink DiagnosticSink
	// staged collects the leaves that applied, at their canonical paths,
	// as encoded values; nil collects none.
	staged *table
	// refused collects what did not apply.
	refused []refusal
	// overridden reports whether a runtime override is active at a
	// path; the config layer warns that its value is shadowed.
	overridden func(path string) bool
}

// refusal is a value of a parsed tree that the config did not take.
type refusal struct {
	// path is the canonical path of the field it is for, or where a key is
	// that names no field.
	path string
	// section is the canonical path of the section it was written in, and
	// key the key it was written under.
	section, key string
	value        any
	// err is why the field refused it, nil for a key that names none.
	err *RuntimeValueError
	// removed is what became of the key's field, nil for one there never was.
	removed *removedKey
}

// RuntimeValueError is a runtime-layer value that failed to decode:
// "invalid value for '<path>': <error>".
type RuntimeValueError struct {
	Path string
	Err  error
}

func (e *RuntimeValueError) Error() string {
	return fmt.Sprintf("invalid value for '%s': %s", e.Path, e.Err)
}

func (e *RuntimeValueError) Unwrap() error { return e.Err }

func joinPath(parent, key string) string {
	if parent == "" {
		return key
	}
	return parent + "." + key
}

// applyContainer applies tree v, a table or none, onto the container
// struct dst.
func (a *layerApply) applyContainer(dst reflect.Value, v any, path string) {
	a.refuseUnknown(dst.Type(), v, path)
	for _, f := range fieldsOf(dst.Type()) {
		if f.nolayer {
			continue
		}
		for _, key := range f.lookupKeys() {
			val, ok := lookup(v, key)
			if !ok {
				continue
			}
			child := joinPath(path, f.key)
			if f.isDeprecated(key) {
				log.Printf("config: deprecated config key %s; replace with canonical %s", joinPath(path, key), child)
			}
			field := dst.FieldByIndex(f.index)
			var err error
			switch {
			case !isContainer(f.typ):
				err = a.applyLeaf(field, val, child, &f)
			case isTable(val):
				a.applyContainer(field, val, child)
			default:
				err = invalidType(val, "a section")
			}
			if err != nil {
				a.refuse(refusal{path: child, section: path, key: key, value: val}, err)
			}
			break
		}
	}
}

// refuseUnknown refuses each key of the section tree at path that no
// field of the container t reads: a removed key with an error that says
// where its setting went, and any other with a warning.
func (a *layerApply) refuseUnknown(t reflect.Type, tree any, path string) {
	fields := fieldsOf(t)
	keys, get, _ := tableEntries(tree)
	for _, key := range keys {
		if readsKey(fields, key) {
			continue
		}
		at := joinPath(path, key)
		removed := removedAt(path, key)
		a.refused = append(a.refused, refusal{path: at, section: path, key: key, value: get(key), removed: removed})
		switch {
		case removed != nil:
			a.sink(removed.diagnostic(at))
		case a.kind != runtimeChange:
			a.sink(Diagnostic{Kind: DiagnosticWarning, Title: "unknown config key"}.
				field("Field", at).
				field("Error", unknownFieldError(fields).Error()))
		}
	}
}

// refuse reports r, which its field refuses with err.
func (a *layerApply) refuse(r refusal, err error) {
	title := "invalid runtime value"
	if a.kind == configLayer {
		title = "invalid config value"
	}
	field := nodeAt(r.path)
	at, cause := failedNode(field, err)
	if wrong, ok := errors.AsType[*typeError](cause); ok && at.secret {
		cause = wrong.withoutValue()
	}
	a.sink(Diagnostic{Kind: DiagnosticError, Title: title}.
		field("Field", at.path).
		field("Error", strings.TrimSpace(cause.Error())).
		field("Value", formatDiagnosticValue(field.masked(r.value))))
	r.err = &RuntimeValueError{Path: at.path, Err: cause}
	a.refused = append(a.refused, r)
}

func (a *layerApply) applyLeaf(dst reflect.Value, v any, path string, f *fieldInfo) error {
	if a.kind == runtimeChange {
		if err := (node{path: path, typ: f.typ, secret: f.secret}).refuseMask(v); err != nil {
			return err
		}
	}
	decoded, err := decodeLeaf(dst.Type(), v)
	if err != nil {
		return err
	}
	if err := a.replaceFormerCommands(decoded, path, f.runs); err != nil {
		return err
	}
	dst.Set(decoded)
	if a.staged != nil {
		setStaged(a.staged, path, encodeValue(dst))
	}
	if a.overridden != nil && a.overridden(path) {
		d := Diagnostic{Kind: DiagnosticWarning, Title: "config file change ignored"}.
			field("Field", path).
			field("Reason", "runtime override active")
		d.Hint = "lysctl config reset " + path
		a.sink(d)
	}
	return nil
}

// formatDiagnosticValue is the YAML document of a table, else the
// value's debug form.
func formatDiagnosticValue(v any) string {
	if s, err := yamlDocument(v); err == nil {
		return strings.TrimSpace(s)
	}
	return debugValue(v)
}

// setStaged stores an encoded leaf at a dot path, creating tables.
func setStaged(root *table, path string, v any) {
	section, key, nested := strings.CutLast(path, ".")
	if !nested {
		section, key = "", path
	}
	setStagedKey(root, section, key, v)
}

// setStagedKey stores v under key in the section at a dot path, the root
// for none, creating tables.
func setStagedKey(root *table, section, key string, v any) {
	if section != "" {
		for seg := range strings.SplitSeq(section, ".") {
			next, ok := root.vals[seg].(*table)
			if !ok {
				next = newTable()
				root.set(seg, next)
			}
			root = next
		}
	}
	root.set(key, v)
}

// stagedAt reports whether a leaf is staged at path.
func stagedAt(root *table, path string) bool {
	_, ok := stagedLeaf(root, path)
	return ok
}

func stagedLeaf(root *table, path string) (any, bool) {
	var current any = root
	for seg := range strings.SplitSeq(path, ".") {
		t, ok := current.(*table)
		if !ok {
			return nil, false
		}
		if current, ok = t.get(seg); !ok {
			return nil, false
		}
	}
	return current, true
}

// deleteStaged removes the leaf at path and prunes emptied tables.
func deleteStaged(root *table, segments []string) {
	if len(segments) == 1 {
		root.delete(segments[0])
		return
	}
	child, ok := root.vals[segments[0]].(*table)
	if !ok {
		return
	}
	deleteStaged(child, segments[1:])
	if child.len() == 0 {
		root.delete(segments[0])
	}
}

// cloneTable deep-copies an encoded table.
func cloneTable(t *table) *table {
	out := newTable()
	for _, k := range t.keys {
		v := t.vals[k]
		if child, ok := v.(*table); ok {
			v = cloneTable(child)
		}
		out.set(k, v)
	}
	return out
}

// clearRuntimeByPath resolves a dot path through the schema to one
// leaf (accepting aliases) and returns its canonical path, with the
// ClearRuntimeByPath errors: an empty segment, an unknown field, or a
// path that continues past a leaf.
func clearRuntimePath(t reflect.Type, path string) (string, error) {
	segment, rest, _ := strings.Cut(path, ".")
	if segment == "" {
		return "", errors.New("empty path")
	}
	for _, f := range fieldsOf(t) {
		if f.nolayer {
			continue
		}
		for _, key := range f.lookupKeys() {
			if key != segment {
				continue
			}
			if isContainer(f.typ) {
				sub, err := clearRuntimePath(f.typ, rest)
				if err != nil {
					return "", err
				}
				return f.key + "." + sub, nil
			}
			if rest != "" {
				return "", fmt.Errorf("no nested field at '%s'", rest)
			}
			return f.key, nil
		}
	}
	return "", fmt.Errorf("unknown field '%s'", segment)
}
