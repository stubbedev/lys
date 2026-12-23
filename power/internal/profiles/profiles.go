// Package profiles applies a power profile to the knobs the kernel
// offers: the ACPI platform profile and every cpufreq policy's energy
// performance preference, each set to the choice its driver lists that
// is nearest the profile, and decides which profile belongs on which
// power source.
package profiles

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/profile"
)

// ErrNoChoice is a knob whose driver lists none of the choices a profile
// can use.
var ErrNoChoice = errors.New("profiles: the driver offers no choice for the profile")

// ErrNoKnob is a machine without any knob, where no profile changes
// anything.
var ErrNoKnob = errors.New("profiles: neither a platform profile nor a cpufreq energy preference")

var ErrNotKept = errors.New("profiles: the knob did not keep the choice written")

// nearest lists, per profile and knob, the choices nearest the profile
// first. The platform profile's are the kernel's platform_profile names;
// the preferences are the cpufreq drivers' energy_performance_preference
// names.
var (
	platformNearest = map[profile.Profile][]string{
		profile.PowerSaver:  {"low-power", "quiet", "cool", "balanced"},
		profile.Balanced:    {"balanced", "balanced-performance", "quiet", "low-power"},
		profile.Performance: {"performance", "balanced-performance", "balanced"},
	}
	preferenceNearest = map[profile.Profile][]string{
		profile.PowerSaver:  {"power", "balance_power", "default"},
		profile.Balanced:    {"balance_performance", "default", "balance_power"},
		profile.Performance: {"performance", "balance_performance", "default"},
	}
)

// Files reads an attribute without surrounding white space and stores a
// value in an existing one, as sysfs.ReadTrim and sysfs.Write do.
type Files struct {
	Read  func(path string) (string, error)
	Write func(path, value string) error
}

// knob is one sysfs attribute a profile sets, with the file listing the
// choices its driver takes and those it was last read to list.
type knob struct {
	path, choices string
	nearest       map[profile.Profile][]string
	offered       []string
}

// Knobs are the profile knobs under a sysfs root: the platform profile, and
// the preference of each cpufreq policy there is as they are applied. It is
// not safe for concurrent use.
type Knobs struct {
	files    Files
	platform *knob
	cpufreq  string
	policies map[string]*knob
}

const policyPrefix = "policy"

// Find is the knobs under sys, the sysfs root, ErrNoKnob where there are
// none.
func Find(sys string, files Files) (*Knobs, error) {
	platform := filepath.Join(sys, "firmware", "acpi", "platform_profile")
	k := &Knobs{
		files:    files,
		platform: &knob{path: platform, choices: platform + "_choices", nearest: platformNearest},
		cpufreq:  filepath.Join(sys, "devices", "system", "cpu", "cpufreq"),
		policies: map[string]*knob{},
	}
	candidates, err := k.candidates()
	if err != nil {
		return nil, err
	}
	for _, kn := range candidates {
		if _, err := files.Read(kn.path); !absent(err) {
			return k, nil
		}
	}
	return nil, ErrNoKnob
}

// candidates is where a knob may be, the platform profile first. The
// policies are listed each time: they come and go with the CPUs and the
// driver.
func (k *Knobs) candidates() ([]*knob, error) {
	entries, err := os.ReadDir(k.cpufreq)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("profiles: list the cpufreq policies: %w", err)
	}
	candidates := make([]*knob, 0, 1+len(entries))
	candidates = append(candidates, k.platform)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), policyPrefix) {
			continue
		}
		kn, ok := k.policies[e.Name()]
		if !ok {
			dir := filepath.Join(k.cpufreq, e.Name())
			kn = &knob{path: filepath.Join(dir, "energy_performance_preference"), choices: filepath.Join(dir, "energy_performance_available_preferences"), nearest: preferenceNearest}
			k.policies[e.Name()] = kn
		}
		candidates = append(candidates, kn)
	}
	return candidates, nil
}

