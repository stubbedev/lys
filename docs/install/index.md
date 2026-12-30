# Install

Pick your system, follow its page, and log in to the `lys-wm` session.

| System | How |
| --- | --- |
| [NixOS](./nixos) | One flake input and `programs.lys.enable = true;` |
| [Debian and Ubuntu](./debian) | The `.deb` packages of the release |
| [Fedora](./fedora) | The `.rpm` packages of the release |
| [Other systems](./other) | Tarballs, home-manager on any distribution, or `go install` |

To look first, run the window manager in a window of the desktop you have, with
nothing installed:

```sh
nix run github:stubbedev/lys#lys-wm
```

After the first login, `SUPER + Return` opens a terminal, `SUPER + Space` the
launcher, and [Settings](/settings/guide/getting-started) changes the rest.

## The parts

Install all of them for the whole desktop, or only the ones you want next to
another desktop.

| App | Package | Role in the desktop | Needs |
| --- | --- | --- | --- |
| [Window manager](/wm/) | `lys-wm` | The compositor and the `lys-wm` session | |
| [Shell](/shell/) | `lys-shell` | Bar, notifications, launcher, wallpaper, dialogs and the desktop portal | lys-ctl, lys-calendar, lys-contacts, lys-notes, and any compositor with `wlr-layer-shell` |
| [CLI](/ctl/) | `lys-ctl` | `lysctl`, the command line of the desktop, which lys-shell's bar runs on a click | |
| [Login](/login/) | `lys-login` | Display manager, greeter and lock screen | lys-wm; lys-shell locks through it |
| [Settings](/settings/) | `lys-settings` | The settings window | lys-shell or lys-wm |
| [Viewer](/viewer/) | `lys-viewer` | Viewer for pictures, videos, music and documents, the default app for them | |
| [Files](/files/) | `lys-files` | File manager, the default app for folders | |
| [Polkit](/polkit/) | `lys-polkit` | Polkit authentication agent | lys-shell's dialogs |
| [Power](/power/) | `lys-power` | Adaptive battery charging and power profile switching | none; not beside power-profiles-daemon or tuned-ppd |
| [Secrets](/secrets/) | `lys-secrets` | Secret Service, unlocked at login | lys-shell's dialogs for prompts |
| [Accounts](/accounts/) | `lys-accounts` | The accounts of Mail, the calendars, the contacts and the todos | a Secret Service, such as lys-secrets, for passwords |
| [Calendar](/calendar/) | `lys-calendar` | Calendars, todos and reminders | lys-accounts |
| [Contacts](/contacts/) | `lys-contacts` | Contacts and address books | lys-accounts |
| [Notes](/notes/) | `lys-notes` | Notes in plain Markdown files | |
| [Agents](/agents/) | `lys-agents` | Coding agents, their sessions and tools | a model: a local Ollama or a provider's API key |
| [Mail](/mail/) | `lys-mail` | Mail service and mail client | lys-accounts |
| [Splash](/splash/) | `lys-splash` | Boot splash | a systemd initrd or initramfs-tools |

## Releases

Every app is released together under one version. Each `vX.Y.Z` tag on
[stubbedev/lys](https://github.com/stubbedev/lys/releases) has a
tarball of every app for x86_64 and aarch64, and Debian packages and RPMs of all
but Polkit and Splash. There is no
apt or dnf repository, so packages do not update themselves. The Nix flake
builds from source.
