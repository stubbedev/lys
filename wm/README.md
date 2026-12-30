<p align="center">
  <img src="../docs/public/lys-wm.svg" width="160" alt="lys-wm">
</p>

<h1 align="center">lys-wm</h1>

<p align="center">
  The tiling Wayland compositor of <a href="../README.md">lys</a>, in pure Go (<code>CGO_ENABLED=0</code>).
</p>

<p align="center">
  <a href="https://stubbedev.github.io/lys/wm/">Documentation</a>
</p>

<p align="center">
  <img src="../docs/public/shots/wm-tiles.webp" width="640" alt="Two windows tiled side by side under the bar">
</p>

| | |
| --- | --- |
| Tiling | Splits and tab groups in the style of hy3, scrolling columns, floating windows, scratchpads, an overview, window rules |
| Look | Rounded corners, shadows, blur, spring animations, screen shaders |
| Displays | Fractional scaling, adaptive sync, HDR, mirroring, virtual displays, tearing for games |
| Hardware | DRM/KMS through logind, libinput, Mesa and NVIDIA (explicit sync), several GPUs |
| Programs | Wayland, X11 through Xwayland, sandboxed apps, input methods, screen capture |

Plugins, a scripting language in the config and VR are out of scope.

## Install

The manual's [install section](https://stubbedev.github.io/lys/install/) covers
NixOS (`lys.nixosModules.lys-wm`), the Debian, Ubuntu and Fedora packages and the
tarball. [lys-wm's install page](https://stubbedev.github.io/lys/wm/guide/install)
lists what each installs and needs.

## Use

Pick the `lys-wm` session in your display manager, or run `lys-wm` inside another
Wayland session to get a nested window. `SUPER + Return` runs `ghostty`,
`SUPER + Q` closes a window and `SUPER + SHIFT + E` leaves the session.

```sh
lysctl window list        # query a running lys-wm
lysctl workspace focus 3  # or control it
```

- [Getting started](https://stubbedev.github.io/lys/wm/guide/getting-started): default binds and a first config
- [Config](https://stubbedev.github.io/lys/wm/config): every key of `~/.config/lys-wm/config.yaml`
- [Contributing](https://stubbedev.github.io/lys/wm/guide/contributing): development setup
