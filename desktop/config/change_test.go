package config

import (
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/stubbedev/lys/lib/waittest"
)

const lateFor = "a change that was held back"

// heldSink is a sink that holds whoever reports the first diagnostic until
// release.
type heldSink struct {
	once              sync.Once
	reported, release chan struct{}
}

func newHeldSink() *heldSink {
	return &heldSink{reported: make(chan struct{}), release: make(chan struct{})}
}

func (h *heldSink) sink(Diagnostic) {
	h.once.Do(func() {
		close(h.reported)
		<-h.release
	})
}

// whileHeld runs held up to its first diagnostic, then meanwhile, and then
// the rest of held.
func (h *heldSink) whileHeld(t *testing.T, held, meanwhile func() error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- held() }()
	waittest.For(t, h.reported, "a diagnostic of the change to hold back")
	if err := meanwhile(); err != nil {
		t.Fatal(err)
	}
	close(h.release)
	if err := waittest.For(t, done, lateFor); err != nil {
		t.Fatal(err)
	}
}

// reportingValue sets modules.dashboard.icon-override and has a removed key
// reported.
func reportingValue(icon string) map[string]any {
	return map[string]any{"icon-override": icon, "dropdown-reboot-command": "reboot-now"}
}

func TestOfTwoOverlappingChangesBothAreInTheConfigAndInRuntimeYAML(t *testing.T) {
	for name, meanwhile := range map[string]struct {
		change func(*Service) error
		want   Location
	}{
		"set":   {func(s *Service) error { return s.Override("bar.location", "right") }, LocationRight},
		"reset": {func(s *Service) error { _, err := s.DropOverride("bar.location"); return err }, LocationTop},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "runtime.yaml", "bar:\n  location: left\n")
			held := newHeldSink()
			svc := Load(dir, held.sink)
			held.whileHeld(t,
				func() error { return svc.Override("modules.dashboard", reportingValue("star")) },
				func() error { return meanwhile.change(svc) })
			for where, cfg := range map[string]*Config{"memory": svc.Config(), "runtime.yaml": Load(dir, DiscardDiagnostics).Config()} {
				if got := cfg.Bar.Location; got != meanwhile.want {
					t.Errorf("in %s the change made meanwhile is lost: location %q, want %q", where, got, meanwhile.want)
				}
				if got := cfg.Dashboard.IconOverride; got != "star" {
					t.Errorf("in %s the change held back is lost: icon %q", where, got)
				}
			}
		})
	}
}

func TestAReloadKeepsAChangeMadeWhileItReads(t *testing.T) {
	dir := t.TempDir()
	held := newHeldSink()
	svc := Load(dir, held.sink)
	writeFile(t, dir, "config.yaml", "bar:\n  layer: overlay\n  no-such-key: 1\n")
	held.whileHeld(t, svc.reloadMain, func() error { return svc.SetByPath("bar.location", "right") })
	if got := svc.Config().Bar.Location; got != LocationRight {
		t.Errorf("the reload undid the change: location %q", got)
	}
	if got, _ := svc.ConfigValue("bar.layer"); got != "overlay" {
		t.Errorf("the change undid the reload: layer %v", got)
	}
}

func TestAReloadKeepsWhatIsNotSavedAndTakesTheRestFromTheFile(t *testing.T) {
	const saved = "bar:\n  layer: overlay\n  location: left\n"
	reloads := map[string]func(*Service) error{"runtime": (*Service).reloadRuntime, "main": (*Service).reloadMain}
	for _, tc := range []struct {
		name   string
		change func(*Service) error
		want   Location
	}{
		{"nothing changed", func(*Service) error { return nil }, LocationLeft},
		{"set", func(s *Service) error { return s.SetByPath("bar.location", "right") }, LocationRight},
		{"dropped", func(s *Service) error { _, err := s.ResetByPath("bar.location"); return err }, LocationBottom},
		{"set and saved", func(s *Service) error { return s.Override("bar.location", "right") }, LocationLeft},
		{"all dropped", (*Service).ResetAllRuntime, LocationLeft},
	} {
		for name, reload := range reloads {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				dir := t.TempDir()
				writeFile(t, dir, "config.yaml", "bar:\n  location: bottom\n")
				writeFile(t, dir, "runtime.yaml", saved)
				svc := Load(dir, DiscardDiagnostics)
				if err := tc.change(svc); err != nil {
					t.Fatal(err)
				}
				writeFile(t, dir, "runtime.yaml", saved)
				if err := reload(svc); err != nil {
					t.Fatal(err)
				}
				if got := svc.Config().Bar.Location; got != tc.want {
					t.Errorf("location %q, want %q", got, tc.want)
				}
				if got, _ := svc.RuntimeValue("bar.layer"); got != "overlay" {
					t.Errorf("layer %v, want the one in the file", got)
				}
				current := build(svc.cur.Load().tree, toPlain(svc.cur.Load().staged), nil, DiscardDiagnostics)
				got, _ := svc.RuntimeYAML()
				if want, _ := yamlDocument(current.staged); got != want {
					t.Errorf("the overrides are\n%s\na rebuild gives\n%s", got, want)
				}
			})
		}
	}
}

