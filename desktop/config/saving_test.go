package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/stubbedev/lys/lib/atomicfile"
	"github.com/stubbedev/lys/lib/logtest"
	"github.com/stubbedev/lys/lib/waittest"
)

const iconPath = "modules.dashboard.icon-override"

// twoServices are the services of two processes on one directory whose
// runtime.yaml holds saved.
func twoServices(t *testing.T, saved string) (one, other *Service) {
	t.Helper()
	dir := t.TempDir()
	if saved != "" {
		writeFile(t, dir, "runtime.yaml", saved)
	}
	return Load(dir, DiscardDiagnostics), Load(dir, DiscardDiagnostics)
}

func reloadTogether(t *testing.T, services ...*Service) {
	t.Helper()
	for _, s := range services {
		if err := s.reloadRuntime(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSavesOfTwoServicesKeepEachOthersChanges(t *testing.T) {
	const both = "bar:\n  location: right\nmodules:\n  dashboard:\n    icon-override: star\n"
	set := func(path string, value any) func(*Service) error {
		return func(s *Service) error { return s.Override(path, value) }
	}
	changes := func(changes ...Change) func(*Service) error {
		return func(s *Service) error {
			refused, err := s.SaveChanges(changes)
			return errors.Join(append(refused, err)...)
		}
	}
	drop := func(path string) func(*Service) error {
		return func(s *Service) error {
			if cleared, err := s.DropOverride(path); err != nil || !cleared {
				return errors.Join(errors.New("nothing dropped"), err)
			}
			return nil
		}
	}
	for _, tc := range []struct {
		name          string
		saved         string
		first, second func(*Service) error
		want          string
	}{
		{"different keys", "", set("bar.location", "right"), set(iconPath, "star"), both},
		{"different keys of a file both read", "bar:\n  location: left\n", set("bar.location", "right"), set(iconPath, "star"), both},
		{"the same key", "", set(iconPath, "moon"), set(iconPath, "star"), "modules:\n  dashboard:\n    icon-override: star\n"},
		{"one dropped, one set", "bar:\n  location: left\n", drop("bar.location"), set(iconPath, "star"), "modules:\n  dashboard:\n    icon-override: star\n"},
		{"one the other set is dropped", "", set("bar.location", "right"), drop("bar.location"), ""},
		{"all dropped after a change", "bar:\n  location: left\n", set(iconPath, "star"), (*Service).ResetAllRuntime, ""},
		{"a change after all dropped", "bar:\n  location: left\n", (*Service).ResetAllRuntime, set(iconPath, "star"), "modules:\n  dashboard:\n    icon-override: star\n"},
		{"several at once", "", set("bar.location", "right"), changes(Set(iconPath, "star"), Set("bar.layer", "overlay")), "bar:\n  location: right\n  layer: overlay\nmodules:\n  dashboard:\n    icon-override: star\n"},
		{"a value made of the current one", "", set(iconPath, "st"), changes(Change{Path: iconPath, To: func(cur *Config) (any, bool) {
			return cur.Dashboard.IconOverride + "ar", true
		}}), "modules:\n  dashboard:\n    icon-override: star\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			one, other := twoServices(t, tc.saved)
			if err := tc.first(one); err != nil {
				t.Fatal(err)
			}
			if err := tc.second(other); err != nil {
				t.Fatal(err)
			}
			if got, err := other.RuntimeYAML(); err != nil || got != tc.want {
				t.Errorf("the later service holds, before it reloads,\n%s(%v), want\n%s", got, err, tc.want)
			}
			reloadTogether(t, one, other)
			data, err := os.ReadFile(one.RuntimePath())
			if err != nil && (tc.want != "" || !errors.Is(err, fs.ErrNotExist)) {
				t.Fatal(err)
			}
			if string(data) != tc.want {
				t.Errorf("runtime.yaml holds\n%s, want\n%s", data, tc.want)
			}
			for name, s := range map[string]*Service{"first": one, "second": other} {
				if got, _ := s.RuntimeYAML(); got != tc.want {
					t.Errorf("the %s service ends with\n%s, want\n%s", name, got, tc.want)
				}
			}
			if differ, _ := changedLeaves(*one.cur.Load(), revision{layers: *other.cur.Load(), touched: []*table{one.cur.Load().staged, other.cur.Load().staged}}); len(differ) > 0 {
				t.Errorf("the services end with different configs at %v", differ)
			}
		})
	}
}

func TestSavesThatOverlapLoseNothing(t *testing.T) {
	one, other := twoServices(t, "")
	paths := map[*Service][]string{
		one:   {"bar.location", "bar.layer", "osd.enabled", iconPath},
		other: {"modules.clock.format", "bar.exclusive", "dock.enabled", "launcher.terminal"},
	}
	values := map[string]any{
		"bar.location": "right", "bar.layer": "overlay", "osd.enabled": false, iconPath: "star",
		"modules.clock.format": "%H", "bar.exclusive": false, "dock.enabled": true, "launcher.terminal": "foot",
	}
	done := make(chan error)
	for s, own := range paths {
		go func() {
			var errs []error
			for _, path := range own {
				errs = append(errs, s.Override(path, values[path]))
			}
			done <- errors.Join(errs...)
		}()
	}
	for range paths {
		if err := waittest.For(t, done, "a service's saves"); err != nil {
			t.Fatal(err)
		}
	}
	reloadTogether(t, one, other)
	for path, want := range values {
		for _, s := range []*Service{one, other} {
			if got, set := s.RuntimeValue(path); !set || got != want {
				t.Errorf("%s is %v (%v), want %v", path, got, set, want)
			}
		}
	}
}

func TestASavePublishesWhatTheOtherServiceSaved(t *testing.T) {
	one, other := twoServices(t, "")
	var got []Location
	other.Subscribe(other.Config(), func(c *Config) { got = append(got, c.Bar.Location) })
	if err := one.Override("bar.location", "right"); err != nil {
		t.Fatal(err)
	}
	if err := other.SetByPath(iconPath, "star"); err != nil {
		t.Fatal(err)
	}
	if err := other.Save(); err != nil {
		t.Fatal(err)
	}
	if want := []Location{LocationTop, LocationRight}; !slices.Equal(got, want) {
		t.Errorf("subscribers were handed %v, want %v", got, want)
	}
}

func TestOnlyASaveWaitsForAnotherProcessThatSaves(t *testing.T) {
	dir := t.TempDir()
	svc := Load(dir, DiscardDiagnostics)
	unlock, err := atomicfile.Lock(svc.RuntimePath())
	if err != nil {
		t.Fatal(err)
	}
	saved := make(chan error, 1)
	go func() { saved <- svc.Override("bar.location", "right") }()
	writeFile(t, dir, "runtime.yaml", iconYAML)
	for name, work := range map[string]func() error{
		"a change":     func() error { return svc.SetByPath("bar.layer", "overlay") },
		"a reload":     svc.reloadRuntime,
		"a full one":   svc.reloadMain,
		"a reset":      func() error { _, err := svc.ResetByPath("bar.layer"); return err },
		"another load": func() error { Load(dir, DiscardDiagnostics); return nil },
	} {
		done := make(chan error, 1)
		go func() { done <- work() }()
		if err := waittest.For(t, done, name+" while another process saves"); err != nil {
			t.Error(err)
		}
	}
	select {
	case err := <-saved:
		t.Errorf("a save did not wait for the one under way: %v", err)
	default:
	}
	unlock()
	if err := waittest.For(t, saved, "the save, once the other is done"); err != nil {
		t.Fatal(err)
	}
	if got := Load(dir, DiscardDiagnostics).Config(); got.Bar.Location != LocationRight || got.Dashboard.IconOverride != "star" {
		t.Errorf("runtime.yaml holds location %q and icon %q, want both saves", got.Bar.Location, got.Dashboard.IconOverride)
	}
}

const iconYAML = "modules:\n  dashboard:\n    icon-override: star\n"

func TestAnUnreadableRuntimeYAMLIsLoggedAndNotOverwritten(t *testing.T) {
	const broken = "bar: [unclosed\n"
	saves := map[string]func(*Service) error{
		"override":      func(s *Service) error { return s.Override("bar.location", "right") },
		"save":          func(s *Service) error { return errors.Join(s.SetByPath("bar.location", "right"), s.Save()) },
		"save changes":  func(s *Service) error { _, err := s.SaveChanges([]Change{Set("bar.location", "right")}); return err },
		"drop override": func(s *Service) error { _, err := s.DropOverride(iconPath); return err },
	}
	for name, save := range saves {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := writeFile(t, dir, "runtime.yaml", iconYAML)
			svc := Load(dir, DiscardDiagnostics)
			writeFile(t, dir, "runtime.yaml", broken)
			if err := svc.reloadMain(); err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("the reload says %v, want the file named", err)
			}
			if got := svc.Config().Dashboard.IconOverride; got != "star" {
				t.Errorf("the reload dropped the overrides: icon %q", got)
			}
			if err := save(svc); err == nil || !strings.Contains(err.Error(), path) {
				t.Errorf("the save says %v, want the file named", err)
			}
			if data, _ := os.ReadFile(path); string(data) != broken {
				t.Errorf("the save wrote\n%s", data)
			}
			writeFile(t, dir, "runtime.yaml", iconYAML)
			if err := svc.Override("bar.location", "right"); err != nil {
				t.Fatal(err)
			}
			if got := Load(dir, DiscardDiagnostics).Config(); got.Bar.Location != LocationRight || got.Dashboard.IconOverride != "star" {
				t.Errorf("once repaired it holds location %q and icon %q", got.Bar.Location, got.Dashboard.IconOverride)
			}
		})
	}
	t.Run("at the start", func(t *testing.T) {
		dir := t.TempDir()
		path := writeFile(t, dir, "runtime.yaml", broken)
		logged := logtest.Capture(t)
		svc := Load(dir, DiscardDiagnostics)
		if got := logged.String(); !strings.Contains(got, path) {
			t.Errorf("the log says %q, want the file named", got)
		}
		if err := svc.Override("bar.location", "right"); err == nil {
			t.Error("a save over a file never read reports nothing")
		}
		if data, _ := os.ReadFile(path); string(data) != broken {
			t.Errorf("the save wrote\n%s", data)
		}
		if err := svc.ResetAllRuntime(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("dropping every override left the file: %v", err)
		}
	})
}

