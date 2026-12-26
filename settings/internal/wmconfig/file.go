package wmconfig

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/wmipc"
	"github.com/stubbedev/lys/lib/wmipc/wmclient"
	"github.com/stubbedev/lys/lib/xdg"
)

const (
	toolLimit = 10 * time.Second
	// A file edited by hand between the read and the write is read again.
	maxAttempts = 3
)

// ToolError is a program that failed: what it was asked, and what it said.
type ToolError struct {
	Argv   []string
	Exit   int
	Stderr string
	Err    error
}

func (e *ToolError) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}
	return fmt.Sprintf("%s: %v", strings.Join(e.Argv, " "), e.Err)
}

func (e *ToolError) Unwrap() error { return e.Err }

// Runner runs a program to its end; a failure is a *ToolError.
type Runner func(ctx context.Context, argv ...string) ([]byte, error)

// Exec is the Runner that starts the program.
func Exec(ctx context.Context, argv ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // argv is built from a program's name and a path, never through a shell
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err == nil {
		return out, nil
	}
	code := -1
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		code = exit.ExitCode()
	}
	return nil, &ToolError{Argv: argv, Exit: code, Stderr: strings.TrimSpace(stderr.String()), Err: err}
}

// Reloader has the running lys-wm read its config again and answers what of
// it was not applied: the Reload of a *wmclient.Client, or a fake.
type Reloader func(ctx context.Context) (wmipc.ConfigProblems, error)

// LysWM is the installed lys-wm and the running one.
type LysWM struct {
	Run    Runner
	Reload Reloader
}

// Over is the lys-wm on PATH and the running one that client asks.
func Over(client *wmclient.Client) LysWM { return LysWM{Run: Exec, Reload: client.Reload} }

// ReadOnlyError is an override file this program cannot write.
type ReadOnlyError struct {
	Path, Target string
	Err          error
}

func (e *ReadOnlyError) Error() string {
	if e.Path != e.Target {
		return fmt.Sprintf("%s is a link to %s, which is read-only; lys-wm settings cannot be changed until it is writable", e.Path, e.Target)
	}
	return e.Path + " is read-only; lys-wm settings cannot be changed until it is writable"
}

func (e *ReadOnlyError) Unwrap() error { return e.Err }

// RejectedError is a change lys-wm refused; the file was not touched.
type RejectedError struct{ Reason string }

func (e *RejectedError) Error() string { return "lys-wm refused the change: " + e.Reason }

// Reload is what happened after a change reached the file.
type Reload int

const (
	// Unchanged means the file already said so, and lys-wm was not asked.
	Unchanged Reload = iota
	// Reloaded means the running lys-wm took the change.
	Reloaded
	// NotRunning means no lys-wm answered: the next one reads the change.
	NotRunning
)

// Applied is what became of a change that was accepted. Problems is what the
// lys-wm that Reloaded did not apply of its config, which need not be the
// change.
type Applied struct {
	Reload   Reload
	Problems []string
}

// ReloadError is a change that was written but that lys-wm did not take.
type ReloadError struct{ Err error }

func (e *ReloadError) Error() string {
	return "the change was saved, but lys-wm did not reload it: " + e.Err.Error()
}

func (e *ReloadError) Unwrap() error { return e.Err }

// File is lys-wm's config file, the runtime overrides this program writes over
// it, and the lys-wm that reads them.
type File struct {
	path    string
	runtime string
	wm      LysWM
}

// Open names the files lys-wm reads under this environment.
func Open(getenv func(string) string, wm LysWM) (*File, error) {
	dir, ok := xdg.Env(getenv).ConfigDir(wmipc.Program)
	if !ok {
		return nil, errors.New("wmconfig: neither XDG_CONFIG_HOME nor HOME is an absolute path")
	}
	return &File{path: filepath.Join(dir, configfile.Main), runtime: filepath.Join(dir, configfile.Runtime), wm: wm}, nil
}

// Path is the config file's path, the link when it is one.
func (f *File) Path() string { return f.path }