func TestAResetWhoseFileStaysIsKeptByAReload(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root removes from a read-only directory")
	}
	dir := t.TempDir()
	writeFile(t, dir, "runtime.yaml", "bar:\n  location: left\n")
	svc := Load(dir, DiscardDiagnostics)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := svc.ResetAllRuntime(); err == nil {
		t.Fatal("no error for a runtime.yaml that could not be removed")
	}
	if err := svc.reloadRuntime(); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Bar.Location; got != LocationTop {
		t.Errorf("a reload brought back what was reset: location %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "runtime.yaml")); err != nil {
		t.Fatal(err)
	}
}

func TestAnUpdateIsMadeOfTheConfigThatIsCurrent(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	other := make(chan error, 1)
	if err := svc.Update(Change{Path: "modules.dashboard.icon-override", To: func(cur *Config) (any, bool) {
		started := make(chan struct{})
		go func() {
			close(started)
			other <- svc.SetByPath("modules.dashboard.icon-override", "other")
		}()
		<-started
		return cur.Dashboard.IconOverride + "-changed", true
	}}); err != nil {
		t.Fatal(err)
	}
	if err := waittest.For(t, other, lateFor); err != nil {
		t.Fatal(err)
	}
	if got := svc.Config().Dashboard.IconOverride; got != "other" {
		t.Errorf("icon %q, want the one set after the update", got)
	}
	before := svc.Config()
	if err := svc.Update(Change{Path: "modules.dashboard.icon-override", To: func(*Config) (any, bool) { return "ignored", false }}); err != nil {
		t.Fatal(err)
	}
	if svc.Config() != before {
		t.Error("an update that sets nothing published a config")
	}
}

func TestSubscribersAreHandedOneConfigAtATimeInTheOrderOfPublishing(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	var mu sync.Mutex
	var got []Location
	entered, release := make(chan struct{}), make(chan struct{})
	svc.Subscribe(svc.Config(), func(c *Config) {
		if c.Bar.Location == LocationLeft {
			close(entered)
			<-release
		}
		mu.Lock()
		defer mu.Unlock()
		got = append(got, c.Bar.Location)
	})
	first := make(chan error, 1)
	go func() { first <- svc.SetByPath("bar.location", "left") }()
	waittest.For(t, entered, "the subscriber")
	if err := svc.SetByPath("bar.location", "right"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(got) != 0 {
		t.Errorf("handed %v while it was still busy with the config before", got)
	}
	mu.Unlock()
	close(release)
	if err := waittest.For(t, first, lateFor); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if want := []Location{LocationLeft, LocationRight}; !slices.Equal(got, want) {
		t.Errorf("handed %v, want %v", got, want)
	}
}

func TestASubscriberMayChangeTheConfig(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	svc.Subscribe(svc.Config(), func(c *Config) {
		if c.Bar.Location == LocationLeft {
			if err := svc.SetByPath("bar.location", "right"); err != nil {
				t.Error(err)
			}
		}
	})
	var got []Location
	svc.Subscribe(svc.Config(), func(c *Config) { got = append(got, c.Bar.Location) })
	if err := svc.SetByPath("bar.location", "left"); err != nil {
		t.Fatal(err)
	}
	if want := []Location{LocationLeft, LocationRight}; !slices.Equal(got, want) {
		t.Errorf("the other subscriber was handed %v, want %v", got, want)
	}
}

func TestSubscribingHandsOverTheConfigToStartFromUnlessItIsSeen(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	old := svc.Config()
	if err := svc.SetByPath("bar.location", "left"); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		seen *Config
		want []*Config
	}{
		"none seen":     {nil, []*Config{svc.Config()}},
		"an older seen": {old, []*Config{svc.Config()}},
		"current seen":  {svc.Config(), nil},
	} {
		var got []*Config
		cancel := svc.Subscribe(tc.seen, func(c *Config) { got = append(got, c) })
		cancel()
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: handed %d configs, want %d, the current one", name, len(got), len(tc.want))
		}
	}
}

