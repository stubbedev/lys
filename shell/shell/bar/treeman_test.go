package bar

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/stubbedev/lys/desktop/config"
	"github.com/stubbedev/lys/ui/widget"

	"github.com/stubbedev/lys/shell/service/treeman"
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

// The watcher's update: the icon follows the worst bucket, the classes
// name the ending and a setup apart so both show at once, hide-if-empty collapses the module root on an empty daemon
// and only then, and a missing treeman reads "--".
func TestTreemanModuleFollowsBuckets(t *testing.T) {
	cfg := config.Defaults()
	ctx := newTestContext(t, cfg)
	src := &fakeTreeman{status: &treeman.Status{Total: 1, Stable: 1}}
	ctx.Treeman = src
	module, err := createOnHeadlessLoop("treeman", ctx)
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
		status   treeman.Status
		icon     string
		activity config.TreemanActivity
		on       []string
	}{
		{treeman.Status{Total: 2, Stable: 1, Up: 1}, cfg.Treeman.IconPreparing, config.TreemanActivity{Preparing: true}, []string{"preparing"}},
		{treeman.Status{Total: 1, Down: 1}, cfg.Treeman.IconTearingDown, config.TreemanActivity{Ending: config.TreemanEndingTearingDown}, []string{"tearing-down"}},
		{treeman.Status{Total: 2, Up: 1, Down: 1}, cfg.Treeman.IconTearingDown, config.TreemanActivity{Ending: config.TreemanEndingTearingDown, Preparing: true}, []string{"tearing-down", "preparing"}},
		{treeman.Status{Total: 2, Stable: 1, Failed: 1}, cfg.Treeman.IconFailed, config.TreemanActivity{Ending: config.TreemanEndingFailed}, []string{"failed"}},
		{treeman.Status{Total: 3, Up: 1, Down: 1, Failed: 1}, cfg.Treeman.IconFailed, config.TreemanActivity{Ending: config.TreemanEndingFailed, Preparing: true}, []string{"failed", "preparing"}},
		{treeman.Status{Total: 1, Stable: 1}, cfg.Treeman.IconName, config.TreemanActivity{}, nil},
	} {
		src.status = &tc.status
		tm.refresh()
		if tm.icon.Name() != tc.icon {
			t.Errorf("%+v: icon %q, want %q", tc.status, tm.icon.Name(), tc.icon)
		}
		if got := treemanDisplay(cfg.Treeman, &tc.status).activity; got != tc.activity {
			t.Errorf("%+v: activity %+v, want %+v", tc.status, got, tc.activity)
		}
		for _, class := range []string{"preparing", "tearing-down", "failed"} {
			if want := slices.Contains(tc.on, class); widget.HasClass(chrome, class) != want {
				t.Errorf("%+v: .%s on %v, want %v (classes %v)", tc.status, class, !want, want, chrome.Classes())
			}
		}
	}

	src.status = &treeman.Status{}
	tm.refresh()
	if !chrome.Visible() || widget.HasClass(chrome, "failed") {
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
