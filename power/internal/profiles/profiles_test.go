package profiles

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/stubbedev/lys/lib/dbustest"
	"github.com/stubbedev/lys/lib/testhome"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/sysfs"
	"github.com/stubbedev/lys/power/profile"
)

func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }

const (
	platformChoices = "low-power balanced performance"
	eppChoices      = "default performance balance_performance balance_power power"
)

type tree struct {
	t   *testing.T
	sys string
}

func newTree(t *testing.T) tree { return tree{t: t, sys: t.TempDir()} }

func (tr tree) write(rel, value string) {
	tr.t.Helper()
	path := filepath.Join(tr.sys, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		tr.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(value+"\n"), 0o644); err != nil {
		tr.t.Fatal(err)
	}
}

func (tr tree) read(rel string) string {
	tr.t.Helper()
	raw, err := os.ReadFile(filepath.Join(tr.sys, rel))
	if err != nil {
		tr.t.Fatal(err)
	}
	return strings.TrimSpace(string(raw))
}

const platform = "firmware/acpi/platform_profile"

func policy(n string) string {
	return "devices/system/cpu/cpufreq/policy" + n + "/energy_performance_preference"
}

func (tr tree) platform(current, choices string) {
	tr.write(platform, current)
	tr.write(platform+"_choices", choices)
}

func (tr tree) policy(n, current, choices string) {
	tr.write(policy(n), current)
	tr.write(filepath.Join(filepath.Dir(policy(n)), "energy_performance_available_preferences"), choices)
}

func (tr tree) knobs() *Knobs {
	tr.t.Helper()
	return tr.knobsWriting(sysfs.Write)
}

func (tr tree) knobsWriting(write func(path, value string) error) *Knobs {
	tr.t.Helper()
	return tr.knobsOver(Files{Read: sysfs.ReadTrim, Write: write})
}

func (tr tree) knobsOver(files Files) *Knobs {
	tr.t.Helper()
	k, err := Find(tr.sys, files)
	if err != nil {
		tr.t.Fatal(err)
	}
	return k
}

func TestEachProfileWritesItsChoices(t *testing.T) {
	t.Parallel()
	for p, want := range map[profile.Profile][2]string{
		profile.PowerSaver:  {"low-power", "power"},
		profile.Balanced:    {"balanced", "balance_performance"},
		profile.Performance: {"performance", "performance"},
	} {
		tr := newTree(t)
		tr.platform("custom", platformChoices)
		tr.policy("0", "default", eppChoices)
		tr.policy("4", "default", eppChoices)
		if _, err := tr.knobs().Apply(p); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		got := [3]string{tr.read(platform), tr.read(policy("0")), tr.read(policy("4"))}
		if got != [3]string{want[0], want[1], want[1]} {
			t.Errorf("%s wrote %q, want platform %q and every policy %q", p, got, want[0], want[1])
		}
	}
}

func TestADriverWithoutTheChoiceGetsTheNearest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		p                        profile.Profile
		platformOffer, eppOffer  string
		wantPlatform, wantPolicy string
	}{
		{profile.PowerSaver, "quiet balanced performance", "default performance balance_power", "quiet", "balance_power"},
		{profile.PowerSaver, "cool balanced performance", "default performance", "cool", "default"},
		{profile.Balanced, "low-power balanced-performance performance", "default performance power", "balanced-performance", "default"},
		{profile.Performance, "low-power balanced balanced-performance", "default balance_performance", "balanced-performance", "balance_performance"},
		{profile.Performance, "low-power balanced", "default", "balanced", "default"},
	} {
		tr := newTree(t)
		tr.platform("custom", tc.platformOffer)
		tr.policy("0", "power", tc.eppOffer)
		if _, err := tr.knobs().Apply(tc.p); err != nil {
			t.Fatalf("%s on %q / %q: %v", tc.p, tc.platformOffer, tc.eppOffer, err)
		}
		if got := [2]string{tr.read(platform), tr.read(policy("0"))}; got != [2]string{tc.wantPlatform, tc.wantPolicy} {
			t.Errorf("%s on %q / %q wrote %q, want %q and %q", tc.p, tc.platformOffer, tc.eppOffer, got, tc.wantPlatform, tc.wantPolicy)
		}
	}
}

