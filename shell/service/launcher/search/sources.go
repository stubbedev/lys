package search

import (
	"context"
	"slices"
	"sync"
	"time"
)

// Watcher calls fn when anything at paths changes: WatchFiles for the
// files and directory entries at paths, WatchTrees for the whole trees
// under them (app.Application).
type Watcher interface {
	WatchFiles(paths []string, fn func()) (stop func(), err error)
	WatchTrees(paths []string, fn func()) (stop func(), err error)
}

// watchPaths is what a kept source watches, through a Watcher.
type watchPaths func(w Watcher, fn func()) (stop func(), err error)

// filesAt watches the files and directory entries at paths.
func filesAt(paths []string) watchPaths {
	return func(w Watcher, fn func()) (func(), error) { return w.WatchFiles(paths, fn) }
}

// treesAt watches the whole trees under paths.
func treesAt(paths []string) watchPaths {
	return func(w Watcher, fn func()) (func(), error) { return w.WatchTrees(paths, fn) }
}

// Sources keeps what the panel searches and rarely changes for the
// shell's lifetime: the rows of the apps, scripts, settings, projects and
// emoji, and the frecency store. A session shows the rows kept from the
// last one in its first frame and loads a source again only once a watch
// saw its files change, so opening the panel reads nothing from the disk.
type Sources struct {
	watch Watcher
	now   func() time.Time

	mu   sync.Mutex
	kept map[string]*keptRows

	freqMu sync.Mutex
	freq   *Frecency
}

// NewSources keeps rows refreshed through watch; nil watches nothing, so
// every session loads its sources again behind the rows it starts with.
func NewSources(watch Watcher, now func() time.Time) *Sources {
	return &Sources{watch: watch, now: now, kept: map[string]*keptRows{}}
}

// Frecency opens the store once with open and hands every later session
// the same one.
func (s *Sources) Frecency(open func() (*Frecency, error)) func() (*Frecency, error) {
	return func() (*Frecency, error) {
		s.freqMu.Lock()
		defer s.freqMu.Unlock()
		if s.freq != nil {
			return s.freq, nil
		}
		f, err := open()
		s.freq = f
		return f, err
	}
}

// Stamped is a source whose rows come from a version of it, the token
// its rows are as current as: the projects source's is the index snapshot
// they were found in. A Stamp compares with ==, and no two states of
// the source share one.
//
// A source that follows its own changes needs it: the tick that change
// announces reaches the keeper on another goroutine, so rows loaded
// just before a change would look current until that goroutine ran.
// The source's own version says so at once.
type Stamped interface {
	// Stamp is the source's version now.
	Stamp() any
}

// keepSpec says when a kept source is stale: something watch watches
// changed, or for a source that follows its own changes what changes
// subscribes to ticked instead; or it is older than maxAge. None of
// them is never.
type keepSpec struct {
	watch   watchPaths
	changes func() (ticks <-chan struct{}, stop func())
	maxAge  time.Duration
}

// keptRows is one source's rows between sessions.
type keptRows struct {
	mu      sync.Mutex
	entries []Entry
	has     bool
	// gen counts the changes seen; loaded is the gen the rows were loaded
	// at, so a change during a load leaves them stale.
	gen, loaded uint64
	at          time.Time
	maxAge      time.Duration
	// version is the source's version the rows were loaded at, and stamp
	// names its version now; a Stamped source's rows are current only
	// while the two are the same.
	version any
	stamp   func() any
	// unwatched is a source whose files cannot be watched: stale in every
	// session.
	unwatched bool
	stop      func()
}

func (k *keptRows) invalidate() {
	k.mu.Lock()
	k.gen++
	k.mu.Unlock()
}

