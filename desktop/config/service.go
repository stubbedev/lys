package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/stubbedev/lys/desktop/configfile"
	"github.com/stubbedev/lys/lib/atomicfile"
)

// Service is the live configuration: the defaults, the config file
// layer, and the runtime override layer (runtime.yaml, written by
// `lysctl config set` and the settings GUI), resolved into immutable
// *Config snapshots that subscribers receive on every effective change.
// Snapshots are never mutated; a change is a function of the current one
// and publishes a new one.
type Service struct {
	dir         string
	runtimePath string
	sink        DiagnosticSink

	disk sync.Mutex
	// taken is the content of runtime.yaml that cur has, but for what is
	// unsaved; nil when cur has none of it. disk guards it.
	taken *overlay
	cur   atomic.Pointer[layers]

	journal Journal

	mu           sync.Mutex
	subs         []*subscription
	undelivered  []delivery
	delivering   bool
	unsaved      unsaved
	session      sessionMotion
	motionWarned *bool
	unread       unreadFiles

	secretsMu   sync.Mutex
	secretsSubs map[int]func()
	themeSubs   map[int]func()
	nextSignal  int

	watcher *watcher
}

type layers struct {
	cfg *Config
	// tree is the merged config document last loaded, nil for none.
	tree any
	// staged is the runtime leaves in effect, canonical paths.
	staged *table
	// refused is what runtime.yaml holds that is not in effect. None is at
	// a path that staged has a leaf at or under.
	refused []refusal
	// configRefused is what the config file holds that is not in effect.
	configRefused []refusal
	// configSet is the leaves the config file set, canonical paths.
	configSet *table
}

// Open loads the user's configuration from the platform directory and
// starts hot reload: config.yaml with its imports on the config layer,
// runtime.yaml on the runtime layer. A file-level failure logs and
// keeps the defaults for that layer; bad values are reported as
// diagnostics on stderr. The directory and the Nix store the watch
// leaves alone are read from the environment through getenv.
func Open(getenv func(string) string) (*Service, error) {
	dir, err := Dir(getenv)
	if err != nil {
		return nil, err
	}
	s := Load(dir, StderrDiagnostics)
	if err := s.startWatcher(getenv); err != nil {
		return s, err
	}
	return s, nil
}

// LoadUser is Load over the directory that Dir finds for getenv.
func LoadUser(getenv func(string) string, sink DiagnosticSink) (*Service, error) {
	dir, err := Dir(getenv)
	if err != nil {
		return nil, err
	}
	return Load(dir, sink), nil
}

// Load builds a service over dir without watching it (the CLI's
// one-shot load).
func Load(dir string, sink DiagnosticSink) *Service {
	runtimePath := RuntimeOverlayPath(filepath.Join(dir, configfile.Main))
	s := &Service{
		dir:         dir,
		runtimePath: runtimePath,
		sink:        sink,
		secretsSubs: map[int]func(){},
		themeSubs:   map[int]func(){},
	}
	LoadEnvFiles(dir)
	tree, err := loadTree(s.MainPath())
	if err != nil {
		log.Printf("config: using defaults, %s failed:\n%v", filepath.Base(s.MainPath()), err)
		tree, s.unread.main = nil, err
	}
	overrides, err := readRuntime(s.runtimePath)
	if err != nil {
		log.Printf("config: runtime.yaml failed:\n%v", err)
		s.unread.runtime = err
	} else {
		s.taken = &overrides
	}
	for _, m := range movedFilesIn(dir) {
		sink(m.diagnostic(dir))
	}
	cur := build(tree, overrides.tree, nil, sink)
	s.cur.Store(&cur)
	return s
}

// MainPath is the discovered main config file.
func (s *Service) MainPath() string { return DiscoverMain(s.dir) }

// RuntimePath is runtime.yaml in the config directory.
func (s *Service) RuntimePath() string { return s.runtimePath }

// Dir is the config directory the service reads.
func (s *Service) Dir() string { return s.dir }

// Config returns the current snapshot. Callers must not mutate it.
func (s *Service) Config() *Config { return s.cur.Load().cfg }