func TestADriverWithNoUsableChoiceIsTheDefinedError(t *testing.T) {
	t.Parallel()
	tr := newTree(t)
	tr.platform("custom", "custom")
	tr.policy("0", "default", eppChoices)
	_, err := tr.knobs().Apply(profile.PowerSaver)
	if !errors.Is(err, ErrNoChoice) {
		t.Fatalf("Apply = %v, want %v", err, ErrNoChoice)
	}
	if got := tr.read(policy("0")); got != "power" {
		t.Errorf("the policy beside the platform without a choice reads %q, want power: one knob does not stop the others", got)
	}
}

func TestAWriteFailureIsReported(t *testing.T) {
	tr := newTree(t)
	tr.platform("balanced", platformChoices)
	tr.policy("0", "default", eppChoices)
	busy := syscall.EBUSY
	_, err := tr.knobsWriting(func(path, value string) error {
		if strings.HasSuffix(path, "energy_performance_preference") {
			return busy
		}
		return sysfs.Write(path, value)
	}).Apply(profile.PowerSaver)
	if !errors.Is(err, busy) || !strings.Contains(err.Error(), policy("0")) {
		t.Errorf("Apply = %v, want %v naming %s", err, busy, policy("0"))
	}
	if got := tr.read(platform); got != "low-power" {
		t.Errorf("the platform profile reads %q beside the failed policy, want low-power", got)
	}
}

func TestAKnobAlreadyThereIsNotWritten(t *testing.T) {
	tr := newTree(t)
	tr.platform("low-power", platformChoices)
	tr.policy("0", "power", eppChoices)
	refuse := func(path, _ string) error { return errors.New("wrote " + path) }
	if written, err := tr.knobsWriting(refuse).Apply(profile.PowerSaver); err != nil || len(written) != 0 {
		t.Errorf("Apply = %v, %v; want nothing written", written, err)
	}
}

type recorder struct {
	paths []string
	then  func(path string)
}

func (r *recorder) write(path, value string) error {
	r.paths = append(r.paths, path)
	if err := sysfs.Write(path, value); err != nil {
		return err
	}
	r.then(path)
	return nil
}

func TestThePlatformProfileIsWrittenBeforeTheEnergyPreferences(t *testing.T) {
	tr := newTree(t)
	tr.platform("balanced", platformChoices)
	tr.policy("0", "default", eppChoices)
	tr.policy("4", "default", eppChoices)
	writes := &recorder{then: func(string) {}}
	written, err := tr.knobsWriting(writes.write).Apply(profile.Performance)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(tr.sys, platform), filepath.Join(tr.sys, policy("0")), filepath.Join(tr.sys, policy("4"))}
	if !slices.Equal(writes.paths, want) || !slices.Equal(written, want) {
		t.Errorf("wrote %v, reported %v; want %v in that order", writes.paths, written, want)
	}
}

func TestAKnobTheKernelDoesNotKeepIsTheDefinedError(t *testing.T) {
	tr := newTree(t)
	tr.platform("balanced", platformChoices)
	tr.policy("0", "default", eppChoices)
	moves := &recorder{then: func(path string) {
		if path == filepath.Join(tr.sys, policy("0")) {
			tr.write(policy("0"), "balance_performance")
		}
	}}
	written, err := tr.knobsWriting(moves.write).Apply(profile.Performance)
	if !errors.Is(err, ErrNotKept) || !strings.Contains(err.Error(), policy("0")) || !strings.Contains(err.Error(), "balance_performance") {
		t.Fatalf("Apply = %v, want %v naming %s and what it reads", err, ErrNotKept, policy("0"))
	}
	if len(written) != 2 {
		t.Errorf("reported %v written, want the platform profile and the policy", written)
	}
	if got := tr.read(platform); got != "performance" {
		t.Errorf("the platform profile reads %q beside the policy that moved, want performance", got)
	}
}

