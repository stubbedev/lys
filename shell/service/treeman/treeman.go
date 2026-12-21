// Package treeman is the treeman daemon client: worktree health as a
// status snapshot from the `treeman status` CLI, refreshed whenever
// the daemon's event socket signals activity.
package treeman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"iter"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stubbedev/fsd"

	"github.com/stubbedev/lys/desktop/feed"
	"github.com/stubbedev/lys/desktop/ipcsock"
	"github.com/stubbedev/lys/lib/xdg"
)

// Bucket is treeman 3's bucket of a worktree state; up and down are in
// progress. A name outside Buckets is kept as treeman sent it.
type Bucket string

// The buckets treeman 3 reports.
const (
	BucketStable Bucket = "stable"
	BucketUp     Bucket = "up"
	BucketDown   Bucket = "down"
	BucketFailed Bucket = "failed"
)

// Buckets are the buckets treeman 3 reports, most severe last.
var Buckets = []Bucket{BucketStable, BucketUp, BucketDown, BucketFailed}

// Known is whether b is one of Buckets.
func (b Bucket) Known() bool { return slices.Contains(Buckets, b) }

// UnmarshalJSON reads a bucket, logging one outside Buckets.
func (b *Bucket) UnmarshalJSON(data []byte) error { return unmarshalName(data, "bucket", Buckets, b) }

// State is treeman 3's lifecycle state of a worktree. A name outside
// States is kept as treeman sent it.
type State string

// The states treeman 3 reports.
const (
	StateReady     State = "ready"
	StateDormant   State = "dormant"
	StateDeferred  State = "deferred"
	StateQueued    State = "queued"
	StatePreparing State = "preparing"
	StateTeardown  State = "teardown"
	StateError     State = "error"
)

// States are the states treeman 3 reports.
var States = []State{StateReady, StateDormant, StateDeferred, StateQueued, StatePreparing, StateTeardown, StateError}

// Known is whether s is one of States.
func (s State) Known() bool { return slices.Contains(States, s) }

// UnmarshalJSON reads a state, logging one outside States.
func (s *State) UnmarshalJSON(data []byte) error { return unmarshalName(data, "state", States, s) }

func unmarshalName[T ~string](data []byte, kind string, known []T, out *T) error {
	var raw string
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("treeman worktree %s %s: %w", kind, data, err)
	}
	name := T(raw)
	if !slices.Contains(known, name) {
		log.Printf("treeman: unknown worktree %s %q", kind, name)
	}
	*out = name
	return nil
}

// Worktree is one active worktree, treeman 3's StatusWorktree; Branch
// is "" when detached.
type Worktree struct {
	Branch         string    `json:"branch"`
	Slug           string    `json:"slug"`
	State          State     `json:"state"`
	Bucket         Bucket    `json:"bucket"`
	IsMain         bool      `json:"is_main"`
	Path           string    `json:"path"`
	StateChangedAt time.Time `json:"state_changed_at"`
}

// Repo is one registered repo and its active worktrees.
type Repo struct {
	Repo      string     `json:"repo"`
	Total     uint32     `json:"total"`
	Worktrees []Worktree `json:"worktrees"`
}

// PrepareAction is what preparing the worktree runs: the prepare
// pipeline, or for a failed worktree, its setup, which runs
// before preparing it again, since the daemon refuses to prepare a
// worktree whose setup has not succeeded since it failed.
func (w Worktree) PrepareAction() Action {
	if w.Bucket == BucketFailed {
		return ActionFinalize
	}
	return ActionPrepare
}

// Worktrees are every repo's worktrees, each with its repo.
func (s Status) Worktrees() iter.Seq2[Repo, Worktree] {
	return func(yield func(Repo, Worktree) bool) {
		for _, r := range s.Repos {
			for _, wt := range r.Worktrees {
				if !yield(r, wt) {
					return
				}
			}
		}
	}
}

// FindWorktree is the worktree at path and its repo.
func (s Status) FindWorktree(path string) (Repo, Worktree, bool) {
	for r, wt := range s.Worktrees() {
		if wt.Path == path {
			return r, wt, true
		}
	}
	return Repo{}, Worktree{}, false
}

// Action is a worktree mutation.
type Action int

// Actions.
const (
	// ActionPrepare re-runs the prepare pipeline.
	ActionPrepare Action = iota
	// ActionReset drops and re-seeds the branch-scoped databases.
	ActionReset
	// ActionTeardown removes the worktree entirely.
	ActionTeardown
	// ActionFinalize re-runs the worktree's setup, then the prepare
	// pipeline.
	ActionFinalize
)

