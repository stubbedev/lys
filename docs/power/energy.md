---
title: Battery use and sleep
---

# Battery use and sleep

Find out what uses the battery, pause what does not need to run on it, and see why
a laptop drained while it slept.

## See what uses the battery

Open the battery dropdown: **Using Significant Energy** lists the hungriest apps,
and quits one when you ask. In a terminal:

```sh
lysctl power energy
lysctl power energy --for 20s   # measure for longer
```

Each app shows its watts, its CPU and GPU time and how often it wakes the CPU.
Without a power reading from the machine there are no watts, only each app's share.

An app is named for its busiest program, so a terminal that runs `claude` reads
`claude`. Quitting ends that program and leaves the terminal open.

## Pause services on battery

Containers, databases and indexers often keep running at full rate on battery.
Pick what should wait until you plug in again:

1. Open Settings' **Battery & Power Mode** page.
2. Under **Paused on Battery**, choose **Pause a service, container or timer on
   battery**.

A paused service keeps its memory, files and connections and carries on where it
stopped. A paused timer does not fire; one with `Persistent=true` runs what it
missed when you plug in. System services need an administrator's password.

When something is paused, a notification offers **Resume for this session** and
**Keep running on battery**. From a terminal:

```sh
lysctl power paused   # what is picked, and what is paused now
lysctl power resume   # run it all until the next unplug
```

Units the session or the system needs cannot be chosen: systemd's own, D-Bus,
logins and sessions, lys, audio, networking, polkit, UPower, the power profiles,
the portals and the apps of your session.

## Find out why the battery drained in sleep

```sh
lysctl power sleeps
```

It lists the last ten sleeps: how deep each was, what it drew, what kept it from
deep sleep and what woke it. After a shallow sleep of ten minutes or more
on battery you also get a notification; a good sleep says nothing.

| Depth | It means |
| --- | --- |
| `deep` | At least 90% of the time in the deepest state |
| `shallow` | Less than 90% of the time in the deepest state |
| `never deep` | The platform did not enter its deepest state at all |
| `no idle driver` | The CPUs cannot go deep until the kernel has an idle driver for them |
| `unmeasured` | The machine has no counter to read |

## Stop things from waking the laptop

See what may wake it:

```sh
lysctl power wakers
```

A mouse bumped in a bag wakes a closed laptop. To stop removable USB devices from
doing that on battery:

::: code-group

```nix [NixOS]
services.lys-power.usbWake = "battery";
```

```ini [Other systems]
# sudo systemctl edit lys-power
[Service]
Environment=LYS_POWER_USB_WAKE=battery
```

:::

The built-in keyboard and touchpad still wake it, and everything does on AC.

::: details When the embedded controller ends every sleep
Some machines wake about three seconds into every sleep because of the embedded
controller's own event line. On NixOS:

```nix
services.lys-power.maskEmbeddedControllerGpe = true;
```

It puts `acpi_mask_gpe=0x6E` on the kernel command line, and is off by default
because it makes reads from the controller slower.
[How it works](/power/how-it-works#wake-sources) says when it is the right switch.
:::

## Idle devices

On battery, Power powers down idle Wi-Fi, Bluetooth, disks, PCIe links, USB
devices and audio, and puts them back at full speed on AC. It never touches
keyboards, mice, USB audio, printers or modems.

```sh
lysctl power devices   # every knob, its value, and why it is managed or not
```

To save on AC as well, or to leave every device alone, set the policy to `always`
or `off`. A device that misbehaves goes on the deny list, as `lsusb` and
`lspci -nn` print it:

::: code-group

```nix [NixOS]
services.lys-power.devicePower = {
  policy = "always";
  deny = ["usb:046d:c52b" "pci:8086:a840"];
};
```

```ini [Other systems]
# sudo systemctl edit lys-power
[Service]
Environment=LYS_POWER_DEVICE_POLICY=always
Environment="LYS_POWER_DEVICE_DENY=usb:046d:c52b pci:8086:a840"
```

:::

While TLP, `auto-cpufreq` or `tuned` runs, Power leaves the devices to it. A value
you set by hand stays until the next plug or unplug.
[How it works](/power/how-it-works#device-power) lists every knob.
