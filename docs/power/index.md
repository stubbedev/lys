# lys-power

lys-power controls when a laptop's battery charges and which power profile it
runs, in one static Go binary. It runs as the `lys-power` system service. As
the `lys-power-brightness` user service it can also set the screen brightness
from the room's light: see [Automatic brightness](/power/brightness#automatic-brightness).

A battery left plugged in at 100% wears out fast. So while the laptop is on
AC, lys-power holds the charge at a limit you choose, **80%** unless you
choose 85, 90, 95 or 100%. It learns at what
time the charger usually comes out and charges to **100%** in the two hours
before then. You leave with a full battery that did not spend the night at
full.

It also sets the power profile when the power source changes: `performance`
on AC and `power-saver` on battery. It switches only when the power source
changes, so a profile you pick by hand stays until the next plug or unplug.

On a machine without a battery, or with an embedded controller that hides the
charge thresholds, only the profile switching applies. On one with neither an
ACPI platform profile nor a CPU energy preference, only the charge policy
applies.

[Energy and sleep](/power/energy) covers what uses the battery and what wakes the
machine, and [Automatic brightness](/power/brightness) the light sensor.

## The power profile

lys-power sets the profile itself, with no power-profiles-daemon in between:

| Profile | `/sys/firmware/acpi/platform_profile` | cpufreq `energy_performance_preference` |
| --- | --- | --- |
| `power-saver` | `low-power`, else `quiet`, `cool`, `balanced` | `power`, else `balance_power`, `default` |
| `balanced` | `balanced`, else `balanced-performance`, `quiet`, `low-power` | `balance_performance`, else `default`, `balance_power` |
| `performance` | `performance`, else `balanced-performance`, `balanced` | `performance`, else `balance_performance`, `default` |

Each knob takes the first of its list that its driver offers in
`platform_profile_choices` or `energy_performance_available_preferences`,
every cpufreq policy alike; a knob already at its value is not written. A
driver that offers none of the list, or a write the kernel refuses, fails the
switch with the knob's path, and the profile in force stays the last one set.
A cpufreq policy whose CPUs are all offline is skipped, and gets the profile at
the next check after they are back. A machine that has no knob yet, as while
`amd_pstate` is passive, gets its profile at the next power event, resume or
five-minute check after the first one appears.
The profile is kept in `/var/lib/lys-power/profile` and set again at start.

The active profile is the `Active` property of `dev.stubbe.lys.Profile1` on
the system bus, which lys-shell, lys-settings and lys-wm follow. Its
`SetActive` method needs the polkit action `dev.stubbe.lys.power.profile`,
which an active local session holds. power-profiles-daemon and `tuned-ppd` set
the same knobs, so lys-power refuses to start while either owns
`org.freedesktop.UPower.PowerProfiles` or `net.hadess.PowerProfiles`.

## The charge policy

- The charge limit is a choice of 80, 85, 90, 95 or 100%, 80% until one is
  chosen, kept in `/var/lib/lys-power/charge-limit`. Charging resumes 5
  points under it, so 80% holds between 75% and 80%. 100% turns the hold
  off. Settings' Power & Battery page chooses it over
  `dev.stubbe.lys.Charge1`.
- Each unplug is recorded with its weekday, its minute and whether the
  laptop was docked during that time on AC, in
  `/var/lib/lys-power/unplugs`. The last 60 unplugs are kept.
- The laptop is docked while an external display is connected (any DRM
  connector other than eDP, LVDS, DSI, writeback or virtual). Without any
  display connector to tell by, the dock state is unknown.
- On unplug, the limit comes back at once, and a pending `full` request is
  cleared.
- On AC the battery charges to full (95-100%):
  - while a `full` request is pending;
  - within 120 minutes of the next calendar event away from the desk, which
    lys-shell passes over the bus: a timed event with a location. lys-power
    keeps only its start time, in `/run/battery-charge/departure`, and an
    event already started opens nothing;
  - when the recorded unplugs predict an unplug less than 120 minutes away:
    docked, only the unplugs recorded from the dock count; undocked or with
    the dock state unknown, every recorded unplug does. Otherwise it holds at
    the limit, on a bare charger too, so a laptop charged overnight away from
    its desk does not sit at 100%.
- The prediction is the lower quartile of the recorded unplug minutes that are
  still ahead today. Unplugs on the same weekday are used first, and every
  weekday's when the same weekday has fewer than 3. With fewer than 3 records
  ahead there is no prediction, and the charge holds at the limit. Once the
  usual unplug time has passed, the charge holds overnight.
