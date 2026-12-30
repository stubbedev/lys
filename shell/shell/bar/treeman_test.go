package bar

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/desktop/shell/barview"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/shell/service/treeman"
	"github.com/stubbedev/lys/ui/widget"
)

// fakeTreeman is a scripted treeman.Source, safe across a follow
// goroutine and the test.
type fakeTreeman struct {
	mu        sync.Mutex
	status    *treeman.Status
	ticks     chan struct{}
	actionErr error
	actions   []string
}

func (f *fakeTreeman) Status() *treeman.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func (f *fakeTreeman) setStatus(s *treeman.Status) {
	f.mu.Lock()
	f.status = s
	f.mu.Unlock()
}

// Subscribe hands out ticks, or a closed channel when none is scripted.
func (f *fakeTreeman) Subscribe(context.Context) (<-chan struct{}, func(), error) {
	if f.ticks != nil {
		return f.ticks, func() {}, nil
	}
	ticks := make(chan struct{}, 4)
	close(ticks)
	return ticks, func() {}, nil
}

func (f *fakeTreeman) RunAction(_ context.Context, a treeman.Action, path string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.actions = append(f.actions, strings.Join(a.Args(path), " "))
	return f.actionErr
}

func (f *fakeTreeman) ran() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.actions)
}

func TestTreemanLabel(t *testing.T) {
	status := &treeman.Status{Total: 5, Stable: 2, Up: 1, Down: 1, Failed: 1}
	if got := treemanLabel("{{ total }}: {{ stable }} {{ up }} {{ down }} {{ failed }}", status); got != "5: 2 1 1 1" {
		t.Errorf("= %q", got)
	}
	if got := treemanLabel("{{ total }}", &treeman.Status{}); got != "0" {
		t.Errorf("= %q", got)
	}
}

func TestLoadFileAppliesTreeman(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	good := "modules:\n  treeman:\n    format: \"[{{ total }}]\"\n    hide-if-empty: true\n    icon-failed: tb-x-symbolic\n"
	if err := osWrite(path, good); err != nil {
		t.Fatal(err)
	}
	c, err := config.LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if c.Treeman.Format != "[{{ total }}]" || !c.Treeman.HideIfEmpty {
		t.Errorf("config = %+v", c.Treeman)
	}
	if got := c.Treeman.IconFailed; got != "tb-x-symbolic" {
		t.Errorf("icon-failed = %q", got)
	}
	if got := c.Treeman.IconPreparing; got != config.TreemanAnimatedIcon {
		t.Errorf("icon-preparing default changed: %q", got)
	}

	if err := osWrite(path, "modules:\n  treeman:\n    format: \"\"\n"); err != nil {
		t.Fatal(err)
	}
	// The schema puts no constraint on the format string.
	if _, err := config.LoadFile(path); err != nil {
		t.Errorf("empty format: accepted by the schema, got %v", err)
	}
}

// treemanStatusOf is a status of one repo with a worktree in each of
// buckets, its state the one treeman pairs with the bucket.
func treemanStatusOf(buckets ...treeman.Bucket) *treeman.Status {
	states := map[treeman.Bucket]treeman.State{
		treeman.BucketStable: treeman.StateReady, treeman.BucketUp: treeman.StatePreparing,
		treeman.BucketDown: treeman.StateTeardown, treeman.BucketFailed: treeman.StateError,
	}
	repo := treeman.Repo{Repo: "r", Total: uint32(len(buckets))}
	for i, b := range buckets {
		state, ok := states[b]
		if !ok {
			state = treeman.StateReady
		}
		repo.Worktrees = append(repo.Worktrees, treeman.Worktree{Branch: string(b), State: state, Bucket: b, Path: "/w/" + strconv.Itoa(i)})
	}
	return &treeman.Status{Total: repo.Total, Repos: []treeman.Repo{repo}}
}

