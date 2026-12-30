<h1 align="center">lys-power</h1>

<p align="center">
  Adaptive battery charging and power profile switching for <a href="../README.md">lys</a>.
</p>

<p align="center">
  <a href="https://stubbedev.github.io/lys/power/">Documentation</a>
</p>

lys-power is a system service for laptops. It:

- holds the charge at 80% while plugged in, or at 85, 90, 95 or 100%, and charges to full in
  the two hours before you usually unplug;
- sets the power profile: `performance` plugged in, `power-saver` on battery;
- powers down idle devices on battery, but never keyboards, mice or USB audio;
- sets the screen brightness from the light in the room, as an optional user service.

It refuses to run beside power-profiles-daemon or `tuned-ppd`.

## Install

On NixOS:

```nix
{
  inputs.lys.url = "github:stubbedev/lys";

  # in the NixOS configuration
  imports = [inputs.lys.nixosModules.lys-power];
  services.lys-power.enable = true;
}
```

The `.deb` and `.rpm` on the
[latest release](https://github.com/stubbedev/lys/releases/latest) install the
system unit; enable it with `systemctl enable --now lys-power`. Automatic
brightness is `services.lys-power.autoBrightness.enable = true;` on NixOS and
`systemctl --user enable --now lys-power-brightness` elsewhere.

## Usage

```sh
lysctl power status     # the profile, the battery, the next unplug, the power drawn and the last sleep
lysctl power full       # charge to 100% until the next unplug
lysctl power energy     # what each app costs in power, CPU, wakeups and GPU time
lysctl power devices    # what powers each idle device down, and why
```

The service runs as root, which the charge thresholds in `/sys/class/power_supply` need. The
[manual](https://stubbedev.github.io/lys/power/) has every setting.
