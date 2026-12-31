package config

import (
	"cmp"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
)

// Change is a change of one runtime override.
type Change struct {
	// Path is the override's dot path.
	Path string
	// To is what the override is set to, made of the config that is
	// current: no other change is published before this one. It may read
	// the config but not change it. False changes nothing.
	To func(cur *Config) (value any, set bool)
}

// Set is the change of the override at path to value.
func Set(path string, value any) Change {
	return Change{Path: path, To: func(*Config) (any, bool) { return value, true }}
}

// Changes are the settings a publish changed: the dot path of each whose
// value differs, or the layer its value comes from.
type Changes struct{ paths []string }

// ChangesOf is a change of the settings at paths; "" is all of them.
func ChangesOf(paths ...string) Changes { return Changes{paths} }

// Any reports whether anything changed.
func (c Changes) Any() bool { return len(c.paths) > 0 }

// Touch reports whether the setting at path changed, one under it, or one
// it is under; "" is the whole config.
func (c Changes) Touch(path string) bool {
	return slices.ContainsFunc(c.paths, func(changed string) bool { return holdsPath(changed, path) || holdsPath(path, changed) })
}

// holdsPath reports whether path is at or under the setting at above.
func holdsPath(above, path string) bool {
	rest, ok := strings.CutPrefix(path, above)
	return ok && (rest == "" || above == "" || rest[0] == '.')
}

// Journal is the changes published to a config, in order, for readers that
// each follow them at their own pace. One goroutine at a time adds to it.
type Journal struct{ last atomic.Pointer[journalEntry] }

type journalEntry struct {
	changes Changes
	next    atomic.Pointer[journalEntry]
}

func (j *Journal) head() *journalEntry {
	if j.last.Load() == nil {
		j.last.CompareAndSwap(nil, &journalEntry{})
	}
	return j.last.Load()
}

// Add publishes c, none for one that changed nothing.
func (j *Journal) Add(c Changes) {
	if !c.Any() {
		return
	}
	before, added := j.head(), &journalEntry{changes: c}
	j.last.Store(added)
	before.next.Store(added)
}

// Cursor is a reader's place after everything published so far.
func (j *Journal) Cursor() Cursor { return Cursor{j.head()} }

// Cursor is how far a reader has followed a Journal.
type Cursor struct{ at *journalEntry }

// Next is what was published since the cursor was taken, or Next last
// called.
func (c *Cursor) Next() Changes {
	var since Changes
	for next := c.at.next.Load(); next != nil; next = c.at.next.Load() {
		c.at = next
		since.paths = append(since.paths, next.changes.paths...)
	}
	return since
}

// Changes is a reader's place after what is published so far. A change its
// Next names is in effect by then: Config has it.
func (s *Service) Changes() Cursor { return s.journal.Cursor() }

// change has work make changes to the config, and what it reports and
// publishes told once work holds no lock any more: a sink or a subscriber
// may change the config itself.
func (s *Service) change(work func(report DiagnosticSink) error) (err error) {
	s.reporting(func(report DiagnosticSink) { err = work(report) })
	return err
}

func (s *Service) reporting(work func(report DiagnosticSink)) {
	var found []Diagnostic
	work(func(d Diagnostic) { found = append(found, d) })
	for _, d := range found {
		s.sink(d)
	}
	s.deliver()
}

// revision is a config to publish. Only the session and the leaves the
// touched tables name can differ from the one before. Its config is fresh:
// nobody else has it yet.
type revision struct {
	layers

	touched []*table
}