// decodeTreemanStatus reads a treeman 3 `status --json` payload the
// service's tests keep.
func decodeTreemanStatus(t *testing.T, name string) *treeman.Status {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "service", "treeman", "testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var st treeman.Status
	if err := json.Unmarshal(data, &st); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return &st
}

// Every worktree treeman 3 reports in progress animates the icon, by
// its bucket and whatever its state is named, set up on the icon's
// right branch and torn down on its left; resting and failed ones do
// not. A bucket this client does not know is neither read as resting
// nor guessed at: it adds nothing to the icon and marks the module
// unknown.
func TestTreeman3StatesAnimate(t *testing.T) {
	logtest.Capture(t)
	setUp := config.TreemanActivity{Preparing: true}
	tornDown := config.TreemanActivity{TearingDown: true}
	want := map[string]struct {
		activity config.TreemanActivity
		busy     bool
	}{
		"ready":           {config.TreemanActivity{}, false},
		"dormant":         {config.TreemanActivity{}, false},
		"deferred":        {config.TreemanActivity{}, false},
		"queued up":       {setUp, true},
		"preparing":       {setUp, true},
		"queued down":     {tornDown, true},
		"teardown":        {tornDown, true},
		"error":           {config.TreemanActivity{Failed: true}, false},
		"frobnicating up": {setUp, true},
		"ready sideways":  {config.TreemanActivity{}, false},
	}
	seen := map[string]bool{}
	for _, name := range []string{"status-setting-up.json", "status-tearing-down.json", "status-crafted.json"} {
		for _, wt := range decodeTreemanStatus(t, name).Worktrees() {
			key := string(wt.State)
			if wt.State == treeman.StateQueued || !wt.State.Known() {
				key += " " + string(wt.Bucket)
			}
			if !wt.Bucket.Known() {
				key = string(wt.State) + " " + string(wt.Bucket)
			}
			w, ok := want[key]
			if !ok {
				t.Errorf("%s: no expectation for %s", name, key)
				continue
			}
			seen[key] = true
			single := &treeman.Status{Total: 1, Repos: []treeman.Repo{{Repo: "r", Total: 1, Worktrees: []treeman.Worktree{wt}}}}
			got := treemanDisplay(config.DefaultsTreeman(), single)
			busy := got.activity.Preparing || got.activity.TearingDown
			if got.activity != w.activity || busy != w.busy {
				t.Errorf("%s %s: activity %+v busy %v, want %+v busy %v", name, key, got.activity, busy, w.activity, w.busy)
			}
			if known := wt.Bucket.Known() && wt.State.Known(); got.unknown == known {
				t.Errorf("%s %s: unknown %v", name, key, got.unknown)
			}
		}
	}
	for key := range want {
		if !seen[key] {
			t.Errorf("no payload has %s", key)
		}
	}

	busy := decodeTreemanStatus(t, "status-setting-up.json")
	if got := treemanDisplay(config.DefaultsTreeman(), busy).activity.State(); got != config.TreemanPreparing {
		t.Errorf("the live setup payload puts the icon in %q, want %q", got, config.TreemanPreparing)
	}
	down := decodeTreemanStatus(t, "status-tearing-down.json")
	if got := treemanDisplay(config.DefaultsTreeman(), down).activity.State(); got != config.TreemanTearingDown {
		t.Errorf("the live teardown payload puts the icon in %q, want %q", got, config.TreemanTearingDown)
	}
}