// absent tells the error of a knob there is not, or not now: no such
// attribute, one removed while it was read, and the EBUSY cpufreq answers
// for a policy whose CPUs are all offline.
func absent(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, unix.ENODEV) || errors.Is(err, unix.EBUSY)
}

// Apply sets every knob to its choice nearest p, writing only those not
// already there, and returns the knobs it wrote. The platform profile is
// written before the energy preferences, since firmware may move those
// along with it. Every knob written is read back. A knob that fails does
// not stop the others; every failure is in the error, which is ErrNoKnob
// when every knob is gone.
func (k *Knobs) Apply(p profile.Profile) ([]string, error) {
	candidates, err := k.candidates()
	if err != nil {
		return nil, err
	}
	var written []string
	var errs []error
	found := false
	for _, kn := range candidates {
		current, err := k.files.Read(kn.path)
		if absent(err) {
			kn.offered = nil
			continue
		}
		found = true
		wrote := false
		if err != nil {
			err = fmt.Errorf("profiles: %w", err)
		} else {
			wrote, err = kn.apply(p, current, k.files)
		}
		if wrote {
			written = append(written, kn.path)
		}
		errs = append(errs, err)
	}
	if !found {
		return nil, ErrNoKnob
	}
	return written, errors.Join(errs...)
}

// apply moves the knob from current to its choice nearest p. A knob at the
// nearest of the choices last read is settled. Any other has them read
// again: what moved it may be a driver with other choices.
func (kn *knob) apply(p profile.Profile, current string, files Files) (wrote bool, err error) {
	if want, ok := choose(kn.nearest[p], kn.offered); ok && current == want {
		return false, nil
	}
	choices, err := files.Read(kn.choices)
	if err != nil {
		return false, fmt.Errorf("profiles: %w", err)
	}
	kn.offered = strings.Fields(choices)
	want, ok := choose(kn.nearest[p], kn.offered)
	if !ok {
		return false, fmt.Errorf("%w: %s offers %v, none of %v for %s", ErrNoChoice, kn.path, kn.offered, kn.nearest[p], p)
	}
	if current == want {
		return false, nil
	}
	if err := files.Write(kn.path, want); err != nil {
		return false, fmt.Errorf("profiles: write %s to %s for %s: %w", want, kn.path, p, err)
	}
	kept, err := files.Read(kn.path)
	if err != nil {
		return true, fmt.Errorf("profiles: %w", err)
	}
	if kept != want {
		return true, fmt.Errorf("%w: wrote %s to %s for %s, it reads %q", ErrNotKept, want, kn.path, p, kept)
	}
	return true, nil
}

// choose is the first of nearest the driver offers.
func choose(nearest, offered []string) (string, bool) {
	for _, c := range nearest {
		if slices.Contains(offered, c) {
			return c, true
		}
	}
	return "", false
}

// rivals are the bus names of the daemons that set the same knobs:
// power-profiles-daemon under its current and its legacy name, which
// tuned-ppd claims too.
var rivals = [...]string{"org.freedesktop.UPower.PowerProfiles", "net.hadess.PowerProfiles"}

// ErrRival is another daemon setting the power profile.
var ErrRival = errors.New("profiles: power-profiles-daemon or tuned-ppd runs, and would fight lys-power over the power profile; stop and disable it")

// Rival fails with ErrRival while a daemon owns one of the rivals'
// names on conn.
func Rival(ctx context.Context, conn *dbus.Conn) error {
	for _, name := range rivals {
		var owned bool
		if err := conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.NameHasOwner", 0, name).Store(&owned); err != nil {
			return fmt.Errorf("profiles: ask whether %s runs: %w", name, err)
		}
		if owned {
			return fmt.Errorf("%w: %s is on the system bus", ErrRival, name)
		}
	}
	return nil
}

// Pick is the profile for mains: full performance plugged in,
// power-saver on battery.
func Pick(mains supply.Mains) profile.Profile {
	if mains == supply.Plugged {
		return profile.Performance
	}
	return profile.PowerSaver
}