func (f *File) Runtime() string { return f.runtime }

func (f *File) tool(argv ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), toolLimit)
	defer cancel()
	return f.wm.Run(ctx, argv...)
}

// BuiltIn is the config lys-wm runs without a config file.
func (f *File) BuiltIn() ([]byte, error) {
	out, err := f.tool(wmipc.Program, "--default-config")
	if err != nil {
		return nil, fmt.Errorf("wmconfig: ask lys-wm for its built-in config: %w", err)
	}
	return out, nil
}

// Schema is the installed lys-wm's description of its config.
func (f *File) Schema() (*Schema, error) {
	out, err := f.tool(wmipc.Program, "--config-schema")
	if err != nil {
		return nil, fmt.Errorf("wmconfig: ask lys-wm for its config schema: %w", err)
	}
	return ParseSchema(out)
}

// Read is the config file's keys; false when there is no file.
func (f *File) Read() (map[string]any, bool, error) { return readTree(f.path) }

// Stamp tells one state of the config and override files from another:
// what Read and Overrides read is the same while the stamp is. It is
// their contents' hash, which a write the clock's granularity hides from
// a file's times still moves.
type Stamp struct{ config, runtime fileStamp }

// fileStamp is a file's contents' hash, or that it is missing.
type fileStamp struct {
	exists bool
	sum    uint64
}

var stampSeed = maphash.MakeSeed()

// Stamp stamps the config and override files as they stand.
func (f *File) Stamp() (Stamp, error) {
	c, err := stampOf(f.path)
	if err != nil {
		return Stamp{}, err
	}
	r, err := stampOf(f.runtime)
	if err != nil {
		return Stamp{}, err
	}
	return Stamp{config: c, runtime: r}, nil
}

func stampOf(path string) (fileStamp, error) {
	data, err := os.ReadFile(path) //nolint:gosec // lys-wm's config and override files, as lys-wm names them
	if errors.Is(err, fs.ErrNotExist) {
		return fileStamp{}, nil
	}
	if err != nil {
		return fileStamp{}, fmt.Errorf("wmconfig: read %s: %w", path, err)
	}
	return fileStamp{exists: true, sum: maphash.Bytes(stampSeed, data)}, nil
}

// Overrides is the override file's keys, none when there is no file. A
// command this program wrote and that lys no longer has is read as the one
// that took over, which the next Apply writes.
func (f *File) Overrides() (map[string]any, error) {
	tree, exists, err := readTree(f.runtime)
	if err != nil {
		return nil, err
	}
	if !exists {
		return map[string]any{}, nil
	}
	tree, _ = withoutFormerCommands(tree)
	return tree, nil
}

func readTree(path string) (map[string]any, bool, error) {
	data, err := os.ReadFile(path) //nolint:gosec // lys-wm's config and override files, as lys-wm names them
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("wmconfig: read %s: %w", path, err)
	}
	tree, err := decodeTree(data)
	if err != nil {
		return nil, true, fmt.Errorf("%s: %w", path, err)
	}
	return tree, true, nil
}

// Writable says why the override file cannot be changed, or nil.
func (f *File) Writable() error {
	_, err := f.target()
	return err
}

type target struct {
	path string
	perm fs.FileMode
	made bool
}

func (f *File) target() (target, error) {
	resolved := f.runtime
	info, err := os.Lstat(f.runtime)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return target{path: f.runtime, perm: 0o644, made: true}, nil
	case err != nil:
		return target{}, fmt.Errorf("wmconfig: look at %s: %w", f.runtime, err)
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		if resolved, err = filepath.EvalSymlinks(f.runtime); err != nil {
			return target{}, fmt.Errorf("wmconfig: %s is a link that does not resolve: %w", f.runtime, err)
		}
		if info, err = os.Stat(resolved); err != nil {
			return target{}, fmt.Errorf("wmconfig: look at %s: %w", resolved, err)
		}
	}
	if !info.Mode().IsRegular() {
		return target{}, fmt.Errorf("wmconfig: %s is not a regular file", resolved)
	}
	if info.Mode().Perm()&0o200 == 0 {
		return target{}, &ReadOnlyError{Path: f.runtime, Target: resolved, Err: fs.ErrPermission}
	}
	return target{path: resolved, perm: info.Mode().Perm()}, nil
}