// changedLeaves is the leaves to touches whose value differs from old's, and
// those that hold the same value from another layer.
func changedLeaves(old layers, to revision) (values, sources []string) {
	seen := map[string]bool{}
	for _, touched := range to.touched {
		for _, path := range stagedPaths(touched, typeOf[Config]()) {
			if seen[path] {
				continue
			}
			seen[path] = true
			switch {
			case !reflect.DeepEqual(fieldAt(valueOf(old.cfg), path).Interface(), fieldAt(valueOf(to.cfg), path).Interface()):
				values = append(values, path)
			case stagedAt(old.staged, path) != stagedAt(to.staged, path) || stagedAt(old.configSet, path) != stagedAt(to.configSet, path):
				sources = append(sources, path)
			}
		}
	}
	return values, sources
}

func stagedContainer(staged *table, key string) *table {
	child, ok := staged.vals[key].(*table)
	if !ok {
		panic(fmt.Sprintf("config: staged section %q holds %T, not a table", key, staged.vals[key]))
	}
	return child
}

func mustFieldByKey(t reflect.Type, key string) *fieldInfo {
	f, ok := fieldByKey(t, key)
	if !ok {
		panic(fmt.Sprintf("config: staged key %q names no field of %s", key, t))
	}
	return f
}

func withStaged(base, src *table, t reflect.Type) *table {
	out := &table{keys: slices.Clone(base.keys), vals: maps.Clone(base.vals)}
	for _, key := range src.keys {
		f := mustFieldByKey(t, key)
		v := src.vals[key]
		if isContainer(f.typ) {
			child, ok := base.vals[key].(*table)
			if !ok {
				child = newTable()
			}
			v = withStaged(child, stagedContainer(src, key), f.typ)
		}
		out.set(key, v)
	}
	return out
}

// reducedMotionKey is the key a compositor that owns reduced motion
// leaves without effect.
const reducedMotionKey = "animations.reduced-motion"

// shadowedMotionKey is the warning due when the compositor owns reduced
// motion and the key is set, once for each value it is set to. mu is held.
func (s *Service) shadowedMotionKey(now layers) *Diagnostic {
	set := stagedAt(now.staged, reducedMotionKey) || stagedAt(now.configSet, reducedMotionKey)
	if !now.cfg.Animations.CompositorOwnsMotion() || !set {
		s.motionWarned = nil
		return nil
	}
	value := now.cfg.Animations.ReducedMotion
	if s.motionWarned != nil && *s.motionWarned == value {
		return nil
	}
	s.motionWarned = &value
	d := Diagnostic{Kind: DiagnosticWarning, Title: "config key has no effect under lys-wm"}.
		field("key", reducedMotionKey).
		field("value", strconv.FormatBool(value))
	d.Hint = "lys-wm owns this setting for the desktop: set animations.reduced_motion in its config, ~/.config/lys-wm/config.yaml"
	return &d
}

// SetSessionReducedMotion records what the compositor that owns reduced
// motion says. It holds across reloads and reaches subscribers as a
// change of the effective config.
func (s *Service) SetSessionReducedMotion(on bool) {
	say := sessionFull
	if on {
		say = sessionReduced
	}
	s.setSessionMotion(say)
}

// ClearSessionReducedMotion hands reduced motion back to the key: the
// compositor that owned it has gone.
func (s *Service) ClearSessionReducedMotion() {
	s.setSessionMotion(sessionSilent)
}

func (s *Service) setSessionMotion(say sessionMotion) {
	s.reporting(func(report DiagnosticSink) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.session == say {
			return
		}
		s.session = say
		cur := *s.cur.Load()
		cfg := *cur.cfg
		cur.cfg = &cfg
		s.adopt(report, revision{layers: cur})
	})
}