// Args are the treeman CLI arguments for the action on a worktree.
func (a Action) Args(path string) []string {
	switch a {
	case ActionReset:
		return []string{"db", "reset", path}
	case ActionTeardown:
		return []string{"worktree", "delete", path, "--yes"}
	case ActionFinalize:
		return []string{"worktree", "setup", path}
	}
	return []string{"db", "prepare", path}
}

// statusArgs are the treeman CLI arguments that print the status as
// JSON.
var statusArgs = []string{"status", "--json"}

// Status is the aggregated worktree health across every registered
// repo (treeman status's JSON).
type Status struct {
	Total  uint32 `json:"total"`
	Stable uint32 `json:"stable"`
	Up     uint32 `json:"up"`
	Down   uint32 `json:"down"`
	Failed uint32 `json:"failed"`
	Class  string `json:"class"`
	Repos  []Repo `json:"repos"`
}

// socketName is treeman's socket in the directory it is found in.
const socketName = "treeman.sock"

// socketPath mirrors treeman's own lookup order in env: $TREEMAN_SOCKET →
// $XDG_RUNTIME_DIR/treeman.sock → $XDG_DATA_HOME/treeman/treeman.sock
// → ~/.local/share/treeman/treeman.sock, the XDG directories as the
// specification reads them: one that is not an absolute path is unset.
func socketPath(env xdg.Env) (string, bool) {
	if p := env("TREEMAN_SOCKET"); p != "" {
		return p, true
	}
	if dir, ok := env.RuntimeHome(); ok {
		return filepath.Join(dir, socketName), true
	}
	dir, ok := env.DataDir("treeman")
	if !ok {
		return "", false
	}
	return filepath.Join(dir, socketName), true
}

const subscribeRequest = `{"method":"event_subscribe","event_subscribe":{}}` + "\n"

// Source is the module's seam.
type Source interface {
	// Status is the latest snapshot: nil until treeman reported one, and for good when
	// treeman is not installed.
	Status() *Status
	// Subscribe ticks when Status changes. The channel closes when the
	// source stops; stop unsubscribes.
	Subscribe(ctx context.Context) (<-chan struct{}, func(), error)
	// RunAction queues an action with the treeman daemon; the status
	// subscription reports its progress. A failure carries the
	// command's stderr.
	RunAction(ctx context.Context, action Action, path string) error
}

// The service's timing: how often the status is looked at with no
// daemon to report it (a daemon appearing is seen at once through the
// watch on its socket's directory), and the window an event burst
// collapses into one fetch.
const (
	reconnectDelay = time.Minute
	debounce       = 200 * time.Millisecond
	outputDelay    = time.Second
)

// System is the real client, built by New.
type System struct {
	binary    string
	socket    string
	hasSocket bool
	// retry is reconnectDelay (shorter under test).
	retry time.Duration

	mu     sync.Mutex
	status *Status

	changes feed.Tick
	start   sync.Once
	halt    sync.Once
	stopped chan struct{}
	ended   chan struct{}
}

// New builds the client for the given treeman binary, finding the
// daemon's socket where env places it.
func New(binary string, env xdg.Env) *System {
	if binary == "" {
		binary = "treeman"
	}
	s := &System{binary: binary, retry: reconnectDelay, stopped: make(chan struct{}), ended: make(chan struct{})}
	s.socket, s.hasSocket = socketPath(env)
	return s
}

// Status implements Source.
func (s *System) Status() *Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

// fetchOutcome classifies one `treeman status` run.
type fetchOutcome int

const (
	// fetchData parsed a status.
	fetchData fetchOutcome = iota
	// fetchEmpty ran without usable data (non-zero exit, bad JSON):
	// the last status stands.
	fetchEmpty
	// fetchUnavailable could not find the binary: treeman is not
	// installed.
	fetchUnavailable
)

// fetch runs `treeman status --json` and classifies the run.
func (s *System) fetch(ctx context.Context) (*Status, fetchOutcome) {
	cmd := exec.CommandContext(ctx, s.binary, statusArgs...) //nolint:gosec // the binary name is the client's own
	cmd.WaitDelay = outputDelay
	out, err := cmd.Output()
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return nil, fetchUnavailable
	}
	if err != nil {
		return nil, fetchEmpty
	}
	var status Status
	if err := json.Unmarshal(out, &status); err != nil {
		log.Printf("treeman: cannot parse status JSON: %v", err)
		return nil, fetchEmpty
	}
	return &status, fetchData
}