// snapshot is the rows kept, whether there are any, and whether they are
// still current.
func (k *keptRows) snapshot(now time.Time) (entries []Entry, has, fresh bool) {
	k.mu.Lock()
	entries, has = k.entries, k.has
	fresh = has && !k.unwatched && (k.maxAge == 0 || now.Sub(k.at) < k.maxAge)
	stamp, version, loaded, gen := k.stamp, k.version, k.loaded, k.gen
	k.mu.Unlock()
	if !fresh {
		return entries, has, false
	}
	if stamp != nil {
		return entries, has, version != nil && version == stamp()
	}
	return entries, has, loaded == gen
}

func (k *keptRows) begin() uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.gen
}

func (k *keptRows) store(gen uint64, entries []Entry, at time.Time, version any) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.entries, k.has, k.loaded, k.at, k.version = entries, true, gen, at, version
}

// source is a provider a Sources keeps: loadWhole is its Load, reporting
// whether the rows it published last are its whole list.
type source struct {
	Loader
	loadWhole func(ctx context.Context, publish func([]Entry)) bool
}

// wholeSource is p as a source: whatever it published is its whole list.
func wholeSource[P interface {
	Loader
	Whole
}](p P) source {
	return source{Loader: p, loadWhole: func(ctx context.Context, publish func([]Entry)) bool {
		p.Load(ctx, publish)
		return true
	}}
}

// stagedSource is p as a source: its load says whether it was cut short.
func stagedSource[P interface {
	Loader
	Staged
}](p P) source {
	return source{Loader: p, loadWhole: p.LoadStaged}
}

// keep is p with its rows kept under key. A key no session asked for since
// the last retain is dropped with its watch.
func (s *Sources) keep(key string, p source, spec keepSpec) Loader {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := s.kept[key]
	if k == nil {
		k = &keptRows{maxAge: spec.maxAge}
		if spec.changes != nil {
			ticks, stop := spec.changes()
			go func() {
				for range ticks {
					k.invalidate()
				}
			}()
			k.stop = stop
		} else if spec.watch != nil {
			k.unwatched = true
			if s.watch != nil {
				if stop, err := spec.watch(s.watch, k.invalidate); err == nil {
					k.stop, k.unwatched = stop, false
				}
			}
		}
		s.kept[key] = k
	}
	if st, ok := p.Loader.(Stamped); ok {
		k.mu.Lock()
		k.stamp = st.Stamp
		k.mu.Unlock()
	}
	keeper := &kept{source: p, rows: k, now: s.now}
	if a, ok := p.Loader.(Answerer); ok {
		return keptAnswerer{keeper, a}
	}
	return keeper
}

// retain drops every kept source but keys, stopping their watches.
func (s *Sources) retain(keys []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, k := range s.kept {
		if slices.Contains(keys, key) {
			continue
		}
		if k.stop != nil {
			k.stop()
		}
		delete(s.kept, key)
	}
}

// kept is a session's provider over rows kept between sessions: its Load
// is the source's, remembering the rows it published last when they are
// its whole list, whether or not the session outlived the load.
type kept struct {
	source
	rows *keptRows
	now  func() time.Time
}

func (k *kept) keptRows() ([]Entry, bool, bool) { return k.rows.snapshot(k.now()) }

func (k *kept) standsFor() Provider { return k.Loader }

// Load implements Provider.
func (k *kept) Load(ctx context.Context, publish func([]Entry)) {
	gen := k.rows.begin()
	// The version is read before the source is: what it publishes is at
	// least this new, and a source that moved while it was read leaves
	// the rows merely stale, never current.
	version := k.version()
	var last []Entry
	got := false
	whole := k.loadWhole(ctx, func(entries []Entry) {
		last, got = entries, true
		publish(entries)
	})
	if got && whole {
		k.rows.store(gen, last, k.now(), version)
	}
}

// version is the source's version now, nil for one that names none.
func (k *kept) version() any {
	if st, ok := k.Loader.(Stamped); ok {
		return st.Stamp()
	}
	return nil
}

// keptAnswerer is a kept source that answers the query too.
type keptAnswerer struct {
	*kept
	Answerer
}