// build applies the config tree then the runtime tree onto the
// defaults. warn, when set, holds the runtime overrides active before
// a reload: config leaves they shadow get the "change ignored"
// warning.
func build(configTree, runtimeTree any, warn *table, sink DiagnosticSink) layers {
	migrated, runtimeTree := migrate(configTree), migrate(runtimeTree)
	cfg := Defaults()
	ca := &layerApply{kind: configLayer, sink: sink, staged: newTable()}
	if warn != nil {
		ca.overridden = func(path string) bool { return stagedAt(warn, path) }
	}
	ca.applyContainer(valueOf(cfg), migrated, "")
	ra := &layerApply{kind: runtimeLayer, sink: sink, staged: newTable()}
	ra.applyContainer(valueOf(cfg), runtimeTree, "")
	return layers{cfg: cfg, tree: configTree, staged: ra.staged, refused: ra.refused, configRefused: ca.refused, configSet: ca.staged}
}

// overlay is runtime.yaml: its content, and what that parses to, nil for
// no overrides.
type overlay struct {
	data []byte
	tree any
}

// readRuntime is readOverlay, but a runtime.toml from before the YAML
// switch with no runtime.yaml beside it is an error naming the file to
// convert, so the old overrides are not dropped without a word.
func readRuntime(path string) (overlay, error) {
	read, err := readOverlay(path)
	if err != nil || read.data != nil {
		return read, err
	}
	return read, legacyTOMLError(filepath.Join(filepath.Dir(path), "runtime.toml"), path)
}

// readOverlay parses runtime.yaml. A missing one is no overrides, its data
// nil: the file exists only once something wrote one.
func readOverlay(path string) (overlay, error) {
	data, err := os.ReadFile(path) //nolint:gosec // runtime.yaml in the config dir
	if errors.Is(err, fs.ErrNotExist) {
		return overlay{}, nil
	}
	if err != nil {
		return overlay{}, &LoadError{msg: fmt.Sprintf("cannot read file: %v", err), err: err}
	}
	tree, err := parseYAML(data)
	if err != nil {
		return overlay{}, &LoadError{msg: fmt.Sprintf("%s: %v", path, err), err: err}
	}
	return overlay{data, tree}, nil
}

// Value is the effective config as it serializes, in the parsed shape:
// map[string]any tables (canonical keys), []any arrays, string, bool,
// int64 and float64 leaves.
func (s *Service) Value() any {
	return toPlain(encode(s.Config()))
}

// GetByPath returns the effective value at a dot path, as the config
// serializes (canonical keys; f32 values widened to f64).
func (s *Service) GetByPath(path string) (any, error) { return widenedAt(s.Config(), path) }

// SetByPath sets a runtime override at a dot path. At a field of a value
// struct it changes that field of the struct in effect, and a nil value
// unsets it. A value the field rejects is a *RuntimeValueError; a path, or
// a key of a table, that names no config field is an error naming it.
// Either applies nothing.
func (s *Service) SetByPath(path string, value any) error { return s.Update(Set(path, value)) }

// Update makes c, refusing it as SetByPath does. It is not saved.
func (s *Service) Update(c Change) error {
	return s.change(func(report DiagnosticSink) error { return s.set(c, report) })
}

func (s *Service) set(c Change, report DiagnosticSink) error {
	return s.swap(report, func(cur layers) (*revision, error) {
		value, set := c.To(cur.cfg)
		if !set {
			return nil, nil
		}
		cfg, touched, err := changed(cur.cfg, c.Path, value, report)
		if err != nil {
			return nil, err
		}
		leaf, sub, _ := LeafPath(c.Path)
		cur.cfg, cur.staged = cfg, withStaged(cur.staged, touched, typeOf[Config]())
		paths := stagedPaths(touched, typeOf[Config]())
		for _, at := range paths {
			cur.replaceRefused(at)
		}
		if sub != "" {
			field, _ := PathValue(plainAt(cfg, leaf), sub)
			s.unsaved.add(edit{joinPath(leaf, sub), setField(leaf, sub, field)})
		} else {
			edits := make([]edit, len(paths))
			for i, at := range paths {
				encoded, _ := stagedLeaf(touched, at)
				edits[i] = edit{at, setLeaf(at, encoded, fieldAt(valueOf(cfg), at))}
			}
			s.unsaved.add(edits...)
		}
		return &revision{layers: cur, touched: []*table{touched}}, nil
	})
}

