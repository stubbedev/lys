# Install

[Install](/install/) sets up the whole desktop. This page is for the window
manager alone.

After installing, pick the `lys-wm` session at the login screen and take the
[first steps](./getting-started).

## NixOS

Import `lys.nixosModules.lys-wm` ([NixOS](/install/nixos) adds the flake) and
turn it on:

```nix
programs.lys-wm.enable = true;
```

| Option | Default | Effect |
| --- | --- | --- |
| `programs.lys-wm.enable` | `false` | Install lys-wm, register the session, the user unit and portal config, set the login limits and enable the NixOS Wayland session defaults (polkit, portals) |
| `programs.lys-wm.package` | the flake's build | The lys-wm package |
| `programs.lys-wm.terminalPackage` | `pkgs.ghostty` | The terminal installed with the session, which `SUPER + Return` runs; `null` for none |
| `programs.lys-wm.clients` | `{}` | User units of the session's clients and the packages they run, restarted onto a new build only once the session runs the new lys-wm; lys-shell's modules fill it in |

GPU drivers come from `/run/opengl-driver`. The module does not include
[lys-shell](/shell/guide/getting-started#install), which the portals need.

A switch to another `lys-wm` moves the running session to it, and your windows
stay: [Upgrading in place](./upgrade#following-the-system).

::: details Keep PipeWire's X11 bell
The module turns the bell off, because it keeps Xwayland running in every session.
To keep it:

```nix
services.pipewire.extraConfig.pipewire."90-lys-no-x11-bell" = { };
```
:::

## home-manager on another distribution

```nix
programs.lys-wm.enable = true;   # with lys.homeModules.lys-wm imported
```

It installs `lys-wm` and `ghostty`, and takes the same `package` option. The
display manager, portals, login limits and GPU drivers stay the host's: point the
display manager at `lys-wm --systemd --holder` yourself.
`programs.ghostty.enable = false` leaves the terminal out.

::: details What else the module sets up
- `lys-wm-session.target`, which is also home-manager's `wayland.systemd.target`.
- `lys-wm-upgrade.service`, which [moves a running session](./upgrade#following-the-system)
  to the new `lys-wm`.
- `~/.config/pipewire/pipewire.conf.d/90-lys-no-x11-bell.conf`, which turns
  PipeWire's X11 bell off.
- `~/.profile`, which reads `home.sessionVariables`.
:::

### Write the config with home-manager

This works on NixOS too, when home-manager runs there:

```nix
programs.lys-wm.settings = {
  gaps.inner = 6;
  binds = [
    { chord = "SUPER + Return"; action = "exec ghostty"; }
  ];
};
```

| Option | Default | Effect |
| --- | --- | --- |
| `programs.lys-wm.settings` | `{}` | Written to `$XDG_CONFIG_HOME/lys-wm/config.yaml`. Empty leaves the file unmanaged. |

It is the whole [config](/wm/config), so without `binds` there are no keys. An
unknown key or a bad action fails the build, with the error of `lys-wm` itself. A
switch reloads the running session.

A refused reload fails the switch. A session that still runs another `lys-wm`
is skipped and reads the config when it upgrades or at the next login.

[NixOS](/install/nixos#packages-only) shows how to try lys-wm nested with
`nix run`, without installing it.

## Debian and Ubuntu

```sh
sudo apt install ./lys-wm_<version>_amd64.deb    # _arm64.deb on aarch64
```

- Depends: `libgbm1`, `libinput10`, `libvulkan1`, `shared-mime-info`,
  `xkb-data`.
- Recommends: `xwayland`, `xdg-desktop-portal`, `lys-shell`, `ghostty` or
  `foot`, `mesa-vulkan-drivers`.

Take `lys-shell` from the same
[release](https://github.com/stubbedev/lys/releases/latest). It is the session's
only portal backend: without it, no portal answers.

## Fedora

```sh
sudo dnf install ./lys-wm-<version>-1.fc<release>.x86_64.rpm    # .aarch64.rpm on aarch64
```

- Requires: `mesa-libgbm`, `libinput`, `vulkan-loader`, `shared-mime-info`,
  `xkeyboard-config`.
- Recommends: `xorg-x11-server-Xwayland`, `xdg-desktop-portal`, `lys-shell`,
  `ghostty` or `foot`, `mesa-vulkan-drivers`.

As on Debian, take `lys-shell` from the same release: it is the only portal backend.

## Tarball

`<arch>` is `x86_64` or `aarch64`:

```sh
tar xzf lys-wm-<version>-<arch>-linux.tar.gz
cd lys-wm-<version>-<arch>-linux
sudo install -m 0755 lys-wm /usr/bin/
sudo install -Dm 0644 lys-wm-session.target /usr/lib/systemd/user/lys-wm-session.target
sudo install -Dm 0644 lys-wm-portals.conf /usr/share/xdg-desktop-portal/lys-wm-portals.conf
sudo install -Dm 0644 lys-wm.desktop /usr/share/wayland-sessions/lys-wm.desktop
sudo install -Dm 0644 90-lys-wm.conf /etc/security/limits.d/90-lys-wm.conf
```

The binaries need glibc and these libraries. An environment variable names
another one, on every install.

| Dependency | Default | Override |
| --- | --- | --- |
| Vulkan | `libvulkan.so.1` | `LYS_LIBVULKAN` |
| GBM (scanout buffers) | `libgbm.so.1` | `LYS_WM_LIBGBM` |
| libinput | `libinput.so.10` | `LYS_WM_LIBINPUT` |
| xkeyboard-config | `/usr/share/X11/xkb` | `XKB_CONFIG_ROOT` |
| Tab font | Inter Regular, built in | `tabs.font` in the config |
| Xwayland | `Xwayland` on `PATH` | `LYS_WM_XWAYLAND` |

## Check it

```sh
lys-wm -backend none     # unknown backend "none" (available: drm, nested, headless)
```

It exits 1, which shows the binary loads. Then
[start a session](./getting-started).

## What an install holds

- `lys-wm`
- the `lys-wm` session of the login screen, `lys-wm --systemd --holder`
- the user unit `lys-wm-session.target`
- `lys-wm-portals.conf`, the [portal routing](/wm/config#session)
- login limits (`rtprio 1`, `nice -10`), so that drawing keeps its priority

`lysctl` is in the lys-ctl package: the Nix modules install it, and the Debian and
Fedora packages recommend it.

## xdg-open

The Debian and Fedora packages bring lys's own `xdg-open`, which opens a file with
your default app and shows the app chooser where there is none. It is
`/usr/libexec/lys/bin/xdg-open`, first on the session's `PATH`; the
distribution's stays in place.

```sh
command -v xdg-open     # /usr/libexec/lys/bin/xdg-open
```

A login shell whose profile sets `PATH` anew, as Debian's `/etc/profile` does,
finds the distribution's. The tarball and home-manager keep the distribution's
too, and on NixOS nixpkgs' `xdg-open` asks the portal.