// Apply makes the edits to the override file in one write after lys-wm
// accepted the result, and has a running lys-wm reload it. A refused or
// impossible change leaves the file as it was; the config file is only read.
func (f *File) Apply(edits []Edit) (Applied, error) {
	for range maxAttempts {
		applied, retry, err := f.attempt(edits)
		if !retry {
			return applied, err
		}
	}
	return Applied{}, fmt.Errorf("wmconfig: %s keeps changing; try again", f.runtime)
}

// Refused is why lys-wm did not take all of what was applied, nil when it
// did.
func (a Applied) Refused() error {
	if len(a.Problems) == 0 {
		return nil
	}
	return errors.New(strings.Join(a.Problems, "\n"))
}

func (f *File) ResetAll() (Applied, error) {
	over, err := f.Overrides()
	if err != nil {
		return Applied{}, err
	}
	return f.Apply(ResetEdits(over))
}

func ResetEdits(over map[string]any) []Edit {
	edits := make([]Edit, 0, len(over))
	for _, key := range slices.Sorted(maps.Keys(over)) {
		edits = append(edits, Edit{Path: []string{key}, Unset: true})
	}
	return edits
}

func (f *File) attempt(edits []Edit) (Applied, bool, error) {
	t, err := f.target()
	if err != nil {
		return Applied{}, false, err
	}
	current, err := f.current(t)
	if err != nil {
		return Applied{}, existenceChanged(err), err
	}
	next, err := applyEdits(current, edits)
	if err != nil {
		return Applied{}, false, err
	}
	if bytes.Equal(next, current) {
		return Applied{}, false, nil
	}
	if err := f.check(t, next); err != nil {
		return Applied{}, false, err
	}
	now, err := f.current(t)
	if existenceChanged(err) || err == nil && !bytes.Equal(now, current) {
		return Applied{}, true, nil
	}
	if err != nil {
		return Applied{}, false, err
	}
	if err := atomicfile.WriteFile(t.path, next, t.perm); err != nil {
		return Applied{}, false, readOnly(f.runtime, t.path, fmt.Errorf("wmconfig: write %s: %w", t.path, err))
	}
	applied, err := f.reload()
	return applied, false, err
}

// Check reports why lys-wm would refuse the override file with the edits
// made, or nil when it would take it; nothing is written.
func (f *File) Check(edits []Edit) error {
	t, err := f.target()
	if err != nil {
		return err
	}
	current, err := f.current(t)
	if err != nil {
		return err
	}
	next, err := applyEdits(current, edits)
	if err != nil {
		return err
	}
	return f.check(t, next)
}

// applyEdits is src with the edits made and no command that lys no longer
// has in an action this program wrote.
func applyEdits(src []byte, edits []Edit) ([]byte, error) {
	src, err := applyEach(src, edits)
	if err != nil {
		return nil, err
	}
	tree, err := decodeTree(src)
	if err != nil {
		return nil, err
	}
	tree, changed := withoutFormerCommands(tree)
	current := make([]Edit, len(changed))
	for i, key := range changed {
		current[i] = Edit{Path: []string{key}, Value: tree[key]}
	}
	return applyEach(src, current)
}

func applyEach(src []byte, edits []Edit) ([]byte, error) {
	var err error
	for _, e := range edits {
		if src, err = ApplyEdit(src, e); err != nil {
			return nil, err
		}
	}
	return src, nil
}

func (f *File) current(t target) ([]byte, error) {
	data, err := os.ReadFile(t.path)
	switch {
	case t.made && errors.Is(err, fs.ErrNotExist):
		return nil, nil
	case t.made && err == nil:
		return nil, fs.ErrExist
	case err != nil:
		return nil, readOnly(f.runtime, t.path, fmt.Errorf("wmconfig: read %s: %w", t.path, err))
	}
	return data, nil
}