func TestARefusedChangeLeavesTheOthersOfItsSave(t *testing.T) {
	svc := Load(t.TempDir(), DiscardDiagnostics)
	refused, err := svc.SaveChanges([]Change{Set("bar.location", "right"), Set("bar.layer", "nowhere"), Set(iconPath, "star")})
	if err != nil {
		t.Fatal(err)
	}
	if refused[0] != nil || refused[1] == nil || refused[2] != nil {
		t.Errorf("refused %v, want only the second", refused)
	}
	if data, _ := os.ReadFile(svc.RuntimePath()); string(data) != "bar:\n  location: right\n"+iconYAML {
		t.Errorf("runtime.yaml holds\n%s", data)
	}
}

func TestTheLockOfAnotherSaveReloadsNothing(t *testing.T) {
	dir := t.TempDir()
	svc := Load(dir, DiscardDiagnostics)
	writeFile(t, dir, "config.yaml", "bar:\n  location: left\n")
	writeFile(t, dir, "runtime.yaml", iconYAML)
	before := svc.Config()
	if err := svc.reloadChanges(changes{paths: map[string]bool{atomicfile.LockPath(filepath.Join(dir, "runtime.yaml")): true}}); err != nil {
		t.Fatal(err)
	}
	if svc.Config() != before {
		t.Error("the lock file reloaded the config")
	}
}
