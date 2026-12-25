# Upgrading in place

A session started with `--holder` can move to a new lys-wm binary without
logging out:

```sh
lysctl compositor upgrade "$(command -v lys-wm)"
```

If the session already runs that file, under any path, nothing happens and the
command says so.

## Enabling it

The `lys-wm` display manager session starts `lys-wm --systemd --holder`. A
session started another way needs `--holder` added to its command, then a new
login:

```sh
lys-wm --systemd --holder
```

Without it lys-wm is one process that talks to logind itself, and
`lysctl compositor upgrade` is refused. The feature is tested on virtio-gpu in a VM;
on other GPUs, NVIDIA especially, try it when losing the session is
acceptable.

Under `--holder` each session has two processes: the holder, which keeps the
logind session and is never replaced, and the compositor. `lysctl compositor upgrade`
reports the new compositor's pid.

## What happens

Windows, workspaces, layout and clients stay. The new binary reads the config,
so this also applies config changes the old binary could not read. On
success `lysctl compositor upgrade` prints the new pid, binary, and the clients and
windows kept, and exits 0.

When the upgrade is refused before anything moves (a client that cannot be
kept, a locked session, another handover format or holder protocol, a session
started without `--holder`), the command prints why and exits 4. On any other
failure the session stays on the old binary, unchanged, and the command prints
why and exits 1. The new binary must use the same handover format and holder
protocol, accept the config, rebuild every client and present a frame before
the old one lets go.

Outputs keep their mode unless the config changes it; changes made with
`wlr-randr` since the last reload are lost, as on a reload.

## Following the system

The NixOS and home-manager modules add the user unit `lys-wm-upgrade.service`.
It is wanted by `lys-wm-session.target` and runs

```sh
lysctl compositor upgrade --notice <the package>/bin/lys-wm
```

At login this changes nothing. The unit names the package's store path, so a
switch to a generation with another lys-wm changes the unit and restarts it,
and the session moves to that lys-wm.

The session's clients follow the compositor. `programs.lys-wm.clients` maps
their user units to the packages they run; lys-shell's modules add its shell
and portal units there and stop the switch from restarting them itself. A
change to any of those packages also restarts `lys-wm-upgrade.service`. Once
the session runs the new lys-wm, the unit restarts each client whose process
does not run the package its unit names. The shell keeps drawing through the
handover and comes back on the new build after it, so the shell and the
compositor come from the same generation.

When the upgrade is refused or fails, the session stays on its lys-wm and its
clients stay on the build that goes with it, and the reason is in the unit's
journal (`journalctl --user -u lys-wm-upgrade`). A refusal changed nothing
and is expected, so `lysctl` exits with status 4, which the unit counts as
success and the switch passes; only an upgrade that was tried and failed
fails the unit and the switch. A red notice on every output says which lys-wm
did not take over and why, until `dismissconfignotice` hides it.
Fix the reason and run `systemctl --user restart lys-wm-upgrade`, or log out
and in, to move to the new lys-wm.

X11 clients and their windows move with the session like Wayland clients:
Xwayland and every X11 client stay, whether or not it holds a window, and
each X11 window keeps its workspace, position, size, fullscreen, focus and
urgency. A docked XEmbed tray icon keeps its container and stays clickable.

## What clients see

Only things a compositor may do at any time:

- Popups and menus close.
- Wayland clipboard and primary selection sources stay, including a source that owns a selection, so Wayland and X11 clients keep pasting from it. X11 selection owners stay and their selections remain available to Wayland and X11 clients.
- Keyboard and pointer focus leave and return.
- Screen captures and screencasts stop; a screencast must be restarted. Gamma
  and output power controls fail, so night-light tools reapply.
- Foreign-toplevel and workspace handles close and reappear; taskbars see
  every window close and reopen in one update.
- Input methods are told they are unavailable and must bind again; client
  hotkeys are revoked and focus grabs cleared.
- Tablets and tablet tools are removed and re-added.
- A window may briefly show its last committed frame.

## What refuses an upgrade

Each reason is reported and nothing changes:

- The session is locked.
- A drag is in progress, between Wayland clients too, or between X11 and Wayland.
- The session is not on the active VT.
- Any virtual output created with `lysctl output create` exists.
- A client exports or imports a window across clients (xdg-foreign, as portal
  file choosers do while open), holds a sandbox listener or runs inside a
  sandbox (security-context), or uses `wl_shell`.
- A surface commit is still pending after 5 seconds, e.g. on a GPU fence that
  never signals.
- A selection transfer between X11 and Wayland is still under way after 5
  seconds.

Xwayland never refuses an upgrade. With no X11 client connected the upgrade
stops it first, and the next X11 client starts a new one. Otherwise the same
Xwayland and its clients move to the new lys-wm, which becomes its window
manager and keeps their windows where they were; a window an X11 client maps
while the session moves is managed by the new lys-wm. A selection transfer in
flight waits for it to finish before the session moves. lys-wm also stops
Xwayland on its own 10 to 20 seconds after the last X11 client went, so an X11
program that has quit leaves nothing behind.