func existenceChanged(err error) bool {
	return errors.Is(err, fs.ErrExist) || errors.Is(err, fs.ErrNotExist)
}

func readOnly(link, path string, err error) error {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return &ReadOnlyError{Path: link, Target: path, Err: err}
	}
	return err
}

func (f *File) check(t target, data []byte) error {
	dir := filepath.Dir(t.path)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // the user's own config directory, as lys-wm documents it
		return readOnly(f.runtime, t.path, fmt.Errorf("wmconfig: make %s: %w", dir, err))
	}
	tmp, err := os.CreateTemp(dir, ".runtime.yaml.check-*")
	if err != nil {
		return readOnly(f.runtime, t.path, fmt.Errorf("wmconfig: write beside %s: %w", t.path, err))
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err = errors.Join(err, tmp.Close()); err != nil {
		return fmt.Errorf("wmconfig: write %s: %w", tmp.Name(), err)
	}
	argv := []string{wmipc.Program, "--check-config", "--runtime", tmp.Name()}
	if _, err := os.Stat(f.path); err == nil {
		argv = append(argv, "--config", f.path)
	}
	_, err = f.tool(argv...)
	if err == nil {
		return nil
	}
	var tool *ToolError
	if errors.As(err, &tool) && tool.Exit > 0 {
		return &RejectedError{Reason: strings.ReplaceAll(tool.Stderr, tmp.Name(), f.runtime)}
	}
	return fmt.Errorf("wmconfig: have lys-wm check the change: %w", err)
}

func (f *File) reload() (Applied, error) {
	ctx, cancel := context.WithTimeout(context.Background(), toolLimit)
	defer cancel()
	problems, err := f.wm.Reload(ctx)
	switch {
	case errors.Is(err, wmclient.ErrNotRunning):
		return Applied{Reload: NotRunning}, nil
	case err != nil:
		return Applied{}, &ReloadError{Err: err}
	}
	return Applied{Reload: Reloaded, Problems: problems.Messages}, nil
}

// Lookup is the value at path in a tree of keys.
func Lookup(tree map[string]any, path []string) (any, bool) {
	var node any = tree
	for _, key := range path {
		m, ok := node.(map[string]any)
		if !ok {
			return nil, false
		}
		if node, ok = m[key]; !ok {
			return nil, false
		}
	}
	return node, true
}

// Copy is v, a decoded value, with its mappings and lists made anew, so
// whoever holds the copy may change it.
func Copy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[k] = Copy(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = Copy(x)
		}
		return out
	}
	return v
}

func Merge(base, over map[string]any) map[string]any {
	out := maps.Clone(base)
	if out == nil {
		out = map[string]any{}
	}
	for key, v := range over {
		b, bok := out[key].(map[string]any)
		o, ook := v.(map[string]any)
		if bok && ook {
			out[key] = Merge(b, o)
			continue
		}
		out[key] = v
	}
	return out
}

func Overridden(over map[string]any, path []string) bool {
	node := over
	for i, key := range path {
		v, ok := node[key]
		if !ok {
			return false
		}
		child, isMap := v.(map[string]any)
		if i == len(path)-1 || !isMap {
			return true
		}
		node = child
	}
	return false
}

// Tree parses a config's bytes into its keys.
func Tree(data []byte) (map[string]any, error) { return decodeTree(data) }

// Kind is what a key holds.
type Kind int

const (
	// Composite is a list, a mapping, or a key taking either of two forms.
	Composite Kind = iota
	Bool
	Int
	Float
	Text
	Enum
	// Switch is false, the key off, or an object of the keys Keys lists.
	Switch
	// NamedOrWhole is one of Variants, or a whole number from Min to Max.
	NamedOrWhole
	kindCount
)

// Kinds are every kind a key holds.
func Kinds() []Kind {
	out := make([]Kind, kindCount)
	for k := range kindCount {
		out[k] = k
	}
	return out
}