// changed is cfg with value at a dot path, and the leaves that this touched.
func changed(cfg *Config, path string, value any, report DiagnosticSink) (*Config, *table, error) {
	at := path
	if leaf, sub, _ := LeafPath(path); sub != "" {
		at, value = leaf, withField(plainAt(cfg, leaf), sub, value)
	}
	root := map[string]any{}
	if err := InsertPath(root, at, value); err != nil {
		return nil, nil, err
	}
	next := *cfg
	touched := newTable()
	ra := &layerApply{kind: runtimeChange, sink: report, staged: touched}
	ra.applyContainer(valueOf(&next), root, "")
	return &next, touched, ra.changeError(path)
}

// changeError is why the change at path that a applied is refused, nil for
// one that is not. A removed key beside others that applied is no reason:
// its diagnostic says where its setting went.
func (a *layerApply) changeError(path string) error {
	var removed error
	for _, r := range a.refused {
		switch {
		case r.err != nil:
			return r.err
		case r.removed != nil:
			removed = r.why()
		default:
			if _, known := canonicalPath(path); known {
				path = r.path
			}
			return noFieldError(path)
		}
	}
	switch {
	case a.staged.len() > 0:
		return nil
	case removed != nil:
		return removed
	}
	return noFieldError(path)
}

func noFieldError(path string) error { return fmt.Errorf("config: %s names no config field", path) }

// ResetByPath drops the runtime override at a dot path; cleared reports
// whether one existed. The path must name one leaf, or a value of
// runtime.yaml that was refused. At a field of a value struct the override
// of the struct takes the field that the config file sets, or else the
// default.
func (s *Service) ResetByPath(path string) (cleared bool, err error) {
	return s.reset(path, s.change)
}

// reset drops the override at path as a change that within makes.
func (s *Service) reset(path string, within func(work func(report DiagnosticSink) error) error) (cleared bool, err error) {
	drop, leaf, unknown := dropAt(path)
	err = within(func(report DiagnosticSink) error {
		return s.swap(report, func(cur layers) (*revision, error) {
			cfg := *cur.cfg
			cur.cfg, cur.staged = &cfg, cloneTable(cur.staged)
			var err error
			if cleared, err = drop.make(&cur); err != nil {
				return nil, err
			}
			if !cleared {
				return nil, unknown
			}
			s.unsaved.add(drop)
			cur.staged = schemaOrdered(cur.staged, typeOf[Config]())
			touched := newTable()
			if leaf != "" {
				setStaged(touched, leaf, nil)
			}
			return &revision{layers: cur, touched: []*table{touched}}, nil
		})
	})
	return cleared, err
}

// dropAt is the edit that ResetByPath makes at path, and the leaf it
// changes. A path that names none has unknown say why, and can only be that
// of a refused value.
func dropAt(path string) (drop edit, leaf string, unknown error) {
	if leaf, sub, ok := LeafPath(path); ok && sub != "" {
		return edit{joinPath(leaf, sub), resetField(leaf, sub)}, leaf, nil
	}
	leaf, err := clearRuntimePath(typeOf[Config](), path)
	if err != nil {
		return edit{path, func(l *layers) (bool, error) { return l.dropRefused(path), nil }}, "", err
	}
	return edit{leaf, func(l *layers) (bool, error) { return l.dropOverride(leaf) }}, leaf, nil
}

func layeredBelowRuntime(configSet *table, canonical string) (reflect.Value, error) {
	defaults := fieldAt(valueOf(defaultConfig()), canonical)
	encoded, ok := stagedLeaf(configSet, canonical)
	if !ok {
		return defaults, nil
	}
	v, err := decodeLeaf(defaults.Type(), toPlain(encoded))
	if err != nil {
		return reflect.Value{}, fmt.Errorf("config: decode the config file's %s again: %w", canonical, err)
	}
	return v, nil
}

func fieldAt(v reflect.Value, canonical string) reflect.Value {
	for seg := range strings.SplitSeq(canonical, ".") {
		v = v.FieldByIndex(mustFieldByKey(v.Type(), seg).index)
	}
	return v
}

func schemaOrdered(staged *table, t reflect.Type) *table {
	out := newTable()
	for _, f := range fieldsOf(t) {
		v, ok := staged.get(f.key)
		if !ok {
			continue
		}
		if isContainer(f.typ) {
			v = schemaOrdered(stagedContainer(staged, f.key), f.typ)
		}
		out.set(f.key, v)
	}
	return out
}