func TestAKnobMovedSinceIsWrittenBackAndAStableOneIsLeftAlone(t *testing.T) {
	tr := newTree(t)
	tr.platform("balanced", platformChoices)
	tr.policy("0", "default", eppChoices)
	tr.policy("4", "default", eppChoices)
	writes := &recorder{then: func(string) {}}
	k := tr.knobsWriting(writes.write)
	if _, err := k.Apply(profile.Performance); err != nil {
		t.Fatal(err)
	}
	writes.paths = nil
	if written, err := k.Apply(profile.Performance); err != nil || len(written) != 0 || len(writes.paths) != 0 {
		t.Fatalf("a second apply over knobs that stayed reported %v, %v and wrote %v; want nothing", written, err, writes.paths)
	}
	tr.write(policy("4"), "balance_performance")
	written, err := k.Apply(profile.Performance)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{filepath.Join(tr.sys, policy("4"))}; !slices.Equal(written, want) || !slices.Equal(writes.paths, want) {
		t.Errorf("after policy4 moved, wrote %v and reported %v; want %v alone", writes.paths, written, want)
	}
	if got := tr.read(policy("4")); got != "performance" {
		t.Errorf("policy4 reads %q, want performance back", got)
	}
}

func TestAMachineWithoutKnobsIsTheDefinedError(t *testing.T) {
	t.Parallel()
	tr := newTree(t)
	files := Files{Read: sysfs.ReadTrim, Write: sysfs.Write}
	if _, err := Find(tr.sys, files); !errors.Is(err, ErrNoKnob) {
		t.Errorf("Find without a platform profile or a cpufreq policy = %v, want %v", err, ErrNoKnob)
	}
	tr.write("devices/system/cpu/cpufreq/policy0/scaling_governor", "schedutil")
	if _, err := Find(tr.sys, files); !errors.Is(err, ErrNoKnob) {
		t.Errorf("Find with a policy that has no preference = %v, want %v", err, ErrNoKnob)
	}
	tr.policy("0", "default", eppChoices)
	if _, err := Find(tr.sys, files); err != nil {
		t.Errorf("Find with a preference alone = %v", err)
	}
}

// reader counts the reads of each file, and fails those of the paths in
// fail.
type reader struct {
	tr    tree
	reads map[string]int
	fail  map[string]error
}

func (r *reader) read(path string) (string, error) {
	rel, err := filepath.Rel(r.tr.sys, path)
	if err != nil {
		return "", err
	}
	r.reads[rel]++
	if err := r.fail[rel]; err != nil {
		return "", err
	}
	return sysfs.ReadTrim(path)
}

func (tr tree) counting() (*reader, *Knobs) {
	tr.t.Helper()
	r := &reader{tr: tr, reads: map[string]int{}, fail: map[string]error{}}
	return r, tr.knobsOver(Files{Read: r.read, Write: sysfs.Write})
}

func (r *reader) apply(k *Knobs, p profile.Profile) (map[string]int, []string, error) {
	clear(r.reads)
	written, err := k.Apply(p)
	for i, path := range written {
		rel, relErr := filepath.Rel(r.tr.sys, path)
		if relErr != nil {
			return nil, nil, relErr
		}
		written[i] = rel
	}
	return r.reads, written, err
}

func choicesOf(n string) string {
	return filepath.Join(filepath.Dir(policy(n)), "energy_performance_available_preferences")
}

func TestASettledKnobIsReadOnceAndItsChoicesNotAgain(t *testing.T) {
	tr := newTree(t)
	tr.platform("balanced", platformChoices)
	tr.policy("0", "default", eppChoices)
	r, k := tr.counting()
	if reads, _, err := r.apply(k, profile.Performance); err != nil || reads[choicesOf("0")] != 1 || reads[platform+"_choices"] != 1 {
		t.Fatalf("the first apply read %v, %v; want each list of choices once", reads, err)
	}
	if reads, written, err := r.apply(k, profile.Performance); err != nil || len(written) != 0 || !maps.Equal(reads, map[string]int{platform: 1, policy("0"): 1}) {
		t.Errorf("settled knobs read %v, wrote %v, %v; want each knob read once and nothing else", reads, written, err)
	}
}