// Field is one key of the schema.
type Field struct {
	Kind   Kind
	Format string
	// Variants are the values an Enum takes: strings and booleans, as the file
	// writes them.
	Variants []any
	Min, Max float64
	// MinItems and MaxItems bound how many items a list takes.
	MinItems, MaxItems int
	Default            any
	HasDefault         bool
	Actions            []Action
	// Events are the animation events a mapping of them takes; Curves the
	// built-in curves a mapping of curves may not redefine.
	Events []Event
	Curves []Curve

	node *schemaNode
}

// Event is an animation event: its parent, whose settings it inherits,
// and the styles it takes.
type Event struct {
	Name   string   `json:"name"`
	Parent string   `json:"parent"`
	Styles []string `json:"styles"`
}

// Curve is a built-in easing curve: a cubic bezier's control points or a
// spring's constants, never both.
type Curve struct {
	Name   string      `json:"name"`
	Bezier *[4]float64 `json:"bezier"`
	Spring *Spring     `json:"spring"`
}

type Spring struct {
	Stiffness float64 `json:"stiffness"`
	Damping   float64 `json:"damping"`
	Mass      float64 `json:"mass"`
}

type Action struct {
	Name    string `json:"name"`
	Args    string `json:"args"`
	Summary string `json:"summary"`
}

// Schema is lys-wm's config schema, parsed at the boundary.
type Schema struct{ root *schemaNode }

type schemaNode struct {
	Type             string                 `json:"type"`
	Format           string                 `json:"format"`
	Enum             variants               `json:"enum"`
	Minimum          *float64               `json:"minimum"`
	ExclusiveMinimum *float64               `json:"exclusiveMinimum"`
	Maximum          *float64               `json:"maximum"`
	MinItems         *int                   `json:"minItems"`
	MaxItems         *int                   `json:"maxItems"`
	Default          *json.RawMessage       `json:"default"`
	OneOf            []*schemaNode          `json:"oneOf"`
	Properties       map[string]*schemaNode `json:"properties"`
	Items            *schemaNode            `json:"items"`
	Actions          []Action               `json:"x-lys-wm-actions"`
	Events           []Event                `json:"x-lys-wm-events"`
	Curves           []Curve                `json:"x-lys-wm-curves"`
	// Values is a mapping's additionalProperties when it is a schema; the
	// JSON boolean form, which says only whether other keys are allowed,
	// leaves it nil.
	Values *schemaNode `json:"-"`

	asField  Field
	hasField bool
}

// UnmarshalJSON reads additionalProperties, which is a boolean or a schema,
// and the key the node describes.
func (n *schemaNode) UnmarshalJSON(data []byte) error {
	type plain schemaNode
	var raw struct {
		*plain
		Additional json.RawMessage `json:"additionalProperties"`
	}
	raw.plain = (*plain)(n)
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if len(raw.Additional) > 0 && raw.Additional[0] == '{' {
		n.Values = &schemaNode{}
		if err := json.Unmarshal(raw.Additional, n.Values); err != nil {
			return err
		}
	}
	var err error
	n.asField, n.hasField, err = n.readField()
	return err
}

type variants []any

// UnmarshalJSON reads an enum, refusing a value no editor could offer.
func (v *variants) UnmarshalJSON(data []byte) error {
	var raw []any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	for _, x := range raw {
		switch x.(type) {
		case string, bool:
		default:
			return fmt.Errorf("enum value %v is neither a string nor a boolean", x)
		}
	}
	*v = raw
	return nil
}

// Each is the path segment naming every item of a list or every value of a
// mapping, as in outputs.[].scale.
const Each = "[]"

// ParseSchema reads what lys-wm --config-schema prints.
func ParseSchema(data []byte) (*Schema, error) {
	var root schemaNode
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, fmt.Errorf("wmconfig: read lys-wm's config schema: %w", err)
	}
	if root.Type != "object" || len(root.Properties) == 0 {
		return nil, errors.New("wmconfig: lys-wm's config schema describes no keys")
	}
	return &Schema{root: &root}, nil
}

