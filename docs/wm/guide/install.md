# Install

[Install](/install/) sets up the whole desktop. This page is for the window
manager alone, and for what its packages, tarball and Nix modules hold and need.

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

Set `programs.lys-wm.terminalPackage = null` to leave out `ghostty`. lys-shell, which the
portal config prefers, is not included. GPU drivers come from
`/run/opengl-driver`.

A switch to a generation with another `lys-wm` moves the running session to it,
and your windows stay; see
[Upgrading in place](./upgrade#following-the-system).

::: details What else the module sets up
The user unit `lys-wm-upgrade.service` runs with the session. A switch to a
generation with another lys-wm restarts it, and it
[upgrades the session in place](./upgrade#following-the-system) to that
lys-wm. Your windows and clients stay. lys-shell, through
`programs.lys-wm.clients`, restarts on its new build only after that. If the
upgrade is refused, a red notice on every output says why, and the shell stays
on the build that matches the running compositor.

The module also turns off PipeWire's X11 bell
(`services.pipewire.extraConfig.pipewire."90-lys-no-x11-bell"`, setting
`module.x11.bell = false`). With the bell on, PipeWire connects to the X
display at login, which starts Xwayland in every session and keeps it running
for good, even where no X11 program ever runs. Set
`services.pipewire.extraConfig.pipewire."90-lys-no-x11-bell" = { };` to keep
the bell; Xwayland then moves with the session on every upgrade.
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
- It links `lys-wm-session.target` into `~/.config/systemd/user`, and makes it
  home-manager's `wayland.systemd.target` (a default), so the session's services
  bind to the `lys-wm` session.
- It adds `lys-wm-upgrade.service`, which moves a running session to the `lys-wm`
  of each new generation, as on NixOS.
- It turns off PipeWire's X11 bell for the same reason as on NixOS, with
  `~/.config/pipewire/pipewire.conf.d/90-lys-no-x11-bell.conf`.
- It writes `~/.profile` to read `home.sessionVariables`, which the display
  manager's login shell runs before the session. With `programs.bash.enable`,
  bash's own `~/.profile` does that instead.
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

::: details How the switch reloads
The file is built with `lys-wm --check-config`. A switch that changes it runs
`lysctl compositor reload` for every socket in `$XDG_RUNTIME_DIR/lys-wm`, after
`lys-wm-upgrade.service` has moved the session to the new `lys-wm`, and prints what
each reload did not apply. A reload that is refused fails the switch.

Only a session whose `lysctl compositor binary` is the file of the package the
config was checked against is reloaded. One that still runs another `lys-wm`,
because its upgrade was refused, is skipped with a line naming its socket: it
takes the config when it upgrades or at the next login.
:::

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

`lys-shell` is not in the distribution archive; it is in the same
[release](https://github.com/stubbedev/lys/releases/latest). It is the
session's only portal backend: without it, no portal answers.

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

The tarball holds the binaries, session file, user unit, portal config,
limits file and licences, and the [xdg-open](#xdg-open) helper and
`lys-session`, which this install leaves out. `<arch>` is `x86_64` or `aarch64`:

```sh
tar xzf lys-wm-<version>-<arch>-linux.tar.gz
cd lys-wm-<version>-<arch>-linux
sudo install -m 0755 lys-wm /usr/bin/
sudo install -Dm 0644 lys-wm-session.target /usr/lib/systemd/user/lys-wm-session.target
sudo install -Dm 0644 lys-wm-portals.conf /usr/share/xdg-desktop-portal/lys-wm-portals.conf
sudo install -Dm 0644 lys-wm.desktop /usr/share/wayland-sessions/lys-wm.desktop
sudo install -Dm 0644 90-lys-wm.conf /etc/security/limits.d/90-lys-wm.conf
```

The binaries need the glibc loader (`/lib64/ld-linux-x86-64.so.2` or
`/lib/ld-linux-aarch64.so.1`) and these runtime dependencies. The overrides
work on every install.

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
- the `lys-wm` display manager session (`lys-wm --systemd --holder`; the Debian and
  Fedora packages start it through `lys-session`, see [xdg-open](#xdg-open))
- the `lys-wm-session.target` systemd user unit
- `lys-wm-portals.conf`, the [portal routing](/wm/config#session)
- login limits (`rtprio 1`, `nice -10`) so the compositor thread can run
  with real-time priority

`lysctl`, which queries and drives a running lys-wm, is in the lys-ctl package:
the Nix modules install it, and the Debian and Fedora packages recommend it.

## xdg-open

xdg-utils' `xdg-open` knows no lys desktop, so it opens with its own generic
rules: a Markdown file typed by libmagic as plain text, only the first
`[Default Applications]` entry, never lys-shell's app chooser. The Debian and
Fedora packages ship lys's own `xdg-open` at `/usr/libexec/lys/bin/xdg-open`
and leave the distribution's in place: the session file starts the compositor
as `/usr/libexec/lys/lys-session lys-wm --systemd --holder`, and `lys-session` puts
`/usr/libexec/lys/bin` first on `PATH`. lys-wm hands that `PATH` to the
systemd user manager and D-Bus activation, so every app the session starts
finds lys's `xdg-open` first. A login shell whose profile sets `PATH` anew,
as Debian's `/etc/profile` does, drops it.

It takes xdg-utils' command line (one file or URL; `--help`, `--manual`,
`--version`) and exit statuses (0 success, 1 syntax, 2 a missing file, 3 no
OpenURI portal, 4 the action failed). It opens with the app the mime-apps lists
name the default, as every lys app does, and asks the OpenURI portal, whose
lys-shell backend shows the app chooser, for a type no app is the default for.

On NixOS the lys-shell module sets `xdg.portal.xdgOpenUsePortal`, so nixpkgs'
`xdg-open` asks the portal for everything; the tarball and home-manager
installs keep the distribution's `xdg-open`.
