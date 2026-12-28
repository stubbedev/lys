---
title: Energy and sleep
---

# Energy and sleep

What uses the battery, what wakes the machine, and what lys-power does about it.

## Device power

macOS powers down radios, storage links, PCIe links, USB and audio whenever
they are idle. On Linux most of that is left to TLP or `powertop --auto-tune`.
lys-power applies a small, conservative device policy itself, when it starts
and on every plug and unplug:

| Knob | Which devices | On battery | On AC |
| --- | --- | --- | --- |
| PCI runtime PM (`power/control`) | Wi-Fi (`iwlwifi`, `ath11k_pci`, `ath12k_pci`, `mt7921e`, `mt7925e`), Bluetooth (`btintel_pcie`), NVMe (`nvme`), SMBus (`i801_smbus`) | `auto` | `on` |
| USB autosuspend (`power/control`) | every device except the ones below | `auto` | `on` |
| Wi-Fi power save (nl80211) | every station interface | on | off |
| PCIe ASPM (`pcie_aspm.policy`) | the whole machine | `powersave` | `default` |
| SATA link power (`link_power_management_policy`) | every AHCI host | `med_power_with_dipm` | `max_performance` |
| HD audio power save (`snd_hda_intel.power_save`) | the whole machine | 1 s | 10 s |

It never touches:

- **USB input devices**: anything with a HID interface (keyboards, mice,
  touchpads, receivers), since an autosuspended input device lags and drops
  the first key;
- USB audio devices, printers, Bluetooth adapters, modems and serial devices;
- USB hubs, which the kernel already autosuspends;
- PCI devices whose driver is not on the list above, such as the Intel
  Management Engine and USB controllers that manage their own runtime PM;
- any device on the denylist.

PCIe ASPM stays at `powersave`, never `powersupersave`, whose L1 substates hang
some machines. Where the firmware does not let the kernel change the ASPM
policy, the kernel refuses it and lys-power logs that it kept the firmware's.
NVMe drives save power through APST on their own; lys-power only checks that
APST is enabled and shows it in `lysctl power devices`.

On a machine without a battery the policy does nothing. While TLP,
`auto-cpufreq` or `tuned` (without `tuned-ppd`) runs, it does nothing either,
and says so in the log and in `lysctl power devices`. Without the system bus it
cannot rule them out, so it does nothing then too.

Every knob is written only when it is not already at its value, with one
write each, and a failed write is logged with its sysfs path while the other
knobs are still set. What failed, and nothing else, is tried again every minute
and on every power change until it is set. A value you set by hand stays until the next plug or
unplug. `lysctl power devices` lists every knob, its value, the value it is moving
to, and why a knob is or is not managed.

`LYS_POWER_DEVICE_POLICY` chooses the policy: `battery` (the default) powers
devices down on battery and puts everything back at full performance on AC;
`always` also keeps PCI runtime PM and USB autosuspend on while on AC; `off`
leaves every device alone. `LYS_POWER_DEVICE_DENY` lists devices never touched,
separated by spaces, as `pci:vendor:device` or `usb:vendor:product` in hex, as
`lspci -nn` and `lsusb` print them.

## Energy per app

lys-power estimates what each app costs in power, as Activity Monitor's
Energy Impact does on macOS. An app is a systemd unit: every scope and service
in the cgroup tree, such as `app-firefox-….scope` or a terminal's
`tmux-spawn-….scope`, with every process inside it. For each it measures:

- CPU time, the cgroup's `cpu.stat` `usage_usec`;
- wakeups, the context switches of each of its threads;
- GPU time, from the DRM clients its processes hold open
  (`drm-engine-*` or `drm-cycles-*` in `/proc/<pid>/fdinfo`).

Its **impact** folds these into one busy fraction of a CPU, a wakeup costing
50 µs. The machine's power comes from the RAPL package energy counter
(`/sys/class/powercap/intel-rapl:*`, the platform's `psys` zone where there is
one), or else from the battery's discharge power, which it reads from UPower
on the system bus: UPower's poller is the one reader of the embedded
controller behind `/sys/class/power_supply`, and every byte read from the
controller wakes the machine. Each app gets the share of
that power its impact has, the kernel's own CPU time keeping its part. With no
power reading over the whole window, apps carry impact but no watts.