const (
	unboundedInt   = 1<<31 - 1
	unboundedFloat = 1e6
	// exclusiveStep stands in for an open lower bound in a control that takes
	// closed ones.
	exclusiveStep = 0.01
)

// Field finds the key at path, where a mapping's key is the mapping's
// value; false when this lys-wm has no such key.
func (s *Schema) Field(path []string) (Field, bool) {
	node, ok := s.node(path)
	if !ok || !node.hasField {
		return Field{}, false
	}
	f := node.asField
	f.Variants, f.Actions, f.Events, f.Curves = slices.Clone(f.Variants), slices.Clone(f.Actions), slices.Clone(f.Events), slices.Clone(f.Curves)
	return f, true
}

// Keys lists, sorted, the keys of the object at path, or of a Switch's object
// form; false when path names no object with keys of its own.
func (s *Schema) Keys(path []string) ([]string, bool) {
	node, ok := s.node(path)
	if !ok {
		return nil, false
	}
	if form := node.switched(); form != nil {
		node = form
	}
	if len(node.Properties) == 0 {
		return nil, false
	}
	return slices.Sorted(maps.Keys(node.Properties)), true
}

func (s *Schema) node(path []string) (*schemaNode, bool) {
	node := s.root
	for _, key := range path {
		var child *schemaNode
		switch {
		case key == Each && node.Items != nil:
			child = node.Items
		case key == Each:
			child = node.Values
		default:
			child = node.property(key)
			if child == nil {
				child = node.Values
			}
		}
		if child == nil {
			return nil, false
		}
		node = child
	}
	return node, true
}

func (n *schemaNode) readField() (Field, bool, error) {
	f := Field{Min: -unboundedInt, Max: unboundedInt, MaxItems: unboundedInt, Format: n.Format, Actions: n.Actions, Events: n.Events, Curves: n.Curves, node: n}
	for _, c := range n.Curves {
		if (c.Bezier == nil) == (c.Spring == nil) {
			return Field{}, false, fmt.Errorf("the built-in curve %q has not exactly one of bezier and spring", c.Name)
		}
	}
	named, bounds := n.namedOrWhole()
	if bounds == nil {
		bounds = n
	}
	switch {
	case n.switched() != nil:
		f.Kind = Switch
	case named != nil:
		f.Kind, f.Variants = NamedOrWhole, named.Enum
	case len(n.OneOf) > 0 || n.Type == "object" || n.Type == "array":
		f.Kind = Composite
	case len(n.Enum) > 0:
		f.Kind, f.Variants = Enum, n.Enum
	case n.Type == "boolean":
		f.Kind = Bool
	case n.Type == "integer":
		f.Kind = Int
	case n.Type == "number":
		f.Kind, f.Min, f.Max = Float, -unboundedFloat, unboundedFloat
	case n.Type == "string":
		f.Kind = Text
	default:
		return Field{}, false, nil
	}
	if bounds.Minimum != nil {
		f.Min = *bounds.Minimum
	}
	if bounds.ExclusiveMinimum != nil {
		f.Min = *bounds.ExclusiveMinimum + exclusiveStep
	}
	if bounds.Maximum != nil {
		f.Max = *bounds.Maximum
	}
	if n.MinItems != nil {
		f.MinItems = *n.MinItems
	}
	if n.MaxItems != nil {
		f.MaxItems = *n.MaxItems
	}
	if n.Default != nil {
		var v any
		if err := json.Unmarshal(*n.Default, &v); err != nil {
			return Field{}, false, fmt.Errorf("default %s: %w", *n.Default, err)
		}
		f.Default, f.HasDefault = f.Normal(v), true
	}
	return f, true, nil
}