- The kernel only exposes `charge_control_start_threshold` and
  `charge_control_end_threshold`. lys-power writes the end threshold first when
  raising them and the start threshold first when lowering them, as embedded
  controllers require, and never rewrites values already in place.
- The policy, why the battery holds or charges to full and when it is meant
  to be full, is the `State` property of `dev.stubbe.lys.Charge1` on the
  system bus, which lys-shell's battery dropdown shows. Its `SetLimit`,
  `ChargeFull` and `SetDeparture` methods need the polkit action
  `dev.stubbe.lys.power.charge`, which an active local session holds.
- The same interface publishes the predicted unplug as `NextUnplug`, in Unix
  seconds and 0 for none, and the wear of the battery as `Health`: what it
  holds when full and by design, in µWh for the unit `energy`, in µAh for
  `charge` and not reported for `none`, and its charge cycles, 0 for a battery
  that counts none. lys-power reads the wear when the power source changes.
  `lysctl power status` shows both.

The service wakes only when something can change the result:

- a power supply changes (a `power_supply` uevent: plug or unplug);
- a `full` request or a departure appears in `/run/battery-charge`;
- the charge limit changes;
- a display is connected or disconnected (a DRM uevent);
- the time the prediction or an event raises or lowers the limit arrives,
  on a wall-clock timer that still fires on time after a suspend;
- the service receives `SIGHUP`.

On battery it sets no timer. Without a system bus it checks the power source
once a minute instead. It writes state only when the state changes, and
atomically.

## On the system bus

lys-power owns one name, `dev.stubbe.lys.Power1`, and serves an interface per
policy under it:

