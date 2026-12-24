// Package config carries every path and tunable of lys-power, with
// environment overrides so tests and exotic setups can redirect the sysfs,
// state and runtime locations without recompiling.
package config

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/stubbedev/lys/lib/kernfs"
	dbus "github.com/stubbedev/lys/lib/third_party/godbus"
	"github.com/stubbedev/lys/lib/upower"
	"github.com/stubbedev/lys/lib/xdg"
	"github.com/stubbedev/lys/power/device"
	"github.com/stubbedev/lys/power/internal/devicepower"
	"github.com/stubbedev/lys/power/internal/meter"
	"github.com/stubbedev/lys/power/internal/supply"
)

const (
	DefaultStateDir    = "/var/lib/lys-power"
	DefaultRuntimeDir  = "/run/battery-charge"
	DefaultIIODir      = "/sys/bus/iio/devices"
	DefaultDevDir      = kernfs.Dev
	DefaultCgroupDir   = "/sys/fs/cgroup"
	DefaultProcDir     = kernfs.Proc
	DefaultPowercapDir = kernfs.Classes + "/" + kernfs.Powercap
	DefaultDRIDebugDir = "/sys/kernel/debug/dri"
	DefaultUserRunDir  = xdg.LoginRuntimeDirs
	DefaultSysDir      = kernfs.Sys
)

// LegacyStateDirs are where lys-power's predecessors kept their state,
// newest first: adaptive-power-manager, and the bash policy before it.
// The first unplug history found is adopted on first run so the
// prediction does not start from scratch.
var LegacyStateDirs = [...]string{
	"/var/lib/adaptive-power-manager",
	"/var/lib/power-source",
}

const (
	// TopupWindowMin is how many minutes before the predicted unplug the
	// ceiling rises to full.
	TopupWindowMin = 120
	// MinSamples is the fewest unplug records from which a prediction is
	// made. Below that the manager holds the base thresholds.
	MinSamples = 3
	// HistMax caps the unplug log so a stale habit ages out of the model.
	HistMax = 60
	// Tick is how soon the daemon retries a failed evaluation, and how
	// often it checks the power source when no udev events reach it.
	Tick           = time.Minute
	ProfileRecheck = 5 * time.Minute
	// BusTimeout bounds connecting to the system bus.
	BusTimeout = 5 * time.Second
	// PauseTimeout bounds one round of pausing and resuming units.
	PauseTimeout = 30 * time.Second
)

// Automatic brightness. The backlight follows the room's illuminance
// along a curve linear in log lux, from BrightnessFloor percent at or
// below DarkLux to BrightnessCeiling percent at or above BrightLux.
const (
	DarkLux           = 1.0
	BrightLux         = 3000.0
	BrightnessFloor   = 5.0
	BrightnessCeiling = 100.0
	// LowPowerShare is the share of the curve's level the backlight keeps
	// while the power profile is power-saver.
	LowPowerShare = 0.88
	// A room is bright, where a keyboard backlight helps nobody, from
	// RoomBrightLux up, and dim again below RoomDimLux.
	RoomDimLux    = 250.0
	RoomBrightLux = 500.0
	// MinLux is the least illuminance the smoothing works with, so a
	// sensor reading 0 in the dark keeps the logarithm finite.
	MinLux = 0.1
	// SmoothingTau is the time constant of the moving average of log
	// illuminance.
	SmoothingTau = 30 * time.Second
	// HysteresisPercent is how far the target must be from the current
	// level before the backlight moves.
	HysteresisPercent = 6.0
	// TransitionSteps writes, TransitionStep apart, carry the backlight to
	// a new level.
	TransitionSteps = 15
	TransitionStep  = 100 * time.Millisecond
	// SensorInterval is how often an ambient light sensor is read, and
	// CameraInterval how often the camera is switched on to estimate the
	// light when there is no sensor.
	SensorInterval = 2 * time.Second
	CameraInterval = time.Minute
)