// Normal is a value as an editor of this key expects it: whole numbers as
// int64 and the others as float64, whichever form the file wrote, and a
// list or mapping as the file's decoder reads it, but for the texts in it:
// one the file writes as a bare number or boolean is the text lys-wm reads.
func (f Field) Normal(v any) any {
	v = kindNormals[f.Kind](v)
	if f.node != nil {
		return f.node.withTexts(v)
	}
	return v
}

// withTexts is v, the value of n, with each scalar in it that n reads as a
// text as one.
func (n *schemaNode) withTexts(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for key, held := range v {
			child := n.property(key)
			if child == nil {
				child = n.Values
			}
			if child != nil {
				v[key] = child.withTexts(held)
			}
		}
	case []any:
		if items := n.items(); items != nil {
			for i, held := range v {
				v[i] = items.withTexts(held)
			}
		}
	default:
		if n.asField.Kind == Text && n.hasField {
			return normalText(v)
		}
	}
	return v
}

// items is what the list n takes holds, or the list form of a key taking
// either of two forms.
func (n *schemaNode) items() *schemaNode {
	if n.Items != nil {
		return n.Items
	}
	for _, form := range n.OneOf {
		if form.Items != nil {
			return form.Items
		}
	}
	return nil
}

var kindNormals = [kindCount]func(any) any{
	Composite:    normalTree,
	Switch:       normalTree,
	Bool:         same,
	Enum:         same,
	Int:          normalWhole,
	NamedOrWhole: normalWhole,
	Float:        normalFraction,
	Text:         normalText,
}

func same(v any) any { return v }

func normalTree(v any) any {
	if out, err := normal(v); err == nil {
		return out
	}
	return v
}

func normalWhole(v any) any {
	switch n := v.(type) {
	case int:
		return int64(n)
	case float64:
		return int64(n)
	}
	return v
}

func normalFraction(v any) any {
	switch n := v.(type) {
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return v
}

func normalText(v any) any {
	switch n := v.(type) {
	case bool:
		return strconv.FormatBool(n)
	case int:
		return strconv.Itoa(n)
	case int64:
		return strconv.FormatInt(n, 10)
	case float64:
		return strconv.FormatFloat(n, 'g', -1, 64)
	}
	return v
}

// switched is the object form of a key that is false or an object, nil for
// any other key.
func (n *schemaNode) switched() *schemaNode {
	if len(n.OneOf) != 2 {
		return nil
	}
	off, on := n.OneOf[0], n.OneOf[1]
	if off.Type != "boolean" || !slices.Equal([]any(off.Enum), []any{false}) || on.Type != "object" || len(on.Properties) == 0 {
		return nil
	}
	return on
}

func (n *schemaNode) namedOrWhole() (named, whole *schemaNode) {
	if len(n.OneOf) != 2 {
		return nil, nil
	}
	for i, form := range n.OneOf {
		other := n.OneOf[1-i]
		if form.Type == "string" && len(form.Enum) > 0 && other.Type == "integer" {
			return form, other
		}
	}
	return nil, nil
}

// property is the key of an object, or of the object form of a key that
// takes either of two forms.
func (n *schemaNode) property(key string) *schemaNode {
	if child, ok := n.Properties[key]; ok {
		return child
	}
	for _, form := range n.OneOf {
		if child, ok := form.Properties[key]; ok {
			return child
		}
	}
	return nil
}

// Leaves lists the path of every key a settings row edits whole: each key
// under the root's objects down to a value, a list, a mapping or a Switch,
// in sorted order.
func (s *Schema) Leaves() [][]string {
	var out [][]string
	var walk func(path []string, node *schemaNode)
	walk = func(path []string, node *schemaNode) {
		if node.switched() != nil || len(node.Properties) == 0 || node.Values != nil || node.Items != nil {
			out = append(out, slices.Clone(path))
			return
		}
		for _, key := range slices.Sorted(maps.Keys(node.Properties)) {
			walk(append(path, key), node.Properties[key])
		}
	}
	for _, key := range slices.Sorted(maps.Keys(s.root.Properties)) {
		walk([]string{key}, s.root.Properties[key])
	}
	return out
}