| Interface | Object path | |
| --- | --- | --- |
| `dev.stubbe.lys.Charge1` | `/dev/stubbe/lys/Charge` | [the charge policy](#the-charge-policy) |
| `dev.stubbe.lys.Device1` | `/dev/stubbe/lys/Device` | [device power](/power/energy#device-power) and [wake sources](/power/energy#wake-sources) |
| `dev.stubbe.lys.Energy1` | `/dev/stubbe/lys/Energy` | [energy per app](/power/energy#energy-per-app) |
| `dev.stubbe.lys.Nap1` | `/dev/stubbe/lys/Nap` | [timer slack](/power/energy#timer-slack-for-napping-apps) |
| `dev.stubbe.lys.Pause1` | `/dev/stubbe/lys/Pause` | [paused services](/power/energy#pausing-services-on-battery) |
| `dev.stubbe.lys.Profile1` | `/dev/stubbe/lys/Profile` | [the power profile](#the-power-profile) |
| `dev.stubbe.lys.Sleep1` | `/dev/stubbe/lys/Sleep` | [sleep reports](/power/energy#sleep-reports) |

All of them are there once the name is. A machine that lacks what a policy
needs, such as a profile knob for `Profile1`, does not have its object: a call
to it answers `org.freedesktop.DBus.Error.UnknownObject`. `Charge1` joins the
others later when the charge policy fails to run at start.

## Command line

```
lys-power run       Evaluate continuously (the service runs this)
lys-power once      Evaluate once
lys-power brightness
                    Set the backlight from the room's light (the user service runs this)
lys-power attention Answer the idle dim's camera check (the user service the check starts runs this)
lys-power version   Print the version
```

`lysctl power` is the command for the desktop: `full` charges to 100% until the
next unplug, `energy` shows what each app uses, `sleeps` how the last sleeps
went, `devices` each knob of the device power policy, `wakers` what may wake the
machine, and `limit` and `profile` print or set what lys-power holds.

`once` suits a setup that runs lys-power from a timer or a udev rule instead of
as a service. `lysctl power` asks the running service, so there it has nothing
to ask.

The environment variables `LYS_POWER_SUPPLY_DIR`, `LYS_POWER_STATE_DIR` and
`LYS_POWER_RUNTIME_DIR` replace `/sys/class/power_supply`,
`/var/lib/lys-power` and `/run/battery-charge`. `LYS_POWER_IIO_DIR` and
`LYS_POWER_DEV_DIR` replace `/sys/bus/iio/devices` and `/dev`, where
`brightness` looks for a light sensor and a camera, and `attention` for its
cameras. `LYS_POWER_CGROUP_DIR`,
`LYS_POWER_PROC_DIR`, `LYS_POWER_POWERCAP_DIR` and `LYS_POWER_DRI_DEBUG_DIR`
replace `/sys/fs/cgroup`, `/proc`, `/sys/class/powercap` and
`/sys/kernel/debug/dri`, where energy attribution reads.
`LYS_POWER_SYS_DIR` replaces `/sys`, where the [device power](/power/energy#device-power)
policy reads and writes.

## Upgrading from adaptive-power-manager

On its first start with no unplug history, lys-power copies the history of
adaptive-power-manager from `/var/lib/adaptive-power-manager/unplugs`, or
else that of the older bash policy from `/var/lib/power-source/unplugs`, so
the prediction does not start from nothing. Disable
`adaptive-power-manager.service` before enabling lys-power: two services
writing the same thresholds work against each other.

## NixOS

```nix
{
  inputs.lys.url = "github:stubbedev/lys";

  # in the NixOS configuration
  imports = [inputs.lys.nixosModules.lys-power];
  services.lys-power.enable = true;
}
```

| Option | Default | Description |
| --- | --- | --- |
| `services.lys-power.enable` | `false` | Run the `lys-power` system service. |
| `services.lys-power.package` | the flake's `lys-power` | The package whose units and tmpfiles rule are installed. |
| `services.lys-power.autoBrightness.enable` | `false` | Start the `lys-power-brightness` user service, [automatic brightness](/power/brightness#automatic-brightness), with every graphical session, and install the [attention check](/power/brightness#attention-aware-dimming). |
| `services.lys-power.devicePower.policy` | `"battery"` | When idle devices power down, `"battery"`, `"always"` or `"off"`: see [device power](/power/energy#device-power). |
| `services.lys-power.devicePower.deny` | `[]` | Devices the device power policy never touches, such as `"usb:046d:c52b"`. |
| `services.lys-power.maskEmbeddedControllerGpe` | `false` | Add `acpi_mask_gpe=0x6E` to the kernel command line, so the embedded controller's GPE stops aborting every suspend: see [wake sources](/power/energy#wake-sources). |
| `services.lys-power.usbWake` | `"keep"` | `"battery"` keeps removable USB devices from waking the machine on battery: see [wake sources](/power/energy#wake-sources). |

The module installs `lys-power`, its system unit, wanted by
`graphical.target`, and the tmpfiles rule that creates `/run/battery-charge`.
It also enables `security.polkit` with `mkDefault`, and refuses to evaluate
beside `services.power-profiles-daemon` or `services.tuned.ppdSupport`, which
set the same power profile knobs. `autoBrightness.enable` installs the package's
user unit `lys-power-brightness.service` and has it wanted by
`graphical-session.target`; it works with or without `enable`. Either option
also puts the attention check's user unit and its session bus activation
file in place; the check starts it only once lys-shell's `attention` is on.

## Other distributions

The `.deb` and `.rpm` on the
[latest release](https://github.com/stubbedev/lys/releases/latest) install
`/usr/bin/lys-power`, the systemd-sleep hook
`/usr/lib/systemd/system-sleep/lys-power`, the unit `lys-power.service`, the user units
`lys-power-brightness.service` and `lys-power-attention.service` with its
session bus activation file `dev.stubbe.lys.Attention1.service`, the tmpfiles
rule `lys-power.conf`, the system bus policy `dev.stubbe.lys.Power1.conf` and
the polkit actions of `dev.stubbe.lys.power.policy`. They enable nothing:

```sh
sudo systemctl enable --now lys-power
systemctl --user enable --now lys-power-brightness   # automatic brightness, optional
```

The tarball `lys-power-<version>-<arch>-linux.tar.gz` holds the same files.
Install the binary as `/usr/bin/lys-power`, `lys-power-sleep-hook` as
`/usr/lib/systemd/system-sleep/lys-power`, the unit under
`/usr/lib/systemd/system/`, `lys-power-brightness.service` under
`/usr/lib/systemd/user/`, `lys-power.tmpfiles` as
`/usr/lib/tmpfiles.d/lys-power.conf`, `dev.stubbe.lys.Power1.conf` under
`/usr/share/dbus-1/system.d/` and `dev.stubbe.lys.power.policy` under
`/usr/share/polkit-1/actions/`, then run
`sudo systemd-tmpfiles --create lys-power.conf` and enable the unit.

lys-power needs a battery that exposes `charge_control_*_threshold` (ThinkPad,
ASUS and Framework laptops among others), and must not run beside
power-profiles-daemon or Fedora's `tuned-ppd`. It reads the power source
from `/sys/class/power_supply` and reacts to plug and unplug through the
kernel's uevents, with no daemon in between.
