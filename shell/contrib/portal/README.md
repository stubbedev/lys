# lys-shell xdg-desktop-portal backend

`lys-shell portal` is a backend of `xdg-desktop-portal`: file dialogs, screen sharing,
screenshots, notifications and more, for the apps of any Wayland compositor. It needs no
other portal beside it.

## Install

The packages and the Nix modules install it. On NixOS, `programs.lys-shell.enable` routes
every interface to it; elsewhere with home-manager:

```nix
programs.lys-shell.portal.enable = true;
```

By hand, from `shell/`:

```sh
sudo install -Dm644 resources/lys-shell.portal resources/lys-shell-lys-wm.portal \
  -t /usr/share/xdg-desktop-portal/portals
sudo install -Dm644 resources/org.freedesktop.impl.portal.desktop.lys.service \
  -t /usr/share/dbus-1/services
sudo install -Dm644 resources/xdg-desktop-portal-lys-shell.service \
  -t /usr/lib/systemd/user
sudo install -Dm644 resources/lys-shell-portals.conf -t /usr/share/xdg-desktop-portal
```

The service files start `/usr/bin/lys-shell`; change `Exec=` and `ExecStart=` when it is
elsewhere. Then start the session with `XDG_CURRENT_DESKTOP=lys-shell`, and check:

```sh
systemctl --user restart xdg-desktop-portal
busctl --user introspect org.freedesktop.impl.portal.desktop.lys /org/freedesktop/portal/desktop
```

The shell has to run too: it draws the dialogs.

## Try a dialog

```sh
lysctl portal show-dialog --help
lysctl portal show-dialog open-files
```

## Interfaces

| Interface | Needs |
| --- | --- |
| `ScreenCast` | `ext-image-copy-capture` or `wlr-screencopy`, and PipeWire |
| `Screenshot`, with the color picker | The same |
| `RemoteDesktop` | `wlr-virtual-pointer` and `virtual-keyboard`. Touch events are dropped |
| `Clipboard` | `wlr-data-control` |
| `GlobalShortcuts` | `xx_hotkey_v1` (lys-wm with `client_hotkeys`, Hyprland 0.57 and later), or `hyprland-global-shortcuts-v1` with the keys bound in Hyprland's config |
| `InputCapture` | lys-wm. Super+Escape gives the input back |
| `Inhibit` | systemd-logind |
| `Secret` | A Secret Service |
| `Access`, `Account`, `AppChooser`, `Background`, `DynamicLauncher`, `Email`, `FileChooser`, `Lockdown`, `Notification`, `Print`, `Settings`, `Usb`, `Wallpaper` | Any compositor |

A whole output is shared without a copy through the CPU where the compositor has dmabuf
screencopy and Vulkan imports it. Windows, regions and other machines go through shared
memory.
