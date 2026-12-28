# Install on Debian, Ubuntu and Fedora

Each [release](https://github.com/stubbedev/lys/releases/latest) carries `.deb`
(amd64, arm64) and `.rpm` (x86_64, aarch64) packages. Install Login with the
window manager and, optionally, [Secrets](/secrets/), from the same release.

## Install

::: code-group

```sh [Debian, Ubuntu]
sudo apt install ./lys-login_<version>_amd64.deb ./lys-wm_<version>_amd64.deb
```

```sh [Fedora]
sudo dnf install ./lys-login-<version>-*.x86_64.rpm ./lys-wm-<version>-*.x86_64.rpm
```

:::

On ARM the names end in `_arm64.deb` and `.aarch64.rpm`.

## Enable

```sh
sudo systemctl disable gdm   # or your current display manager
sudo systemctl enable lys-login
```

Then reboot. It starts with `graphical.target`; on a system that boots to
`multi-user.target` also run `sudo systemctl set-default graphical.target`.

To go back, disable `lys-login` and enable the old display manager.

## Change it

- The login screen reads `/etc/lys-shell/config.yaml`, which the package does not
  create: [Change the login screen](/login/guide/configuration).
- [Autologin](/login/guide/sign-in#autologin) and the daemon's other
  [arguments](/login/reference/cli#lys-login-daemon-run) go in
  `LYS_LOGIN_DAEMON_ARGS`, with `sudo systemctl edit lys-login`.
- The lock screen works as installed, through the PAM service `lys-shell`.

## On a virtual machine

`lys-wm` renders with Vulkan. On a card without a Vulkan driver, such as a VM's
virtio-gpu, put this line in `/etc/environment`:

```sh
LYS_WM_RENDERER=lavapipe
```

[Rendering without a GPU](/login/install/other#rendering-without-a-gpu) has more,
Debian 13's Mesa included.

## Upgrades

Upgrading the package reloads a running `lys-login.service`, which
[upgrades the daemon in place](/login/reference/architecture#upgrading-in-place)
and leaves your session alone. If that fails the old daemon keeps running, the
package still installs and prints a notice; the reason is in
`journalctl -u lys-login`. Try again with:

```sh
sudo systemctl reload lys-login
```

## With the boot splash

With [Splash](/splash/) installed at `/usr/bin/lys-splash`, the login screen fades
in over the splash's logo with no blank frame between them. Without it, those
steps are skipped
([how](/login/reference/architecture#taking-over-from-the-splash)).

## What it installs

- `/usr/bin/lys-login`, the screens, and `/usr/bin/lys-login-daemon`, the display
  manager;
- `lys-login.service`: the daemon on VT 1 with `/usr/bin/lys-wm`,
  `Alias=display-manager.service`, installed but not enabled;
- the `lys-greeter` system user (sysusers.d) and `/var/lib/lys-greeter`
  (tmpfiles.d);
- the [PAM services](/login/guide/pam) `lys-login`, `lys-login-autologin`,
  `lys-login-fingerprint` and `lys-shell`;
- the polkit action `dev.stubbe.lys.login.apply-config`, for
  [changes from your session](/login/guide/configuration#change-the-login-screen-from-your-session).

On Fedora with SELinux enabled, both programs are labelled `xdm_exec_t`;
the labels are removed on uninstall.

| | Debian, Ubuntu | Fedora |
| --- | --- | --- |
| Depends | `libpam0g`, `libpam-systemd`, `xkb-data`, `systemd` | `pam`, `xkeyboard-config`, `systemd`, `policycoreutils` |
| Recommends | `lys-wm`, `lys-secrets`, `polkitd`, `libvulkan1`, `mesa-vulkan-drivers` | `lys-wm`, `lys-secrets`, `polkit`, `vulkan-loader`, `mesa-vulkan-drivers` |

The packages cannot replace systemd's unit that lets users log in, so the login
screen waits for the network here
([why](/login/reference/architecture#logging-in-before-the-network)).
