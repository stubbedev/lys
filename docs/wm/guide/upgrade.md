# Upgrading in place

A new version of `lys-wm` can take over the running session, without logging out.
Windows, workspaces, layout and programs stay.

## Upgrade

```sh
lysctl compositor upgrade "$(command -v lys-wm)"
```

It prints the new process ID, the binary, and how many clients and windows were
kept. If the session already runs that file, nothing happens. The new version
reads the config again.

On NixOS and with home-manager the session
[follows the system](#following-the-system) by itself.

::: warning
This is tested on virtio-gpu in a virtual machine. On other graphics cards, NVIDIA
especially, try it when losing the session is acceptable.
:::

## Start with `--holder`

An upgrade needs a session that runs with `--holder`. The `lys-wm` session of the
login screen does. If you start it another way, add the option and log in again:

```sh
lys-wm --systemd --holder
```

## When it is refused {#what-refuses-an-upgrade}

The command prints why, changes nothing and exits with status 4:

| Reason | Do |
| --- | --- |
| The session is locked, or another console is showing | Unlock it, or switch back |
| A drag is under way | Drop it |
| A virtual display from `lysctl output create` exists | `lysctl output remove <name>` |
| A sandboxed app runs, such as a Flatpak, or a portal's file chooser is open | Close it |
| An app uses `wl_shell` | Close it |
| A window's drawing or an X11 copy is unfinished after 5 seconds | Try again |

An upgrade that was tried and failed exits with status 1. The session stays on
the old version.

## Following the system

The NixOS and home-manager modules add the user unit `lys-wm-upgrade.service`. It
runs when a switch brings another `lys-wm`, then restarts the
[Shell](/shell/) on its new version.

If the upgrade does not succeed, both stay on the old version and a red notice on
every display says why. Fix the reason and try again, or log out and in:

```sh
journalctl --user -u lys-wm-upgrade
systemctl --user restart lys-wm-upgrade
lysctl compositor dismiss-notice          # hide the notice
```

## What you notice

- Popups and menus close.
- Screen shares and recordings stop. Start them again.
- Changes made with `wlr-randr` or `lysctl output` are gone, as after a reload.
- Night-light tools of other desktops and input methods connect again.
- The clipboard, X11 programs and tray icons stay.
