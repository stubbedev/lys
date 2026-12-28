---
title: Getting started
---

# Getting started

The shell draws the bar, its dropdowns, notifications, the launcher and the wallpaper, and gives apps their file and screen share dialogs. It runs on any compositor with `wlr-layer-shell`; workspaces show on [lys-wm](/wm/), Hyprland, Niri, Mango and Sway.

<Shot name="shell-dashboard" alt="The dashboard open under the shell's bar" />

## Install

[Install](/install/) has the packages for your system, and [NixOS](/shell/guide/getting-started-nixos) the module options. To build it yourself, see [Build from source](#build-from-source).

## Start it

```sh
systemctl --user enable --now lys-shell.service
```

That starts the shell now and with every session. Without the service, start it from a terminal or from your compositor's autostart:

```sh
lysctl shell start    # in the background
lys-shell shell       # in the foreground, with its log in the terminal
```

Only one shell runs per session. `lysctl shell status`, `restart` and `stop` manage it.

## First steps

On lys-wm the keys are bound already. On another compositor, bind the commands.

| Do | Key on lys-wm | Command |
| --- | --- | --- |
| Open the [launcher](/shell/guide/launcher) | `SUPER + Space` | `lysctl launcher -show search` |
| Open the dashboard | `SUPER + A` | `lysctl bar dashboard` |
| Open Settings | Type `settings` in the launcher | `lys-settings` |
| Open a dropdown | Click a module in the bar | |
| Lock the screen | | `lysctl session lock` |

Then make it yours:

1. [Arrange the bar](/shell/guide/bars-and-layouts).
2. [Pick a theme](/shell/guide/themes) and [a wallpaper](/shell/guide/everyday#change-the-wallpaper).
3. Read [Everyday use](/shell/guide/everyday) for screenshots, do not disturb and the rest.

## Change a setting

Use the [Settings](/settings/) window, or write what you want to change in `~/.config/lys-shell/config.yaml`. It applies as you save:

```yaml
bar:
  location: bottom
modules:
  clock:
    format: "%H:%M"
```

Every key has a default, so the file holds only your changes. [Editing the config](/shell/guide/editing-config) goes on from here.

## Set up the lock screen

[lys-login](/login/) locks the screen and must be on the `PATH`. Try it with:

```sh
lysctl session lock
```

::: details On Hyprland
The lock runs as its own process and survives a restart of the shell. If it dies while the session is locked, the shell starts it again, which Hyprland allows only with `hl.config({ misc = { allow_session_lock_restore = true } })`.
:::

## Runtime dependencies

The packages pull in what they need. If you installed another way, install the services of the modules you use:

| Service | Used by |
| --- | --- |
| PipeWire (1.0 or newer) with WirePlumber and pipewire-pulse | Sound, the microphone, screen sharing |
| NetworkManager | Network, Wi-Fi and VPN |
| BlueZ | Bluetooth |
| [lys-power](/power/) | Power profiles |
| tzdata (`zone.tab`, `tzdata.zi`) | The night light's schedule, when it follows the sun without a place set |

::: code-group

```sh [Arch]
sudo pacman -S --needed vulkan-icd-loader libva intel-media-driver
sudo pacman -S --needed bluez bluez-utils networkmanager \
  pipewire wireplumber pipewire-pulse
sudo systemctl enable --now bluetooth NetworkManager
```

```sh [Debian / Ubuntu]
sudo apt install libvulkan1 libva2 libva-drm2 intel-media-va-driver mesa-va-drivers
sudo apt install dbus-user-session bluez network-manager \
  pipewire-pulse wireplumber
sudo systemctl enable --now bluetooth NetworkManager
```

```sh [Fedora]
sudo dnf install vulkan-loader libva intel-media-driver mesa-va-drivers
# Workstation ships these; Minimal and Server need them:
sudo dnf install pipewire-pulseaudio wireplumber NetworkManager bluez
```

:::

Two libraries are loaded when they are there:

| Library | Used for |
| --- | --- |
| Vulkan | Drawing on the GPU, zero-copy screen sharing and the screen recorder. Without it, drawing and screen sharing use the CPU |
| VA-API | The screen recorder on GPUs whose Vulkan driver encodes no video (Intel Xe2) |

The recorder needs a GPU that encodes H.264 through one of them; otherwise it says why it cannot record.

## Build from source

You need Go. `go.mod` names the version, and any `go` from 1.21 on downloads that toolchain itself. The binaries use no cgo.

```sh
git clone https://github.com/stubbedev/lys
cd lys
CGO_ENABLED=0 go build -o dist/ ./shell/cmd/... ./ctl/cmd/lysctl
CGO_ENABLED=0 GOEXPERIMENT=nogreenteagc go build -o dist/ ./desktop/cmd/lys-docthumb
sudo install -Dm755 dist/lys-shell dist/lys-lock dist/lysctl -t /usr/local/bin
sudo install -Dm755 dist/lys-docthumb -t /usr/local/libexec/lys-shell
lysctl icon setup
```

- `lysctl` must be on the `PATH`: the bar's clicks run it. The Debian and Fedora packages require its package, lys-ctl.
- `lys-docthumb` draws the thumbnails of documents. The shell looks for it next to its own binary and in `<prefix>/libexec/lys-shell/`; without it documents keep their icon.
- `lysctl icon setup` copies the bundled icons into `~/.local/share/lys-shell/icons`. The packages install them for the whole system instead, along with the systemd user units and the portal and D-Bus files.