func TestADriverWithOtherChoicesIsNoticedWhenTheKnobMoves(t *testing.T) {
	for _, tc := range []struct{ name, before, after, want string }{
		{"a choice that is gone is not written", "default performance power", "default performance balance_power", "balance_power"},
		{"a nearer choice is taken", "default performance balance_power", eppChoices, "power"},
	} {
		tr := newTree(t)
		tr.policy("0", "default", tc.before)
		r, k := tr.counting()
		if _, _, err := r.apply(k, profile.PowerSaver); err != nil {
			t.Fatal(err)
		}
		tr.policy("0", "default", tc.after)
		if _, written, err := r.apply(k, profile.PowerSaver); err != nil || !slices.Equal(written, []string{policy("0")}) || tr.read(policy("0")) != tc.want {
			t.Errorf("%s: wrote %v, %v and left %q; want %q", tc.name, written, err, tr.read(policy("0")), tc.want)
		}
		if reads, _, err := r.apply(k, profile.PowerSaver); err != nil || reads[policy("0")] != 1 || reads[choicesOf("0")] != 0 {
			t.Errorf("%s: settled again, it read %v, %v; want the knob without its choices", tc.name, reads, err)
		}
	}
}

func TestPoliciesComeAndGoWithTheirCPUsAndTheirDriver(t *testing.T) {
	tr := newTree(t)
	tr.policy("0", "default", eppChoices)
	tr.policy("4", "default", eppChoices)
	r, k := tr.counting()
	step := func(name string, want ...string) {
		t.Helper()
		if _, written, err := r.apply(k, profile.Performance); err != nil || !slices.Equal(written, want) {
			t.Errorf("%s: wrote %v, %v; want %v", name, written, err, want)
		}
	}
	step("two policies", policy("0"), policy("4"))
	r.fail[policy("4")] = &fs.PathError{Op: "read", Path: policy("4"), Err: syscall.EBUSY}
	step("the CPUs of policy4 offline")
	delete(r.fail, policy("4"))
	tr.policy("4", "default", "default balance_performance")
	step("policy4 online again with other choices", policy("4"))
	if got := tr.read(policy("4")); got != "balance_performance" {
		t.Errorf("policy4 reads %q, want the nearest its driver offers now", got)
	}
	if err := os.RemoveAll(filepath.Join(tr.sys, filepath.Dir(policy("4")))); err != nil {
		t.Fatal(err)
	}
	step("policy4 removed")
	tr.policy("8", "default", eppChoices)
	step("policy8 added", policy("8"))
	for _, n := range []string{"0", "8"} {
		if err := os.Remove(filepath.Join(tr.sys, policy(n))); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := k.Apply(profile.Performance); !errors.Is(err, ErrNoKnob) {
		t.Errorf("Apply under a driver without preferences = %v, want %v", err, ErrNoKnob)
	}
	tr.policy("0", "default", eppChoices)
	step("the first driver again", policy("0"))
}

func TestAKnobThatCannotBeReadIsReportedBesideTheOthers(t *testing.T) {
	tr := newTree(t)
	tr.platform("balanced", platformChoices)
	tr.policy("0", "default", eppChoices)
	r, k := tr.counting()
	r.fail[platform] = syscall.EIO
	if _, written, err := r.apply(k, profile.Performance); !errors.Is(err, syscall.EIO) || !slices.Equal(written, []string{policy("0")}) {
		t.Errorf("Apply = %v, %v; want %v and the policy written", written, err, syscall.EIO)
	}
}

func TestPick(t *testing.T) {
	t.Parallel()
	if got := Pick(supply.Plugged); got != profile.Performance {
		t.Errorf("Pick(AC) = %q", got)
	}
	if got := Pick(supply.Unplugged); got != profile.PowerSaver {
		t.Errorf("Pick(battery) = %q", got)
	}
}

func TestARivalDaemonIsTheDefinedError(t *testing.T) {
	bus := dbustest.Start(t)
	conn := bus.Conn(t)
	if err := Rival(t.Context(), conn); err != nil {
		t.Fatalf("Rival without a rival = %v", err)
	}
	for _, name := range rivals {
		owner := bus.Conn(t)
		if reply, err := owner.RequestName(name, dbus.NameFlagDoNotQueue); err != nil || reply != dbus.RequestNameReplyPrimaryOwner {
			t.Fatalf("own %s: %v %v", name, reply, err)
		}
		if err := Rival(t.Context(), conn); !errors.Is(err, ErrRival) || !strings.Contains(err.Error(), name) {
			t.Errorf("Rival with %s = %v, want %v", name, err, ErrRival)
		}
		if _, err := owner.ReleaseName(name); err != nil {
			t.Fatal(err)
		}
	}
}