// refresh fetches and publishes a changed status; false when treeman
// is not installed, which ends the loop instead of re-spawning a
// missing command every reconnect.
func (s *System) refresh(ctx context.Context) bool {
	next, outcome := s.fetch(ctx)
	switch outcome {
	case fetchUnavailable:
		return false
	case fetchEmpty:
		return true
	}
	s.mu.Lock()
	changed := !reflect.DeepEqual(s.status, next)
	if changed {
		s.status = next
	}
	s.mu.Unlock()
	if changed {
		feed.Notify(&s.changes)
	}
	return true
}

// Subscribe implements Source; the first subscription starts the
// service loop.
func (s *System) Subscribe(ctx context.Context) (<-chan struct{}, func(), error) {
	s.start.Do(func() {
		go func() {
			defer close(s.ended)
			s.run()
		}()
	})
	ticks, stop := s.changes.Subscribe()
	go func() {
		select {
		case <-ctx.Done():
		case <-s.stopped:
		}
		stop()
	}()
	return ticks, stop, nil
}

// run is the service loop: fetch (which works with the daemon down),
// follow the daemon's events, and after the stream drops or the daemon
// is absent wait for its socket or the next look at the status.
func (s *System) run() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		<-s.stopped
		cancel()
	}()
	socket, appeared, watchErrs := s.watchSocket()
	if socket != nil {
		defer func() { _ = socket.Close() }()
	}
	for {
		if !s.refresh(ctx) {
			return
		}
		s.consume(ctx)
		if !s.awaitDaemon(ctx, appeared, watchErrs) {
			return
		}
	}
}

// watchSocket watches the directory the daemon's socket appears in; a
// nil channel when it cannot be watched, which leaves the periodic look.
func (s *System) watchSocket() (*fsd.Watcher, <-chan fsd.Event, <-chan error) {
	if !s.hasSocket {
		return nil, nil, nil
	}
	watcher, err := fsd.New(fsd.WithBaseDir(filepath.Dir(s.socket)), fsd.WithPaths("*"), fsd.WithKinds(fsd.Create))
	if err != nil {
		log.Printf("treeman: cannot watch for the daemon: %v", err)
		return nil, nil, nil
	}
	return watcher, watcher.Events(), watcher.Errors()
}

// awaitDaemon sleeps until the socket is there or retry passed; false
// when ctx ended. Other files appearing beside the socket spawn nothing.
func (s *System) awaitDaemon(ctx context.Context, appeared <-chan fsd.Event, watchErrs <-chan error) bool {
	timer := time.NewTimer(s.retry)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return false
		case <-timer.C:
			return true
		case _, open := <-appeared:
			if !open {
				appeared = nil
				continue
			}
			if _, err := os.Stat(s.socket); err == nil {
				return true
			}
		case err, open := <-watchErrs:
			if !open {
				watchErrs = nil
				continue
			}
			if errors.Is(err, fsd.ErrOverflow) {
				if _, statErr := os.Stat(s.socket); statErr == nil {
					return true
				}
				continue
			}
			log.Printf("treeman: file watch: %v", err)
		}
	}
}

// consume follows one event connection, refreshing once per debounced
// burst, until the stream ends or ctx does. An absent daemon returns
// at once.
func (s *System) consume(ctx context.Context) {
	if !s.hasSocket {
		return
	}
	conn, err := ipcsock.Standard.Stream(s.socket, []byte(subscribeRequest))
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()
	lines := make(chan string, 8)
	go readLines(conn, lines, ctx.Done())
	timer := time.NewTimer(debounce)
	timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case _, ok := <-lines:
			if !ok {
				return
			}
			timer.Reset(debounce)
		case <-timer.C:
			s.refresh(ctx)
		}
	}
}

// Stop terminates the event loop, closes every subscriber, and returns
// once the loop has ended; a loop not started by then never starts.
func (s *System) Stop() {
	s.halt.Do(func() {
		close(s.stopped)
		s.changes.Close()
	})
	s.start.Do(func() { close(s.ended) })
	<-s.ended
}

// RunAction implements Source: the CLI's stderr is the
// error on a non-zero exit.
func (s *System) RunAction(ctx context.Context, action Action, path string) error {
	var stderr strings.Builder
	cmd := exec.CommandContext(ctx, s.binary, action.Args(path)...) //nolint:gosec // the binary name is the client's own
	cmd.Stderr = &stderr
	cmd.WaitDelay = outputDelay
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return errors.New(msg)
		}
		return err
	}
	return nil
}
