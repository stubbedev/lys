# Install

On NixOS it is one option. On Ubuntu and Debian you build it with Nix and copy it
in place of Plymouth.

## NixOS

With the lys flake as an input ([NixOS](/install/nixos)), import its module:

```nix
{
  imports = [lys.nixosModules.lys-splash];
  boot.lys-splash.enable = true;
}
```

It needs the systemd initrd: set `boot.initrd.systemd.enable = true` where that is
not the default. It cannot be combined with `boot.plymouth.enable`.

| Option | Type | Default | Effect |
| --- | --- | --- | --- |
| `boot.lys-splash.enable` | bool | `false` | Use the splash. |
| `boot.lys-splash.package` | package | the flake's `lys-splash` | The package to run. |
| `boot.lys-splash.theme` | YAML attrs | `{}` | [How it looks](/splash/guide/configuration), written to `/etc/lys-splash/theme.yaml` in the initrd and the system. |

::: details What `enable` sets up
The binary, theme and units in the systemd initrd and the system, and the
[shutdown hook](/splash/guide/how-it-works#shutdown) in the system. It adds
`splash` to the kernel command line and silences the console under it: `quiet`,
`rd.systemd.show_status=auto`, `rd.udev.log_level=3` and
`boot.consoleLogLevel = 3` (a default).
:::

## Ubuntu and Debian

Build the package's `compat` output with Nix (on any machine) and copy it under
`/usr`:

```sh
nix build github:stubbedev/lys#lys-splash.compat
sudo apt-get remove plymouth
sudo cp -dRf result-compat/. /usr/
sudo systemctl enable lys-splash-start.service lys-splash-quit.service \
  lys-splash-quit-wait.service lys-splash-read-write.service \
  lys-splash-ask-password.path lys-splash-reboot.service \
  lys-splash-poweroff.service lys-splash-halt.service lys-splash-kexec.service
sudo update-initramfs -u
```

Add `splash` and `quiet` to the bootloader's
[kernel command line](#kernel-command-line), then reboot. cryptsetup's initramfs
scripts call `plymouth` and so ask through the splash.

::: details What the `compat` output holds
| Path in `compat` | Contents |
| --- | --- |
| `bin/lys-splash` | The binary |
| `bin/plymouth`, `sbin/plymouthd` | Symlinks to it that select the [role](/splash/guide/command-line) |
| `lib/systemd/system/` | The [units](/splash/guide/how-it-works#units), with `/usr` paths |
| `lib/systemd/system-shutdown/lys-splash-shutdown-hook` | A symlink to the binary that systemd-shutdown runs just before the reset, so a shutdown or reboot splash fades its status group out and ends on the logo |
| `share/initramfs-tools/` | The hook (copies the binary, the links and `/etc/lys-splash/theme.yaml` into the image) and the `init-premount`, `init-bottom` and `panic` scripts |
:::

## Check that it works

```sh
sudo lys-splash --ping
journalctl -b -u 'lys-splash*'
```

`--ping` exits 3 once the boot has finished, as no splash is running. A splash
started by a unit logs to the journal. One started by the initramfs-tools
script logs to `/dev/kmsg`: read it with `dmesg` or `journalctl -b -t
lys-splash`. The kernel rate-limits `/dev/kmsg`; boot with `printk.devkmsg=on`
to see all `--debug` output.

## Kernel command line

The splash runs when one of the "on" parameters is present and none of the "off"
ones, in any order.

| Parameter | Effect |
| --- | --- |
| `splash`, `splash=silent`, `rhgb` | On; one is required |
| `nosplash`, `splash=verbose`, `plymouth.enable=0` | Off |

When off, no Splash unit runs during boot or shutdown, and systemd's
console agent asks for passwords. The splash units also do not run in a
container.

The NixOS module adds `splash` and `quiet`; on other systems add them to the
bootloader's command line. The units and the initramfs-tools script apply the same
rule.