// swap publishes what next makes of the config that is current, which no
// other change can replace meanwhile: nothing else stores cur. Nil
// publishes nothing.
func (s *Service) swap(report DiagnosticSink, next func(cur layers) (*revision, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	to, err := next(*s.cur.Load())
	if to == nil || err != nil {
		return err
	}
	s.adopt(report, *to)
	return nil
}

// adopt makes to the current config. s.mu is held.
func (s *Service) adopt(report DiagnosticSink, to revision) {
	old := *s.cur.Load()
	to.cfg.Animations.session = s.session
	s.cur.Store(&to.layers)
	values, sources := changedLeaves(old, to)
	if old.cfg.Animations.session != to.cfg.Animations.session {
		values = append(values, reducedMotionKey)
	}
	s.journal.Add(ChangesOf(slices.Concat(values, sources)...))
	if len(values) > 0 {
		for _, sub := range s.subs {
			s.undelivered = append(s.undelivered, delivery{to.cfg, sub})
		}
	}
	if warning := s.shadowedMotionKey(to.layers); warning != nil {
		report(*warning)
	}
}

type subscription struct {
	fn        func(*Config)
	cancelled bool
}

// delivery is a published config still to be handed to a subscriber.
type delivery struct {
	cfg *Config
	to  *subscription
}

// Subscribe has fn handed every config that is published from now on and
// differs from the one before, and the current one first unless that is
// seen, the one the caller has already. fn is called with one config at a
// time, in the order they were published, on the goroutine of any change.
// It may change the config: that is delivered once fn has returned. While
// another delivery is under way, a change and Subscribe return before
// theirs. The returned func unsubscribes.
func (s *Service) Subscribe(seen *Config, fn func(*Config)) (cancel func()) {
	sub := &subscription{fn: fn}
	s.mu.Lock()
	s.subs = append(s.subs, sub)
	if now := s.Config(); now != seen {
		s.undelivered = append(s.undelivered, delivery{now, sub})
	}
	s.mu.Unlock()
	s.deliver()
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		sub.cancelled = true
		s.subs = slices.DeleteFunc(s.subs, func(other *subscription) bool { return other == sub })
	}
}

// deliver hands out what is undelivered, unless that is being done
// already: whoever does it also takes what is published meanwhile.
func (s *Service) deliver() {
	if !s.startDelivering() {
		return
	}
	for next, ok := s.nextDelivery(); ok; next, ok = s.nextDelivery() {
		next.to.fn(next.cfg)
	}
}

func (s *Service) startDelivering() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.delivering {
		return false
	}
	s.delivering = true
	return true
}

// nextDelivery takes the oldest delivery whose subscriber is still there;
// with none left, delivering ends.
func (s *Service) nextDelivery() (delivery, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(s.undelivered) > 0 {
		next := s.undelivered[0]
		s.undelivered = s.undelivered[1:]
		if !next.to.cancelled {
			return next, true
		}
	}
	s.undelivered = nil
	s.delivering = false
	return delivery{}, false
}

// edit is a change of the runtime layer that can be made again of layers
// read since.
type edit struct {
	// path is what it changes: a leaf, a field of a value struct, or a
	// refused value.
	path string
	// make makes it in layers whose config and staged table are their own.
	// False is that nothing was there to drop.
	make func(l *layers) (made bool, err error)
}

// setLeaf sets the override of a leaf to v, which encodes as encoded.
func setLeaf(leaf string, encoded any, v reflect.Value) func(*layers) (bool, error) {
	return func(l *layers) (bool, error) {
		l.setOverride(leaf, encoded, v)
		return true, nil
	}
}

// setField sets one field of the value struct at leaf, nil for unset, and
// overrides the struct with the rest of it as it is in effect.
func setField(leaf, sub string, field any) func(*layers) (bool, error) {
	return func(l *layers) (bool, error) {
		at := fieldAt(valueOf(l.cfg), leaf)
		v, err := decodeLeaf(at.Type(), withField(plainAt(l.cfg, leaf), sub, field))
		if err != nil {
			return false, fmt.Errorf("config: change %s in %s: %w", sub, leaf, err)
		}
		l.setOverride(leaf, encodeValue(v), v)
		return true, nil
	}
}

// resetField gives one field of an overridden value struct what the layers
// below have.
func resetField(leaf, sub string) func(*layers) (bool, error) {
	return func(l *layers) (bool, error) {
		if !stagedAt(l.staged, leaf) {
			return false, nil
		}
		base, err := layeredBelowRuntime(l.configSet, leaf)
		if err != nil {
			return false, err
		}
		field, _ := PathValue(toPlain(encodeValue(base)), sub)
		return setField(leaf, sub, field)(l)
	}
}

// plainAt is the value of the leaf at a canonical path as SetByPath takes
// it, nil for an optional one that is unset.
func plainAt(cfg *Config, leaf string) any {
	return toPlain(encodeValue(fieldAt(valueOf(cfg), leaf)))
}

// withField is v, a plain value struct or none, with the field at sub set,
// or removed for a nil value: a copy.
func withField(v any, sub string, field any) map[string]any {
	out := plainCopy(v)
	head, rest, nested := strings.Cut(sub, ".")
	switch {
	case nested:
		out[head] = withField(out[head], rest, field)
	case field == nil:
		delete(out, head)
	default:
		out[head] = field
	}
	return out
}