func TestSubscribingAndCancellingDuringADelivery(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	var joined, cancelled []Location
	var cancel func()
	svc.Subscribe(svc.Config(), func(c *Config) {
		if c.Bar.Location != LocationLeft {
			return
		}
		if err := svc.SetByPath("bar.location", "right"); err != nil {
			t.Error(err)
		}
		svc.Subscribe(nil, func(c *Config) { joined = append(joined, c.Bar.Location) })
		cancel()
	})
	cancel = svc.Subscribe(svc.Config(), func(c *Config) { cancelled = append(cancelled, c.Bar.Location) })
	for _, to := range []string{"left", "bottom"} {
		if err := svc.SetByPath("bar.location", to); err != nil {
			t.Fatal(err)
		}
	}
	if want := []Location{LocationRight, LocationBottom}; !slices.Equal(joined, want) {
		t.Errorf("one that joined was handed %v, want the current config and then the next: %v", joined, want)
	}
	if len(cancelled) != 0 {
		t.Errorf("a cancelled one was handed %v", cancelled)
	}
}

func TestAChangeTouchesTheSettingWhatIsUnderItAndWhatItIsUnder(t *testing.T) {
	for _, c := range []struct {
		changed, path string
		want          bool
	}{
		{"bar.scale", "bar.scale", true},
		{"bar.scale", "bar", true},
		{"bar", "bar.scale", true},
		{"bar.scale", "", true},
		{"", "bar.scale", true},
		{"bar.scale", "bar.location", false},
		{"bar.scale", "ba", false},
		{"bar.scale", "bar.scale-too", false},
		{"bar.scale-too", "bar.scale", false},
	} {
		if got := ChangesOf(c.changed).Touch(c.path); got != c.want {
			t.Errorf("a change of %q touches %q: %v, want %v", c.changed, c.path, got, c.want)
		}
	}
	if (Changes{}).Touch("") {
		t.Error("no change touches the config")
	}
}

func TestEachReaderFollowsTheJournalAtItsOwnPace(t *testing.T) {
	var j Journal
	early := j.Cursor()
	j.Add(ChangesOf("a"))
	late := j.Cursor()
	j.Add(ChangesOf())
	j.Add(ChangesOf("b", "c"))
	if got := early.Next().paths; !slices.Equal(got, []string{"a", "b", "c"}) {
		t.Errorf("the reader from the start reads %q", got)
	}
	if got := late.Next().paths; !slices.Equal(got, []string{"b", "c"}) {
		t.Errorf("the reader after the first change reads %q", got)
	}
	if early.Next().Any() || late.Next().Any() {
		t.Error("a change is read twice")
	}
}

func TestAPublishSaysWhichSettingsItChanged(t *testing.T) {
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "config.yaml")
	writeMain := func(text string) {
		t.Helper()
		if err := os.WriteFile(mainPath, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeMain("bar:\n  scale: 1.5\n")
	s := Load(dir, DiscardDiagnostics)
	defer s.Close()
	at := s.Changes()
	set := func(path string, v any) func() error { return func() error { return s.SetByPath(path, v) } }
	for _, step := range []struct {
		name string
		do   func() error
		want []string
	}{
		{"a set", set("bar.scale", 2.0), []string{"bar.scale"}},
		{"the same set again", set("bar.scale", 2.0), nil},
		{"a refused set", func() error {
			if s.SetByPath("bar.scale", "wide") == nil {
				t.Error("a scale of words is taken")
			}
			return nil
		}, nil},
		{"a set of a value struct's field", set("animations.osd", map[string]any{"enter": "fade"}), []string{"animations.osd"}},
		{"a reset", func() error { _, err := s.ResetByPath("bar.scale"); return err }, []string{"bar.scale"}},
		{"an edit of the file", func() error {
			writeMain("bar:\n  scale: 1.75\n  location: bottom\n")
			return s.reloadMain()
		}, []string{"bar.location", "bar.scale"}},
		{"the same file again", s.reloadMain, nil},
		{"an override of what the file says", set("bar.scale", 1.75), []string{"bar.scale"}},
		{"a reset of everything", s.ResetAllRuntime, []string{"animations.osd", "bar.scale"}},
	} {
		if err := step.do(); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		got := slices.Compact(slices.Sorted(slices.Values(at.Next().paths)))
		if !slices.Equal(got, step.want) {
			t.Errorf("%s changed %q, want %q", step.name, got, step.want)
		}
	}
}