// ResetAll drops every runtime override, those that another process saved
// included. It is not saved.
func (s *Service) ResetAll() error {
	return s.change(func(report DiagnosticSink) error {
		return s.swap(report, func(cur layers) (*revision, error) {
			s.unsaved.dropAll()
			return &revision{layers: build(cur.tree, nil, nil, DiscardDiagnostics), touched: []*table{cur.staged}}, nil
		})
	})
}

// ResetAllRuntime drops every runtime override as ResetAll does and removes
// runtime.yaml; a missing file is not an error.
func (s *Service) ResetAllRuntime() error {
	if err := s.ResetAll(); err != nil {
		return err
	}
	return s.Save()
}

// Override sets a runtime override as SetByPath does and saves it.
func (s *Service) Override(path string, value any) error {
	return s.saving(func(report DiagnosticSink) error { return s.set(Set(path, value), report) })
}

// DropOverride clears a runtime override as ResetByPath does, one that
// another process saved included, and saves what is left.
func (s *Service) DropOverride(path string) (cleared bool, err error) {
	return s.reset(path, s.saving)
}

// Save saves the changes made since the last save: runtime.yaml keeps what
// another process wrote to it meanwhile, which is published. It waits for a
// process that is saving, so it is not for a UI loop: Writer is. A
// runtime.yaml that cannot be read is left alone, unless every override was
// dropped.
func (s *Service) Save() error { return s.saving(func(DiagnosticSink) error { return nil }) }

// SaveChanges makes changes in order, each of the config that runtime.yaml
// and the changes before it give, and saves once. refused has the error
// that refused each change, nil for one that was made; err is why they were
// not saved, or not made at all.
func (s *Service) SaveChanges(changes []Change) (refused []error, err error) {
	refused = make([]error, len(changes))
	err = s.saving(func(report DiagnosticSink) error {
		for i, c := range changes {
			refused[i] = s.set(c, report)
		}
		return nil
	})
	return refused, err
}

// saving is change for work whose changes are saved with it, made of what
// runtime.yaml holds. No other process writes the file from when it is read
// until it is written. disk is taken after that lock, so a reload does not
// wait for another process.
func (s *Service) saving(work func(report DiagnosticSink) error) error {
	return s.change(func(report DiagnosticSink) error {
		unlock, err := atomicfile.Lock(s.runtimePath)
		if err != nil {
			return s.unsavedError(err)
		}
		defer unlock()
		s.disk.Lock()
		defer s.disk.Unlock()
		if err := s.takeOverrides(report); err != nil {
			return s.unsavedError(err)
		}
		if err := work(report); err != nil {
			return err
		}
		if err := s.write(); err != nil {
			return s.unsavedError(err)
		}
		return nil
	})
}

func (s *Service) unsavedError(err error) error {
	return &LoadError{msg: fmt.Sprintf("cannot persist config to '%s': %v", s.runtimePath, err), err: err}
}

// takeOverrides publishes what runtime.yaml holds that is not taken yet.
// disk is held.
func (s *Service) takeOverrides(report DiagnosticSink) error {
	s.mu.Lock()
	replaced := s.unsaved.all != 0
	s.mu.Unlock()
	if replaced {
		return nil
	}
	overrides, err := readOverlay(s.runtimePath)
	if err != nil {
		return err
	}
	return s.take(overrides, report)
}

func (s *Service) take(overrides overlay, report DiagnosticSink) error {
	if s.taken != nil && bytes.Equal(s.taken.data, overrides.data) {
		return nil
	}
	if err := s.publish(report, func(cur layers) (layers, error) {
		return s.unsaved.over(cur.tree, overrides.tree, nil, report)
	}); err != nil {
		return err
	}
	s.taken = &overrides
	return nil
}