// unsaved are the edits made since the last save, by what they change,
// each with the number of its change. A reload keeps them, and a save makes
// them of what the file holds.
type unsaved struct {
	changes uint64
	at      map[string]numberedEdit
	// all is the change that dropped every override, 0 for none: nothing
	// the file holds is in effect.
	all uint64
}

type numberedEdit struct {
	edit

	change uint64
}

func (u *unsaved) add(edits ...edit) {
	if u.at == nil {
		u.at = map[string]numberedEdit{}
	}
	u.changes++
	for _, e := range edits {
		u.at[e.path] = numberedEdit{e, u.changes}
	}
}

func (u *unsaved) dropAll() {
	u.changes++
	u.at, u.all = nil, u.changes
}

func (u *unsaved) any() bool { return u.all != 0 || len(u.at) > 0 }

// saved forgets the changes up to the one numbered upTo.
func (u *unsaved) saved(upTo uint64) {
	if u.all <= upTo {
		u.all = 0
	}
	maps.DeleteFunc(u.at, func(_ string, e numberedEdit) bool { return e.change <= upTo })
}

// inOrder are the edits in the order they were made: one of a leaf and one
// of a field of it give what the later leaves.
func (u *unsaved) inOrder() []numberedEdit {
	return slices.SortedFunc(maps.Values(u.at), func(a, b numberedEdit) int {
		return cmp.Or(cmp.Compare(a.change, b.change), cmp.Compare(a.path, b.path))
	})
}

// over is the layers of the config file tree and the overrides that were
// read, with the unsaved edits made of them. warn is build's.
func (u *unsaved) over(tree, overrides any, warn *table, report DiagnosticSink) (layers, error) {
	if u.all != 0 {
		overrides = nil
	}
	next := build(tree, overrides, warn, report)
	if len(u.at) == 0 {
		return next, nil
	}
	for _, e := range u.inOrder() {
		if _, err := e.make(&next); err != nil {
			return layers{}, err
		}
	}
	next.staged = schemaOrdered(next.staged, typeOf[Config]())
	return next, nil
}

// setOverride overrides the leaf at a canonical path with v, which encodes
// as encoded. The config and the staged table of l are its own.
func (l *layers) setOverride(leaf string, encoded any, v reflect.Value) {
	l.replaceRefused(leaf)
	setStaged(l.staged, leaf, encoded)
	fieldAt(valueOf(l.cfg), leaf).Set(v)
}

// dropOverride takes the runtime override at a canonical path out of l,
// whose config and staged table are its own, or what was refused there.
func (l *layers) dropOverride(leaf string) (dropped bool, err error) {
	if !stagedAt(l.staged, leaf) {
		return l.dropRefused(leaf), nil
	}
	base, err := layeredBelowRuntime(l.configSet, leaf)
	if err != nil {
		return false, err
	}
	fieldAt(valueOf(l.cfg), leaf).Set(base)
	deleteStaged(l.staged, strings.Split(leaf, "."))
	return true, nil
}

// replaceRefused drops what was refused at leaf, or as a section above it,
// for an override of leaf.
func (l *layers) replaceRefused(leaf string) {
	l.refused = without(l.refused, func(r refusal) bool {
		return r.path == leaf || strings.HasPrefix(leaf, r.path+".")
	})
}

// dropRefused drops what was refused at path, false for nothing.
func (l *layers) dropRefused(path string) bool {
	before := len(l.refused)
	l.refused = without(l.refused, func(r refusal) bool { return r.path == path })
	return len(l.refused) < before
}

// without is refused but for what drop takes, a copy when it takes some:
// published layers share the slice.
func without(refused []refusal, drop func(refusal) bool) []refusal {
	if !slices.ContainsFunc(refused, drop) {
		return refused
	}
	return slices.DeleteFunc(slices.Clone(refused), drop)
}

// overrides is what runtime.yaml is to hold: the runtime leaves in effect,
// and what was refused as it was written.
func (l layers) overrides() *table {
	if len(l.refused) == 0 {
		return l.staged
	}
	out := cloneTable(l.staged)
	for _, r := range l.refused {
		setStagedKey(out, r.section, r.key, r.value)
	}
	return out
}

// stagedPaths is the canonical path of each leaf in staged, a table of t.
func stagedPaths(staged *table, t reflect.Type) []string {
	var paths []string
	for _, key := range staged.keys {
		f := mustFieldByKey(t, key)
		if !isContainer(f.typ) {
			paths = append(paths, key)
			continue
		}
		for _, below := range stagedPaths(stagedContainer(staged, key), f.typ) {
			paths = append(paths, joinPath(key, below))
		}
	}
	return paths
}