// The camera estimate. The camera's auto exposure settles over
// CameraSettleFrames frames; its exposure is then held manually at its
// default gain and bracketed, at most CameraBrackets times, until a
// frame's mean luma lies within CameraLumaLow..CameraLumaHigh, aiming
// at CameraLumaTarget; CameraDiscardFrames frames are dropped after
// each exposure change, and no frame may take longer than CameraFrame.
// No exposure is longer than CameraMaxExposure exposure_absolute units,
// so a capture in the dark stays short.
// CameraLuxScale converts luma per exposure_absolute unit (100 µs) to
// lux, an approximation for a typical laptop camera.
const (
	CameraSettleFrames  = 10
	CameraDiscardFrames = 3
	CameraBrackets      = 6
	CameraFrame         = 2 * time.Second
	CameraMaxExposure   = 2000
	CameraLumaLow       = 30.0
	CameraLumaTarget    = 110.0
	CameraLumaHigh      = 210.0
	CameraLuxScale      = 900.0
)

const (
	AttentionSettleFrames = 2
	AttentionFrames       = 3
	AttentionFrame        = time.Second
	AttentionFaceQuality  = 5.0
	AttentionDarkLuma     = 12.0
	AttentionMinHeight    = 96
	AttentionFaceShare    = 5
	AttentionWindowShift  = 0.1
	AttentionWindowScale  = 1.1
)

// Paths are where lys-power reads and writes, which every command needs
// and no setting can make invalid.
type Paths struct {
	SupplyDir  string
	StateDir   string
	RuntimeDir string
	// IIODir lists the IIO devices an ambient light sensor is looked for
	// among, and DevDir holds the camera nodes and the kernel log.
	IIODir      string
	DevDir      string
	CgroupDir   string
	ProcDir     string
	PowercapDir string
	DRIDebugDir string
	// UserRunDir holds each user's runtime directory, where the user's
	// systemd manager listens.
	UserRunDir string
	SysDir     string
}

// Config is the resolved configuration of the commands that manage
// devices: the paths and the device and wake policy.
type Config struct {
	Paths
	Devices devicepower.Overrides
	// USBWake is whether removable USB devices may wake the machine on
	// battery.
	USBWake device.WakeMode
}

// Getenv is the value of an environment variable, "" when unset, as
// os.Getenv reads it.
type Getenv func(key string) string

// LoadPaths reads the paths, applying LYS_POWER_*_DIR overrides from
// getenv.
func LoadPaths(getenv Getenv) Paths {
	env := getenv.or
	return Paths{
		SupplyDir:   env("LYS_POWER_SUPPLY_DIR", supply.ClassDir),
		StateDir:    env("LYS_POWER_STATE_DIR", DefaultStateDir),
		RuntimeDir:  env("LYS_POWER_RUNTIME_DIR", DefaultRuntimeDir),
		IIODir:      env("LYS_POWER_IIO_DIR", DefaultIIODir),
		DevDir:      env("LYS_POWER_DEV_DIR", DefaultDevDir),
		CgroupDir:   env("LYS_POWER_CGROUP_DIR", DefaultCgroupDir),
		ProcDir:     env("LYS_POWER_PROC_DIR", DefaultProcDir),
		PowercapDir: env("LYS_POWER_POWERCAP_DIR", DefaultPowercapDir),
		DRIDebugDir: env("LYS_POWER_DRI_DEBUG_DIR", DefaultDRIDebugDir),
		UserRunDir:  env("LYS_POWER_USER_RUN_DIR", DefaultUserRunDir),
		SysDir:      env("LYS_POWER_SYS_DIR", DefaultSysDir),
	}
}