// write has runtime.yaml hold the overrides and what it held that was
// refused, when some change is unsaved: nothing to hold is no file. disk and
// the file's lock are held.
func (s *Service) write() error {
	s.mu.Lock()
	overrides, dirty, upTo := s.cur.Load().overrides(), s.unsaved.any(), s.unsaved.changes
	s.mu.Unlock()
	if !dirty {
		return nil
	}
	var content []byte
	if overrides.len() == 0 {
		if err := os.Remove(s.runtimePath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	} else {
		var err error
		if content, err = runtimeDocument(overrides); err != nil {
			return fmt.Errorf("render the runtime overrides: %w", err)
		}
		if err := atomicfile.WriteFile(s.runtimePath, content, 0o644); err != nil {
			return err
		}
	}
	s.taken = &overlay{data: content}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unsaved.saved(upTo)
	return nil
}

// RuntimeYAML renders the runtime overrides as runtime.yaml content.
func (s *Service) RuntimeYAML() (string, error) {
	out, err := runtimeDocument(s.cur.Load().overrides())
	return string(out), err
}

func runtimeDocument(overrides *table) ([]byte, error) {
	return yamlDocumentBytes(widenFloats(overrides))
}

// reloadMain re-reads the main config and runtime.yaml after a file
// change. A broken main file leaves everything as it was; an
// unreadable runtime.yaml keeps the runtime overrides.
func (s *Service) reloadMain() error {
	return s.change(func(report DiagnosticSink) error {
		s.disk.Lock()
		defer s.disk.Unlock()
		tree, err := loadTree(s.MainPath())
		s.setUnread(&s.unread.main, err)
		if err != nil {
			return err
		}
		overrides, unread := readRuntime(s.runtimePath)
		s.setUnread(&s.unread.runtime, unread)
		if err := s.publish(report, func(cur layers) (layers, error) {
			if unread != nil {
				overrides.tree = toPlain(cur.overrides())
			}
			return s.unsaved.over(tree, overrides.tree, cur.staged, report)
		}); err != nil {
			return err
		}
		if unread != nil {
			return fmt.Errorf("keeping the runtime overrides: %w", unread)
		}
		s.taken = &overrides
		return nil
	})
}

// reloadRuntime re-reads only runtime.yaml; an unreadable file keeps
// the current overrides.
func (s *Service) reloadRuntime() error {
	return s.change(func(report DiagnosticSink) error {
		s.disk.Lock()
		defer s.disk.Unlock()
		overrides, err := readRuntime(s.runtimePath)
		s.setUnread(&s.unread.runtime, err)
		if err != nil {
			return fmt.Errorf("keeping the runtime overrides: %w", err)
		}
		return s.take(overrides, report)
	})
}

// publish publishes the layers next makes of files that were read, which
// may differ anywhere. Whoever reads or writes the files holds disk, taken
// before mu: no reload publishes what it read before a save or before
// another reload.
func (s *Service) publish(report DiagnosticSink, next func(cur layers) (layers, error)) error {
	return s.swap(report, func(cur layers) (*revision, error) {
		to, err := next(cur)
		if err != nil {
			return nil, err
		}
		return &revision{layers: to, touched: []*table{cur.staged, to.staged, cur.configSet, to.configSet}}, nil
	})
}

// SubscribeSecrets registers fn for every reload of the .env files.
func (s *Service) SubscribeSecrets(fn func()) (cancel func()) {
	return s.subscribeSignal(s.secretsSubs, fn)
}

// SubscribeThemes registers fn for every change under themes/.
func (s *Service) SubscribeThemes(fn func()) (cancel func()) {
	return s.subscribeSignal(s.themeSubs, fn)
}

func (s *Service) subscribeSignal(subs map[int]func(), fn func()) func() {
	s.secretsMu.Lock()
	defer s.secretsMu.Unlock()
	id := s.nextSignal
	s.nextSignal++
	subs[id] = fn
	return func() {
		s.secretsMu.Lock()
		defer s.secretsMu.Unlock()
		delete(subs, id)
	}
}

func (s *Service) signal(subs map[int]func()) {
	s.secretsMu.Lock()
	fns := make([]func(), 0, len(subs))
	for _, fn := range subs {
		fns = append(fns, fn)
	}
	s.secretsMu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// Close stops hot reload.
func (s *Service) Close() {
	if s.watcher != nil {
		s.watcher.close()
	}
}
