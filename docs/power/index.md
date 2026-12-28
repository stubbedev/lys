# Power

Power makes a laptop's battery last: it stops charging before full, saves power
when you unplug, and shows what drains it.

- [Battery use and sleep](/power/energy): what each app uses, and why the battery
  drained overnight.
- [Automatic brightness](/power/brightness): follow the light in the room.
- [How it works](/power/how-it-works): the rules, the kernel files and the D-Bus
  interfaces.

## Protect the battery

A battery kept at 100% wears out fast. While plugged in, Power holds it at
**80%** and charges to 100% in the two hours before you usually unplug, so you
still leave with a full battery.

Pick another limit on Settings' **Battery & Power Mode** page, in the battery
dropdown, or with:

```sh
lysctl power limit 85   # 80, 85, 90, 95 or 100
```

100 turns the limit off. After a few days it has learned
when you unplug. A calendar event with a location counts as a time to leave too.

## Charge to full now

Before a trip, press **Charge to Full Now** in the battery dropdown, or:

```sh
lysctl power full
```

The limit comes back when you unplug.

## Switch the power profile

Plugged in you get `performance`, on battery `power-saver`. To pick another,
use the battery dropdown, Settings' **Battery & Power Mode** page, or:

```sh
lysctl power profile balanced
lysctl power profile next      # step through the three
```

Your choice stays until you next plug in or unplug.

| Profile | Use it for |
| --- | --- |
| `power-saver` | The longest time on battery; the display is a little dimmer |
| `balanced` | Everyday work |
| `performance` | The most speed |

## See how things are

```sh
lysctl power status
```

It prints the profile, the battery and its wear, the next unplug Power expects,
the power drawn, what is paused and how the last sleep went.

| Command | What it does |
| --- | --- |
| [`lysctl power limit`](/ctl/reference/power#limit) | Shows the limit, and why the battery holds or charges |
| [`lysctl power energy`](/ctl/reference/power#energy) | What each app uses |
| [`lysctl power sleeps`](/ctl/reference/power#sleeps) | How the last sleeps went |
| [`lysctl power paused`](/ctl/reference/power#paused) | What is paused on battery |
| [`lysctl power devices`](/ctl/reference/power#devices) | Which idle devices power down, and why |
| [`lysctl power wakers`](/ctl/reference/power#wakers) | What may wake the machine |

## Dim, lock and sleep sooner

Settings' **Idle & Power** page sets the times, plugged in and on battery. It also
holds how the computer sleeps and what the lid does.

<Shot name="settings-idle" alt="The Idle &amp; Power page of Settings, with the times for dimming, locking and sleeping" />

In Shell's config:

```yaml
idle:
  dim:
    ac: 4m
    battery: 1m
  suspend:
    ac: never
    battery: 10m
```

[`idle`](/shell/config/idle) has every step.

## What your machine needs

| For | It needs |
| --- | --- |
| The charge limit | A battery that exposes `charge_control_*_threshold`: ThinkPad, ASUS and Framework laptops among others |
| Power profiles | An ACPI platform profile or a CPU energy preference |

Each works without the other, so a desktop computer still gets profiles.

::: warning One power manager at a time
`lys-power` does not start beside power-profiles-daemon or Fedora's `tuned-ppd`,
which set the same knobs. Turn them off first, and TLP or any other tool that sets
the battery's charge thresholds.
:::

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
| `services.lys-power.autoBrightness.enable` | `false` | [Automatic brightness](/power/brightness), in every graphical session, and the [look before dimming](/power/brightness#keep-the-screen-on-while-you-read). |
| `services.lys-power.devicePower.policy` | `"battery"` | When idle devices power down: [`"battery"`, `"always"` or `"off"`](/power/energy#idle-devices). |
| `services.lys-power.devicePower.deny` | `[]` | Devices never powered down, such as `"usb:046d:c52b"`. |
| `services.lys-power.maskEmbeddedControllerGpe` | `false` | Stop the embedded controller from [ending every sleep](/power/energy#stop-things-from-waking-the-laptop). |
| `services.lys-power.usbWake` | `"keep"` | `"battery"` keeps [removable USB devices](/power/energy#stop-things-from-waking-the-laptop) from waking the machine on battery. |

::: details What the module sets up
The module installs `lys-power`, its system unit, wanted by `graphical.target`,
and the tmpfiles rule that creates `/run/battery-charge`. It enables UPower, and
`security.polkit` with `mkDefault`, and refuses to evaluate beside
`services.power-profiles-daemon` or `services.tuned.ppdSupport`.

`autoBrightness.enable` installs the package's user unit
`lys-power-brightness.service` and has it wanted by `graphical-session.target`;
it works with or without `enable`. Either option also puts the user unit and the
session bus activation file of the look before dimming in place; the check starts
only once Shell's `idle.attention` is on.
:::

## Other distributions

Install the `.deb` or `.rpm` from the
[latest release](https://github.com/stubbedev/lys/releases/latest), then turn it
on:

```sh
sudo systemctl enable --now lys-power
systemctl --user enable --now lys-power-brightness   # automatic brightness, optional
```

::: details What the packages install
`/usr/bin/lys-power`, the systemd-sleep hook
`/usr/lib/systemd/system-sleep/lys-power`, the unit `lys-power.service`, the user
units `lys-power-brightness.service` and `lys-power-attention.service` with its
session bus activation file `dev.stubbe.lys.Attention1.service`, the tmpfiles rule
`lys-power.conf`, the system bus policy `dev.stubbe.lys.Power1.conf` and the
polkit actions of `dev.stubbe.lys.power.policy`. They enable nothing.
:::

::: details From the tarball
`lys-power-<version>-<arch>-linux.tar.gz` holds the same files. Install:

| File | As |
| --- | --- |
| The binary | `/usr/bin/lys-power` |
| `lys-power-sleep-hook` | `/usr/lib/systemd/system-sleep/lys-power` |
| `lys-power.service` | under `/usr/lib/systemd/system/` |
| `lys-power-brightness.service` | under `/usr/lib/systemd/user/` |
| `lys-power.tmpfiles` | `/usr/lib/tmpfiles.d/lys-power.conf` |
| `dev.stubbe.lys.Power1.conf` | under `/usr/share/dbus-1/system.d/` |
| `dev.stubbe.lys.power.policy` | under `/usr/share/polkit-1/actions/` |

Then run `sudo systemd-tmpfiles --create lys-power.conf` and enable the unit.
:::

::: details Coming from adaptive-power-manager
Disable `adaptive-power-manager.service` before enabling `lys-power`: two services
writing the same thresholds work against each other. On its first start with no
unplug history, `lys-power` copies the history from
`/var/lib/adaptive-power-manager/unplugs`, or else that of the older bash policy
from `/var/lib/power-source/unplugs`.
:::