// Load reads the device and wake policy beside paths, from
// LYS_POWER_DEVICE_POLICY, LYS_POWER_DEVICE_DENY and LYS_POWER_USB_WAKE in
// getenv.
func Load(paths Paths, getenv Getenv) (Config, error) {
	devices, err := loadDevices(getenv)
	if err != nil {
		return Config{}, err
	}
	usbWake, err := device.ParseWakeMode(getenv.or("LYS_POWER_USB_WAKE", device.WakeKeep.String()))
	if err != nil {
		return Config{}, fmt.Errorf("reading LYS_POWER_USB_WAKE: %w", err)
	}
	return Config{Paths: paths, Devices: devices, USBWake: usbWake}, nil
}

func loadDevices(getenv Getenv) (devicepower.Overrides, error) {
	mode, err := device.ParseMode(getenv.or("LYS_POWER_DEVICE_POLICY", device.ModeBattery.String()))
	if err != nil {
		return devicepower.Overrides{}, fmt.Errorf("reading LYS_POWER_DEVICE_POLICY: %w", err)
	}
	ov := devicepower.Overrides{Mode: mode}
	for entry := range strings.FieldsSeq(getenv("LYS_POWER_DEVICE_DENY")) {
		denied, err := devicepower.ParseDenied(entry)
		if err != nil {
			return devicepower.Overrides{}, fmt.Errorf("reading LYS_POWER_DEVICE_DENY: %w", err)
		}
		ov.Deny = append(ov.Deny, denied)
	}
	return ov, nil
}

// HistoryPath is the unplug log.
func (p Paths) HistoryPath() string {
	return HistoryIn(p.StateDir)
}

// HistoryIn is the unplug log of the state directory dir.
func HistoryIn(dir string) string {
	return filepath.Join(dir, "unplugs")
}

// LastACPath remembers the previous AC state for edge detection.
func (p Paths) LastACPath() string {
	return filepath.Join(p.StateDir, "last-ac")
}

// ProfilePath holds the power profile last set.
func (p Paths) ProfilePath() string {
	return filepath.Join(p.StateDir, "profile")
}

// PausePath records the units chosen to pause on battery and those
// paused.
func (p Paths) PausePath() string {
	return filepath.Join(p.StateDir, "pause")
}

// LimitPath holds the charge limit the user chose.
func (p Paths) LimitPath() string {
	return filepath.Join(p.StateDir, "charge-limit")
}

// DockedPath marks that the laptop was docked while on AC since the last
// plug, so an unplug that undocks it too is recorded as one from the
// dock whichever the kernel announces first.
func (p Paths) DockedPath() string {
	return filepath.Join(p.StateDir, "docked")
}

// DeparturePath holds the start of the next calendar event away from
// the desk, in seconds since the epoch.
func (p Paths) DeparturePath() string {
	return filepath.Join(p.RuntimeDir, "departure")
}

// SleepsPath keeps the reports on the last few sleeps.
func (p Paths) SleepsPath() string {
	return filepath.Join(p.StateDir, "sleeps")
}

// KmsgPath is the kernel log, read for the failed S0ix attempts the
// kernel records there.
func (p Paths) KmsgPath() string {
	return filepath.Join(p.DevDir, "kmsg")
}

// HibernatingPath holds the snapshots lys-power-sleep-hook took as the
// system went on to hibernate and, when that failed, suspended again,
// until the sleep's report takes them.
func (p Paths) HibernatingPath() string {
	return filepath.Join(p.StateDir, "hibernating")
}

// FullNowPath is the charge-to-full request flag.
func (p Paths) FullNowPath() string {
	return filepath.Join(p.RuntimeDir, "full-now")
}

// Meter is where the energy attribution samples the machine, reading the
// battery over conn: UPower's poller is the one reader of the embedded
// controller, and a nil conn reads no battery.
func (p Paths) Meter(conn *dbus.Conn) meter.Meter {
	return meter.Meter{
		Cgroup: p.CgroupDir, Proc: p.ProcDir, Powercap: p.PowercapDir, DRIDebug: p.DRIDebugDir,
		Battery: supply.UPower{Client: upower.New(conn)},
	}
}

func (getenv Getenv) or(key, fallback string) string {
	if v := getenv(key); v != "" {
		return v
	}
	return fallback
}
