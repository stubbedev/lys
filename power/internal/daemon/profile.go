package daemon

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"strings"
	"sync"

	"github.com/stubbedev/lys/lib/busauth"
	"github.com/stubbedev/lys/lib/polkit"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/power/internal/config"
	"github.com/stubbedev/lys/power/internal/profiles"
	"github.com/stubbedev/lys/power/internal/statefile"
	"github.com/stubbedev/lys/power/internal/supply"
	"github.com/stubbedev/lys/power/internal/sysfs"
	"github.com/stubbedev/lys/power/profile"
)

// ProfileAction is the polkit action that switches the power profile.
const ProfileAction polkit.Action = "dev.stubbe.lys.power.profile"

// ProfileSetter switches the power profile and keeps the knobs at it. A
// nil one means the machine has no profile knobs, and profile handling is
// skipped.
type ProfileSetter interface {
	Set(p profile.Profile) error
	Reapply() ([]string, error)
}

// PowerProfile is the active power profile: applied to the knobs, kept
// in the state directory for the next start, and published on the bus
// once exported.
type PowerProfile struct {
	knobs *profiles.Knobs
	path  string

	mu        sync.Mutex
	active    profile.Profile
	server    *profile.Server
	authorize busauth.Authorizer
}

// LoadProfile is the profile last set, or the one for the power source
// when none was, over the knobs under cfg's sysfs; nil when there are
// none.
func LoadProfile(cfg config.Config, mains supply.Mains) (*PowerProfile, error) {
	knobs, err := profiles.Find(cfg.SysDir, profiles.Files{Read: sysfs.ReadTrim, Write: sysfs.Write})
	if errors.Is(err, profiles.ErrNoKnob) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	active, err := readProfile(cfg.ProfilePath())
	if err != nil {
		return nil, err
	}
	if active == "" {
		active = profiles.Pick(mains)
	}
	return &PowerProfile{knobs: knobs, path: cfg.ProfilePath(), active: active}, nil
}

func readProfile(path string) (profile.Profile, error) {
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading the power profile: %w", err)
	}
	p, err := profile.Parse(strings.TrimSpace(string(raw)))
	if err != nil {
		return "", fmt.Errorf("reading the power profile in %s: %w", path, err)
	}
	return p, nil
}

// OpenProfile loads the profile for mains and sets the knobs to it; a
// machine without knobs has none. Another daemon setting the profile on conn,
// when there is a bus, is ErrRival.
func OpenProfile(ctx context.Context, cfg config.Config, log *slog.Logger, conn *dbus.Conn, mains supply.Mains) (*PowerProfile, error) {
	if conn != nil {
		if err := profiles.Rival(ctx, conn); err != nil {
			return nil, err
		}
	}
	pp, err := LoadProfile(cfg, mains)
	if err != nil || pp == nil {
		if pp == nil && err == nil {
			log.Info("no power profile to set: neither a platform profile nor a cpufreq energy preference")
		}
		return nil, err
	}
	if _, err := pp.Reapply(); err != nil {
		log.Error("setting the power profile at start", "err", err)
	}
	return pp, nil
}

// startProfile has the policy keep the profile of OpenProfile, when there
// is one, and exports it when there is a bus.
func (e *evaluator) startProfile(ctx context.Context, mains supply.Mains) (*PowerProfile, error) {
	pp, err := OpenProfile(ctx, e.policy.Cfg, e.policy.Log, e.conn, mains)
	if err != nil || pp == nil {
		return nil, err
	}
	if e.conn != nil {
		if e.unexportProfile, err = pp.Export(e.conn, busauth.Polkit(e.conn, ProfileAction)); err != nil {
			return nil, err
		}
	}
	e.policy.Profile = pp
	return pp, nil
}

// takeUpProfile starts the profile of a machine that got its first knob
// after lys-power started, as when amd_pstate becomes active, and announces
// it to the clients that found none.
func (e *evaluator) takeUpProfile(ctx context.Context, mains supply.Mains) error {
	found, err := LoadProfile(e.policy.Cfg, mains)
	if err != nil || found == nil {
		return err
	}
	pp, err := e.startProfile(ctx, mains)
	if err != nil || pp == nil {
		return err
	}
	e.policy.Log.Info("the machine got a power profile to set", "profile", pp.Active())
	pp.announce()
	return nil
}

func (pp *PowerProfile) announce() {
	pp.mu.Lock()
	defer pp.mu.Unlock()
	if pp.server != nil {
		pp.server.Announce()
	}
}

// Active is the profile last set.
func (pp *PowerProfile) Active() profile.Profile {
	pp.mu.Lock()
	defer pp.mu.Unlock()
	return pp.active
}

// Reapply sets the knobs to the active profile again, as a start after a
// reboot needs and as a knob something else moved needs, and returns the
// knobs it had to write.
func (pp *PowerProfile) Reapply() ([]string, error) {
	pp.mu.Lock()
	defer pp.mu.Unlock()
	written, err := pp.knobs.Apply(pp.active)
	if err != nil {
		return written, fmt.Errorf("applying the power profile %s: %w", pp.active, err)
	}
	return written, nil
}

// Set applies p, then keeps and publishes it. A knob that cannot be set
// fails it, and the profile kept and published stays the last one set.
func (pp *PowerProfile) Set(p profile.Profile) error {
	pp.mu.Lock()
	defer pp.mu.Unlock()
	if _, err := pp.knobs.Apply(p); err != nil {
		return fmt.Errorf("applying the power profile %s: %w", p, err)
	}
	if err := statefile.Write(pp.path, []byte(p)); err != nil {
		return fmt.Errorf("storing the power profile %s: %w", p, err)
	}
	pp.active = p
	if pp.server != nil {
		pp.server.Publish(p)
	}
	return nil
}

// SetActive is Set for a caller root or polkit allows.
func (pp *PowerProfile) SetActive(ctx context.Context, caller profile.Caller, p profile.Profile) error {
	if caller.UID != 0 {
		if err := pp.authorize(ctx, caller); err != nil {
			return err
		}
	}
	return pp.Set(p)
}

// Export publishes the profile on conn, switched for callers authorize
// allows.
func (pp *PowerProfile) Export(conn *dbus.Conn, authorize busauth.Authorizer) (func(), error) {
	pp.mu.Lock()
	defer pp.mu.Unlock()
	pp.authorize = authorize
	server, unexport, err := profile.Export(conn, pp, pp.active)
	if err != nil {
		return nil, err
	}
	pp.server = server
	return unexport, nil
}