// The watcher's update: the icon follows the worst bucket, the classes
// name a failure, a teardown and a setup apart so all show at once,
// hide-if-empty collapses the module root on an empty daemon and only
// then, and a missing treeman reads "--".
func TestTreemanModuleFollowsBuckets(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	src := &fakeTreeman{status: &treeman.Status{Total: 1, Stable: 1}}
	ctx.Treeman = src
	module, err := createOnHeadlessLoop(config.ModuleTreeman, ctx)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	tm := module.(*treemanModule)
	chrome := widget.NewBox(widget.Row, 0, 0)
	tm.setChrome(chrome)
	label := findLabel(module.Root())
	if got := label.Text(); got != "1" || tm.icon.Name() != cfg.Treeman.IconName || !chrome.Visible() {
		t.Fatalf("resting: label %q icon %q visible %v", got, tm.icon.Name(), chrome.Visible())
	}
	cfg.Treeman.IconPreparing, cfg.Treeman.IconTearingDown, cfg.Treeman.IconFailed = "tb-loader-symbolic", "tb-trash-symbolic", "tb-x-symbolic"
	for _, tc := range []struct {
		buckets  []treeman.Bucket
		icon     string
		activity config.TreemanActivity
		on       []string
	}{
		{[]treeman.Bucket{treeman.BucketStable, treeman.BucketUp}, cfg.Treeman.IconPreparing, config.TreemanActivity{Preparing: true}, []string{"preparing"}},
		{[]treeman.Bucket{treeman.BucketDown}, cfg.Treeman.IconTearingDown, config.TreemanActivity{TearingDown: true}, []string{"tearing-down"}},
		{[]treeman.Bucket{treeman.BucketUp, treeman.BucketDown}, cfg.Treeman.IconTearingDown, config.TreemanActivity{TearingDown: true, Preparing: true}, []string{"tearing-down", "preparing"}},
		{[]treeman.Bucket{treeman.BucketStable, treeman.BucketFailed}, cfg.Treeman.IconFailed, config.TreemanActivity{Failed: true}, nil},
		{[]treeman.Bucket{treeman.BucketDown, treeman.BucketFailed}, cfg.Treeman.IconFailed, config.TreemanActivity{Failed: true, TearingDown: true}, []string{"tearing-down"}},
		{[]treeman.Bucket{treeman.BucketUp, treeman.BucketDown, treeman.BucketFailed}, cfg.Treeman.IconFailed, config.TreemanActivity{Failed: true, TearingDown: true, Preparing: true}, []string{"tearing-down", "preparing"}},
		{[]treeman.Bucket{treeman.BucketStable}, cfg.Treeman.IconName, config.TreemanActivity{}, nil},
		{[]treeman.Bucket{treeman.BucketStable, "sideways"}, cfg.Treeman.IconName, config.TreemanActivity{}, []string{"unknown"}},
	} {
		status := treemanStatusOf(tc.buckets...)
		src.status = status
		tm.refresh()
		if tm.icon.Name() != tc.icon {
			t.Errorf("%v: icon %q, want %q", tc.buckets, tm.icon.Name(), tc.icon)
		}
		if got := treemanDisplay(cfg.Treeman, status).activity; got != tc.activity {
			t.Errorf("%v: activity %+v, want %+v", tc.buckets, got, tc.activity)
		}
		if failed := tm.btn.Look() == barview.Failed; failed != tc.activity.Failed {
			t.Errorf("%v: looks failed %v", tc.buckets, failed)
		}
		for _, class := range []string{"preparing", "tearing-down", "unknown"} {
			if want := slices.Contains(tc.on, class); widget.HasClass(chrome, class) != want {
				t.Errorf("%v: .%s on %v, want %v (classes %v)", tc.buckets, class, !want, want, chrome.Classes())
			}
		}
	}

	src.status = &treeman.Status{}
	tm.refresh()
	if !chrome.Visible() || tm.btn.Look() == barview.Failed {
		t.Errorf("empty without hide-if-empty: visible %v classes %v", chrome.Visible(), chrome.Classes())
	}
	cfg.Treeman.HideIfEmpty = true
	tm.refresh()
	if chrome.Visible() {
		t.Error("hide-if-empty left the empty module shown")
	}

	cfg.Treeman.HideIfEmpty = false
	src.status = nil
	tm.refresh()
	if got := label.Text(); got != "--" || tm.icon.Name() != cfg.Treeman.IconName {
		t.Errorf("unavailable: label %q icon %q, want -- and the resting icon", got, tm.icon.Name())
	}
}