An app is named for its busiest process over the window, the CPU time,
wakeups and GPU time of each process counted alike, so a terminal's scope
running `claude` under `zsh` reads `claude`, and the login session's scope
reads `lys-wm` rather than the session worker that started it. A process is
named for its program: where the kernel's 15-byte command name is cut short,
or is the `.name-wrapped` of a Nix wrapper, the base of its first argument
names it instead (`lys-login`, not `.lys-login-wrap`), while a name the
process set itself, such as `tmux: server`, stays.

Quitting an app from lys-shell's battery dropdown ends the **job** that uses
the energy: the busiest process, with the processes above it that run the
same program, the way a browser's renderers descend from its first process.
A `php` that `claude` ran in a terminal is a job of its own: only it is sent
`SIGTERM`, and `claude` and the terminal stay. When the job reaches the
unit's first process, as a browser's content process does, it is the app
itself, and its whole unit is stopped through the user's systemd. Only the
user's own units can be quit.

The service publishes the report over the last 5 minutes as the `Report`
property of `dev.stubbe.lys.Energy1` on the system bus, which every user may
read. It samples only when it must: every 2 seconds for 30 seconds after
someone calls `Watch` (lys-shell's battery dropdown does while it is open),
once a minute on battery, and never on AC with nobody watching.

Next to the apps, the report carries each laptop panel's **self refresh**.
On static content an eDP panel can refresh itself from its own memory while
the display engine and the link sleep (PSR, PSR2 or Panel Replay); every frame
lys-wm flips wakes them. Each sample reads `*_edp_psr_status` of every DRM
device in `/sys/kernel/debug/dri` (i915 and xe), and the report gives the
mode the driver chose and the share of samples in which the source was in a
self-refresh state: `SRDENT` for PSR1, `SLEEP`, `SU_STANDBY`, `FAST_SLEEP` or
`DEEP_SLEEP` for PSR2 and Panel Replay. A still desktop should self-refresh
in almost every sample. The debugfs is root's, so only the service reads it.

`lysctl power energy` prints the report in the terminal, over at least the time
`--for` gives, and as JSON with `--json`, which carries the panels too.

## Pausing services on battery

A developer laptop often carries services that keep running at full rate on
battery: containers, databases, indexers, maintenance timers. lys-power can
pause the ones you choose while the laptop is on battery and resume them when
it is plugged in again. Nothing is paused until you choose it, in lys-settings
under **Power & Battery**.

- A service or a scope (a Docker or Podman container, for example) is
  **frozen** with the cgroup freezer, through systemd's `FreezeUnit`, the same
  as `systemctl freeze`. It keeps its memory, its open files and its sockets,
  and carries on where it stopped once thawed (`ThawUnit`).
- A timer is **held**: it is stopped, so it does not elapse on battery, and
  started again on AC. A timer with `Persistent=true` then runs what it
  missed.
- Your own units go through your user's systemd manager, at
  `/run/user/<uid>/systemd/private`; system units through the system manager.

Units the session or the system needs are never paused, and cannot be chosen:
systemd's own, D-Bus, logins and sessions, lys, audio, networking, polkit,
UPower, the power profiles, the portals and the apps of your session.

Choosing system units asks for an administrator's password through polkit
(the action `dev.stubbe.lys.power.pause-system-units`); choosing your own
units does not. The choice and what lys-power paused are kept in
`/var/lib/lys-power/pause`, so a restart on battery neither pauses anything
twice nor forgets to resume it on AC.

lys-shell tells you when it paused something, with **Resume for this
session**, which resumes everything until the next unplug, and **Keep running
on battery**, which stops pausing those units. The battery dropdown lists what
is paused. A unit that cannot be paused or resumed is listed with systemd's
error; a failed resume is retried every minute and on every power change
until it succeeds.

The state is the `State` property of `dev.stubbe.lys.Pause1` on the system
bus, which every user may read; `PickSystem`, `PickUser` and `Resume` change
it.

## Timer slack for napping apps

An app the user cannot see naps, as on macOS (see lys-shell's App Nap). Part
of a nap is a larger timer slack, so the app's timers coalesce, and writing
another task's `/proc/<tid>/timerslack_ns` takes `CAP_SYS_NICE`. lys-power
offers it on the system bus as `SetTimerSlack(unit, nanoseconds)` of
`dev.stubbe.lys.Nap1`: for the calling user's own unit (a scope or service in
`user@<uid>.service`), it writes the slack of every thread in the unit's
cgroup that the user owns, and 0 restores the kernel's default. Threads of
other users in that cgroup, such as `sudo`, and other users' units are never
touched, and the slack is at most a second.

## Sleep reports

Every sleep is measured, as `pmset -g log` does on macOS. lys-power holds a
logind delay inhibitor so that, as the system goes to sleep, it reads the
platform's deepest-state residency (the ACPI LPIT counter
`/sys/devices/system/cpu/cpuidle/low_power_idle_system_residency_us`, or
Intel `pmc_core`'s `slp_s0_residency_usec` in debugfs), the battery's energy
and the wakeup counts under `/sys/class/wakeup`; it reads them again as the
system wakes. A sleep of at least ten minutes that spent less than 90% of its
time in the deepest state is shallow; one whose counter did not move at all is
not shallow because nobody measured it but because the platform never entered
its deepest state for any of it, and the report says so. Only a sleep whose
counter could not be read at all is unmeasured. A machine whose CPUs have no
idle driver is told apart from both: nothing can take it deep until an idle
driver registers, so its sleep is neither shallow nor unmeasured, and it names
no share and no blockers, because nothing kept it out of a state it could not
reach. One that started and ended on
battery has its drain, the energy it used divided by the time asleep. The
devices that
woke the system are the wakeup sources that fired during the sleep, the most
often first. Where none of them fired, the ACPI general purpose events whose
counts rose are named instead (`/sys/firmware/acpi/interrupts`), because a
wake arrives as an event there before any device's own count moves: a platform
whose single enabled GPE fires through the whole sleep reads as woken by that
GPE rather than by nothing. A sleep that neither woke a source nor raised an
event while the platform never entered its deepest state woke with no accounted
source, which is what a storm the kernel counts for nothing leaves behind, and
the report says that instead of naming none. On Intel platforms that have
`pmc_core`'s `s0ix_blocker`
counters (Lunar Lake and later), the elements whose counters rose during the
sleep are what kept it shallow, the most often first. `substate_requirements`'
Status column is not read for this: it latches on every Package C10 entry,
awake ones after resume included, so it cannot say what was unmet while
asleep.

Older Intel platforms (Tiger Lake, Alder Lake, Meteor Lake) have no
`s0ix_blocker`. There lys-power sets `pmc_core`'s `warn_on_s0ix_failures`
module parameter (`/sys/module/intel_pmc_core/parameters/`), and the kernel
logs each failed S0ix attempt as the platform resumes: `CPU did not enter
SLP_S0!!!`, then every LPM status element of each PMC as 1 (met) or 0. The
blockers are the elements of the primary PMC that some enabled low-power mode
requires (the Required cells of `substate_requirements`) and that read 0, in
the attempts logged during the sleep, read from `/dev/kmsg`; when the CPU never
reached its deepest package C-state the kernel logs `CPU did not enter Package
C10!!!` instead, and that C-state is the blocker. The other PMCs' lines of a
multi-PMC part (Meteor Lake) are left out: the 6.18 kernel prints them with
the primary PMC's register offset and element names. A platform without
`substate_requirements` names no blockers this way. A sleep the platform could
not have taken deep names no blockers at all, however many `s0ix_blocker`
counters rose: on a machine with no idle driver they all rise together, and
naming them beside its verdict says something kept it from a state it never
could reach. The notification names the first three blockers and counts the
rest; `lysctl power sleeps` lists them all.

A suspend-then-hibernate is judged up to the hibernation: lys-power's
systemd-sleep hook (`/usr/lib/systemd/system-sleep/lys-power`, or
`/etc/systemd/system-sleep/lys-power` on NixOS) snapshots the battery and
residency just before the machine hibernates, so the report's duration,
share and drain are the s2idle phase's, and the time spent hibernated is
reported beside them, never averaged in: `lysctl power sleeps` prints it, and
the notification says how long the machine then hibernated. systemd-sleep calls the hook after
the attempt with the same arguments whether it hibernated or failed, and the
kernel offers no record of a hibernation's success, so the hook reads how
long the attempt held the kernel suspended, the growth of `CLOCK_BOOTTIME`
over `CLOCK_MONOTONIC`, and that is the time hibernated. A hibernation holds
it through writing the image, powering off, the firmware's restart and the
boot that reads the image back; a failed one at most for the copy of memory
into the image. One held for less than ten seconds failed: a plain
`systemctl hibernate` that fails is reported as the sleep it was, none of it
hibernated. When the hibernation fails and the system suspends again, the
hook snapshots it again, and that suspend is a sleep report of its own: the
failed attempt between the two is in neither. A
sleep whose counter started over, or a platform without a counter, is not
judged.

The last ten sleeps are kept in `/var/lib/lys-power/sleeps`, printed by
`lysctl power sleeps`, and published as the `Sleeps` property of
`dev.stubbe.lys.Sleep1` on the system bus, which every user may read.
lys-shell notifies once after each shallow sleep on battery with its drain
and what kept it shallow or woke it, and says where nothing did that the
platform never entered its deepest state or that the machine woke with no
accounted source; a good sleep raises nothing.

## Wake sources

`lysctl power wakers` lists what may wake the machine: the ACPI devices
enabled in `/proc/acpi/wakeup` and the USB devices whose `power/wakeup` is
enabled. With `LYS_POWER_USB_WAKE=battery` lys-power disables wakeup on
every USB device the firmware places on a removable port while on battery,
since a mouse bumped in a bag wakes a closed laptop, and enables it again on
AC for the devices it disabled. Hubs, whose wakeup carries that of the
built-in keyboard and touchpad behind them, and devices on fixed or
undescribed ports keep theirs. The default, `keep`, leaves every device
alone.

Where the embedded controller's own GPE is what aborts the sleep, on NixOS
`services.lys-power.maskEmbeddedControllerGpe = true;` puts
`acpi_mask_gpe=0x6E` on the kernel command line: a suspend such a line cuts
after three seconds then lasts its full length, and the idle loop stops
re-requesting it. It costs the controller its interrupt, so its byte
transactions fall back to the driver's polled path, which is slower per read,
which is why it is off by default. Measure a machine before turning it on: it
is the right switch only where the line carries no controller event at all,
as on the machine this was measured on, whose GPE fired only transaction
completions (no `0x84` query, no `_Qxx` evaluated), so nothing observable was
lost there.

## NetworkManager after a resume

NetworkManager sleeps and wakes on logind's `PrepareForSleep` by itself. One
that misses the wake keeps every device down after the resume, and only its
`Sleep(false)` call brings it back, which polkit's
`org.freedesktop.NetworkManager.sleep-wake` action leaves to root. So as the
system wakes, lys-power reads NetworkManager's state, and when it still
reports `asleep` while its networking is enabled, calls `Sleep(false)` and
logs that it did. Networking someone disabled (`nmcli networking off`) also
reads as `asleep` and stays as it is, a NetworkManager that woke by itself
is not called, and a machine without NetworkManager is left alone. No
service of its own that calls
`busctl call org.freedesktop.NetworkManager /org/freedesktop/NetworkManager org.freedesktop.NetworkManager Sleep b false`
after each sleep is needed beside lys-power.
