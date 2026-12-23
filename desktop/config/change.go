package config

import (
	"maps"
	"reflect"
	"slices"
	"strings"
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

// change has work make changes to the config, and what it reports and
// publishes told once work holds no lock any more: a sink or a subscriber
// may change the config itself.
func (s *Service) change(work func(report DiagnosticSink) error) error {
	var found []Diagnostic
	err := work(func(d Diagnostic) { found = append(found, d) })
	for _, d := range found {
		s.sink(d)
	}
	s.deliver()
	return err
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
	old := *s.cur.Load()
	to, err := next(old)
	if to == nil || err != nil {
		return err
	}
	to.cfg.Animations.session = s.session
	s.cur.Store(&to.layers)
	if old.cfg.Animations.session != to.cfg.Animations.session || leavesDiffer(old.cfg, to.cfg, to.touched) {
		for _, sub := range s.subs {
			s.undelivered = append(s.undelivered, delivery{to.cfg, sub})
		}
	}
	if warning := s.shadowedMotionKey(to.layers); warning != nil {
		report(*warning)
	}
	return nil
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

// unsaved are the runtime overrides that were set or dropped since they
// were last saved, by canonical path, each with the number of its change.
// A reload keeps them, and a save applies them to what the file holds.
type unsaved struct {
	changes uint64
	at      map[string]uint64
	// all is the change that dropped every override, 0 for none: nothing
	// the file holds is in effect.
	all uint64
}

func (u *unsaved) add(paths ...string) {
	if u.at == nil {
		u.at = map[string]uint64{}
	}
	u.changes++
	for _, path := range paths {
		u.at[path] = u.changes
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
	maps.DeleteFunc(u.at, func(_ string, change uint64) bool { return change <= upTo })
}

// over is the layers of the config file tree and the overrides that were
// read, with the unsaved ones as cur has them. warn is build's.
func (u *unsaved) over(cur layers, tree, overrides any, warn *table, report DiagnosticSink) (layers, error) {
	if u.all != 0 {
		overrides = nil
	}
	next, _ := build(tree, overrides, warn, report)
	if len(u.at) == 0 {
		return next, nil
	}
	for path := range u.at {
		value, set := stagedLeaf(cur.staged, path)
		if !set {
			if err := next.dropOverride(path); err != nil {
				return layers{}, err
			}
			continue
		}
		setStaged(next.staged, path, value)
		fieldAt(valueOf(next.cfg), path).Set(fieldAt(valueOf(cur.cfg), path))
	}
	next.staged = schemaOrdered(next.staged, typeOf[Config]())
	return next, nil
}

// dropOverride takes the runtime override at a canonical path out of l,
// whose config and staged table are its own.
func (l layers) dropOverride(path string) error {
	base, err := layeredBelowRuntime(l.configSet, path)
	if err != nil {
		return err
	}
	fieldAt(valueOf(l.cfg), path).Set(base)
	deleteStaged(l.staged, strings.Split(path, "."))
	return nil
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
