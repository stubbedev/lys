# How it works

The processes behind the login screen, and what passes between them. The lock
screen has [a page of its own](/login/reference/lock-screen).

```text
lys-login-daemon run → worker (greeter session) → lys-wm kiosk → lys-login greet
                     → worker (your login)      → your compositor
```

The daemon never authenticates or opens a session itself. Each greeter and each
login runs in a worker (`lys-login-daemon worker`, root) that holds the PAM transaction
for its lifetime and leads the logind session `pam_systemd` registers. A worker
stays on one OS thread, as PAM keeps per-thread state.

The daemon and the workers stay up as long as the machine and the sessions, so
they are a program of their own, `lys-login-daemon`, which links none of the
screens; `lys-login` draws those.

## Processes

| Process | Runs as | Job |
| --- | --- | --- |
| `lys-login-daemon run` | root | Owns the VTs and sockets, starts workers, keeps one session per user on its own VT, and a greeter when asked for or when no session runs. |
| `lys-login-daemon worker greeter` | root | Opens the greeter account's session and runs the compositor in it. |
| `lys-wm` (kiosk config) | `lys-greeter` | Shows the greeter, with no binds or borders. |
| `lys-login greet --hand-over` | `lys-greeter` | The login screen; speaks the greetd protocol to the daemon. |
| `lys-login-daemon worker session` | root, one per attempt | Authenticates, opens and runs the session, stops it on SIGTERM. Holds `session.<vt>.lock` in the runtime directory while running, so a restarted daemon waits for it instead of starting a greeter on top. |
| Your compositor | you | The session. |

The greeter speaks the same protocol under greetd (on `GREETD_SOCK`); under the
daemon the socket is reachable only by the greeter account.

## A login

1. Before each greeter the daemon activates the VT, opens every DRM card it does
   not hold (without becoming DRM master), writes `kiosk.yaml` with the cursor,
   keyboard and accessibility settings, and starts the greeter's worker. The
   greeter tells the daemon on `splash.sock` when its first frame is on screen;
   one that is not on screen 30 s after it starts is logged as a warning
   (`journalctl -u lys-login -p warning`). When Splash handed the screen
   over, that first frame is the splash's last one drawn again, and the login
   screen fades in over it ([Taking over from the splash](#taking-over-from-the-splash)).
2. Each login attempt is a new connection. The daemon starts a session worker
   over a socket pair and relays PAM prompts and answers as JSON lines. The
   worker also verifies the user's fingerprint with fprintd and reports what the
   reader does; the daemon passes that to the greeter as a `fingerprint`
   response beside the greetd ones. A match withdraws the password prompt: the
   daemon answers it with the success at once, and drops the answer the greeter
   may still send ([Fingerprint](#a-fingerprint-login)).
3. A wrong password ends that worker; the greeter shows PAM's reason and starts
   the next attempt.
4. On success the greeter saves the session and username, hides the prompt,
   waits for that frame to be presented (at most 2 s) and asks to start.
5. The daemon stops the greeter's worker: compositor first, then the process
   group, killed after 5 s. The held DRM cards keep the last greeter frame on
   screen until the session's compositor takes over ([From the greeter to the
   session](#from-the-greeter-to-the-session)).
6. The worker opens the PAM session and runs the command as the user, in its own
   session with the VT as controlling terminal, through `/bin/sh` sourcing
   `/etc/profile` and `~/.profile`. logind sees type `wayland` or `x11`, class
   `user`.
7. When the session ends the worker closes the PAM session. The daemon switches
   to another running session, or shows the greeter. It removes the X display locks
   (`/tmp/.X<n>-lock`) and sockets (`/tmp/.X11-unix/X<n>`) the session left
   behind: only those owned by the session's user whose lock names a process that
   no longer runs, so the next greeter or session can take the display.

### A greeter that fails

A greeter that fails is started again after 2 seconds. A greeter that fails
within 30 seconds of its start waits twice as long each time (2, 4, 8, 16
seconds); after 5 such failures in a row it is started every 5 minutes, and the
VT shows why, with the last lines the greeter and its compositor wrote. A
greeter that runs cleanly resets the count. The unit restarts if the daemon
exits.

### A fingerprint login

As soon as a user is known (remembered, picked, or typed and confirmed with
Enter) the greeter starts the login, and the session worker asks fprintd over the
system bus to verify that user's finger while the greeter waits for the password.

- **Password first**: the worker stops the scan and answers the first prompt of
  `lys-login` with the typed password. A wrong
  password is refused at once; the greeter starts listening again.
- **Fingerprint first**: the worker withdraws the password prompt, so no
  `lys-login` transaction starts, and logs the user in through
  `lys-login-fingerprint`:
  `pam_nologin`, `pam_systemd_loadkey`, then `pam_permit`, with the account,
  session and password stacks of `lys-login`. Only the worker, as root and after
  fprintd reported a match, opens that service.
- **No match**: the greeter says so and keeps listening, and the password still
  logs in.

`pam_fprintd` must not be in `lys-login`: it blocks the password until it times
out. With `login.greeter.fingerprint: false` the worker never asks fprintd. While
logind reports the lid closed, the password alone logs in. Under greetd, greetd's
own service decides.

### Autologin

`--autologin USER` logs USER in through `lys-login-autologin`. If it fails the
greeter shows. The worker then reads the `cryptsetup` key that
systemd-cryptsetup left in the kernel keyring at boot and hands it to the
[keyring](#the-keyring) like a typed password. The unit runs with
`KeyringMode=inherit` to see that key. A fingerprint login does the same.

With no key there (no LUKS, TPM unlock, initramfs-tools' cryptroot) or a
passphrase the keyring rejects, the worker logs it and the keyring stays locked
until the lock screen opens it.

## Taking over from the splash

[Splash](/splash/guide/how-it-works#hand-over-to-a-display-manager) fades
its status group out before it lets go of the screen and records what its last
frame shows in `/run/lys-splash/last-frame.json`: the background colour, the logo's colour, which
logo (lys's or the firmware's BGRT logo), whether its theme asks for
`reduced-motion`, and every output's name, size and scale. The greeter reads the
record when it starts, while the splash still runs; the splash removes it when
it exits.

The greeter's first frame is that picture drawn again: the background, and the
logo at the position the splash computed, from the same grid in
`desktop/splashframe` and at the scale the splash used on that output, not the
compositor's. The greeter finds its output's entry by connector name: it asks
to be fullscreen on the first output the compositor lists, and once the
compositor reports the output the window is on (`wl_surface.enter`) it draws
that output's entry instead, so two outputs of the same size at different
scales each get their own picture. Every output's cover gets the same first
frame from its own entry. The firmware's logo comes from
`/sys/firmware/acpi/bgrt`, as the splash read it. Once a surface's first frame
is presented, the login screen (on the greeter's window) or the background (on
a cover) fades in over it for the lock screen's enter duration
(`animations.lock`), and the picture underneath is dropped when the fade ends.
With `reduced-motion` in the splash's theme, or `animations.enabled: false`,
every surface replaces the picture in one cut. A cover for an output plugged in
later, or one whose size the splash never drew, shows the splash's nearest
picture scaled and joins the dissolve already under way at the progress the
others are at, so no output cuts while another dissolves.

Without a record (no Splash, or a greeter started again after a session)
the greeter starts as before. A record it cannot read, a firmware logo no
longer in the BGRT table, or a record with nothing drawable in it is logged
(`greeter: starting without the splash's last frame` or `greeter: the first
frame is the splash's background without its logo`, naming the output); the
greeter then starts without the picture or shows the splash's background alone
under the fade. The greeter logs where it put the logo (`greeter: the first
frame on <output> takes over the splash's: the logo at ...`).

## From the greeter to the session

When the greeter's logind session ends, logind switches its VT back to text
mode, and the kernel answers a switch to text mode by putting its framebuffer
console on screen with a modeset, even over a DRM master: the screen would go
black between the greeter's last frame and the session's first. So before the
daemon stops the greeter's compositor for a login, it unbinds the framebuffer
console from the VTs (`/sys/class/vtconsole`); the switch to text mode then
draws nothing, and the frame the greeter's `lys-wm` leaves on screen stays until
the session's compositor replaces it. `lys-wm` takes that frame over without a
modeset and fades from it to the desktop
([Inheriting a splash](/wm/architecture#gpu)).

A kernel that boots quietly defers the framebuffer console until a VT has text
to show (`fbcon: Deferring console take-over`), so at the first login there may
be none to unbind, and it would take over in the gap. The daemon has it take
over first, by showing a character on the greeter's VT for an instant: while
the greeter's compositor is the DRM master, the console cannot set a mode and
nothing of it reaches the screen. It waits for the kernel to bind the console
before it unbinds it, and says so: `dm: the framebuffer console took over the
VTs`.

Before it makes way the greeter records the screen it leaves in
`/run/lys-login/handover/greeter-frame.json`, through the same
`desktop/splashframe` package the splash uses: its whole screen per output as a
PNG beside the record, and when it wrote it. Only the greeter's own frame is
unlike the splash's - a splash frame is a colour and a logo a reader can draw
again, a greeter's is its screen, so it carries the picture. The record is the
fallback for an output that lost the greeter's framebuffer: the session's
compositor reads it only when such an output comes up, or when the inherited
framebuffer cannot be read, and holds and dissolves from the picture as it
would have from the framebuffer. An output that still shows the greeter's own
framebuffer never reads it. A record is this login's when it was written no
more than 30 s before the session started: the greeter writes before it gives
up the seat, so every real frame precedes the compositor it is for. A missing,
stale, wrong-sized or unreadable record gives the desktop on the first frame,
and with animations off no record is read - the hand-over never delays a
login. Either way `lys-wm` logs one line per output: that it "fades its desktop
in over the frame handed to it", naming the frame, or that it "shows its
desktop at once" and why.

The frame's directory is the greeter user's, 0755: the greeter runs
unprivileged and the session's own user reads what it leaves. The session
cannot remove it and does not try; the next login replaces it, and the 30 s
rule is what keeps a later session from taking it for its own.

The greeter shows the night light its config schedules
(`modules.nightlight` with `auto-schedule`, the keys Shell reads): it
follows the same schedule with the same strength, through the same compositor
protocol, and has no toggle, so a config without a schedule tints nothing. The
tint comes in over the greeter's own fade, since the splash under it is not
tinted. When the greeter makes way its compositor leaves the tint on the
outputs, the session's compositor keeps it through the frame it takes over,
and the session's night light then sets what it wants
([A colour transform across a hand-over](/wm/architecture#gpu)); with
the same config on both sides nothing changes colour at a login. The lock
screen is a surface of the session, under the session's night light like
everything else on its outputs.

The daemon binds the console again once any plane on a held card shows another
framebuffer than the greeter left, which only a DRM master can commit; when the
session ends; when the daemon stops; or 30 s after the login, whichever comes
first. The daemon logs each step (`dm: unbound the framebuffer console`, `dm:
bound the framebuffer console ... again: <why>`).

## Switching users

`lysctl login switch-user` and the lock screen's Switch User ask the daemon on
`switch.sock` for a greeter. The daemon locks the running sessions through logind
(`LockSession`), finds a free VT (`VT_OPENQRY`), holds it so logind spawns no
getty, and starts a greeter there. A new login gets its own VT.

Choosing a user whose session runs authenticates nobody: the daemon stops the
greeter, frees its VT and activates that session (`ActivateSession`), whose lock
screen is the gate. When a session ends its VT is freed and the daemon switches
to the previously used session, or the greeter. Stopping the daemon ends every
session.

## The keyring

Once the session starts, its worker hands the login password to the keyring from
a thread running with the user's uid and groups: the Secrets control socket,
else gnome-keyring's (`$GNOME_KEYRING_CONTROL/control`, else
`$XDG_RUNTIME_DIR/keyring/control`).

If neither answers, the worker connects to the session bus
(`$DBUS_SESSION_BUS_ADDRESS`, else `$XDG_RUNTIME_DIR/bus`) and activates
`dev.stubbe.lys.Vault1`, then `org.freedesktop.secrets`, then `org.gnome.keyring`,
stopping at the first that starts or already runs. It keeps trying for up to a
minute without delaying the login, then clears the password. The password never
crosses D-Bus, argv or the environment.

A refusal or a missing keyring is reported to the daemon, which logs one line
with journald priority warning (`journalctl -u lys-login -p warning`; a plain
`warning:` line without systemd):

| Found | Outcome |
| --- | --- |
| Secrets, gnome-keyring | Unlocked, or the refusal logged. |
| Another Secret Service provider (KeePassXC, KWallet) | Warning naming it, unless its default collection is already unlocked. |
| KWallet without the Secret Service API | Warning, unless its wallet is open. |
| No provider | Warning with the activation error. |
| No session bus | Warning with the address tried. |

A session whose bus address only its own process tree knows (e.g.
`dbus-run-session`) cannot be reached; a keyring that session starts itself
still gets the password within the minute.

KWallet accepts no password from outside. Put `pam_kwallet` in the service's PAM
stack; the worker runs that stack and finds the wallet open.

## What the greeter reads

### Config files

The greeter reads `/etc/lys-shell/config.yaml` (`--config` overrides), then the
[changes made from a session](#changes-from-a-session),
`/var/lib/lys-login/greeter/runtime.yaml` (`--runtime` of `apply-config`). It runs
as an account that cannot read your home. A config it cannot load is logged and
the defaults are used.

### Changes from a session

`lysctl login apply-config` writes
[login keys](/login/guide/configuration#change-the-login-screen-from-your-session)
to `/var/lib/lys-login/greeter/runtime.yaml`, leaving `config.yaml` and other
tables in the overlay untouched. It is state, not configuration, so it lives
under `/var/lib/lys-login`, which `programs.lys.persistence` lists for the
Login display manager. A background image is copied beside the overlay as
`greeter-background<ext>`.

- **Under `lys-login-daemon`**: root and the user whose session the daemon runs
  may, through `/run/lys-login/apply.sock`. Anyone else is asked by polkit for the
  action `dev.stubbe.lys.login.apply-config` (administrator authentication by
  default, kept for a while in an active session). The daemon checks the change
  before it asks, so an invalid one is refused without a prompt. The
  **Apply to login screen** button in Settings sends the change to this
  socket itself and says whether it was invalid, not authorized, or the
  authentication was dismissed.
- **Under greetd or without a session**: there is no daemon to ask. Root writes
  directly (`sudo lys-login apply-config`, `--config PATH` for another system
  config, `--runtime PATH` for another overlay).

An overlay an earlier version wrote to `/etc/lys-shell/runtime.yaml` is moved
there, with the background Login copied beside it, by the display manager
when it starts or an upgrade resumes it, and by root's `apply-config` before it
writes. A move that cannot be done leaves the old file in place and fails: the
daemon does not start, an upgrade rolls back, and `apply-config` exits 1. Until
it is moved, the greeter reports the old file and does not apply it.

Under greetd, `lys-login migrate-greeter`, run as root before greetd starts, makes
that move; the NixOS module's `lys-login-migrate-greeter.service` runs it.

### The cursor

With `login.greeter.match-cursor: false` the greeter shows
`login.greeter.cursor-theme` and `cursor-size`, an empty theme leaving
`XCURSOR_THEME`'s. With `match-cursor: true`, the default, it shows the cursor of
the last user to log in, or the only user, and the two keys apply only where
nothing below names one. Theme and size are resolved separately, first match
wins:

1. **The session's record.** `lysctl login record-cursor` sends `XCURSOR_THEME` and
   `XCURSOR_SIZE` (or `HYPRCURSOR_SIZE`) over `/run/lys-login/cursor.sock`. The
   daemon accepts it only from the user whose session it runs and stores it in
   `/var/lib/lys-login/cursor/<uid>`. Shell runs it at startup; under other
   sessions run it from the compositor's autostart. Not available under greetd.
2. **That user's dotfiles**, if the greeter account can enter the home
   (`chmod o+x "$HOME"`): the remembered session's compositor (niri's `cursor`
   block, sway's `seat … xcursor_theme`), then `XCURSOR_THEME` and
   `XCURSOR_SIZE` in `~/.config/environment.d/*.conf`, the files every systemd
   user session starts with, which is where a Hyprland user sets the cursor,
   then the other compositor's configuration, then GTK `settings.ini` and
   `~/.icons/default/index.theme`. An `environment.d` file the greeter cannot
   parse (a line that is no `KEY=VALUE`, a size that is no positive number, a
   cursor value referencing another variable) is logged with its path, and
   `environment.d` then yields nothing.
3. **`XCURSOR_THEME` and `XCURSOR_SIZE`** in the environment, then `cursor-theme` and `cursor-size`.

The cursor goes into the greeter's `lys-wm` kiosk config, under the daemon and
under greetd's `lys-login kiosk` alike. The theme
must be installed system-wide, where the greeter account can read it; otherwise
`lys-wm` draws its built-in arrow.

Under `displayManager = "greetd"` the NixOS module passes the system's
`XCURSOR_THEME` and `XCURSOR_SIZE` (`environment.sessionVariables`, then
`environment.variables`) with `XCURSOR_PATH=/run/current-system/sw/share/icons`
to `lys-login kiosk`. On other greetd setups set these in the greetd command.

### The keyboard layout

On each greeter start the daemon, or
`lys-login kiosk` under greetd, reads `X11Layout`, `X11Model`, `X11Variant` and `X11Options` from
systemd-localed (2 s timeout), else `/etc/X11/xorg.conf.d/00-keyboard.conf`, else
`XKBLAYOUT`, `XKBMODEL`, `XKBVARIANT`, `XKBOPTIONS` in `/etc/vconsole.conf`, and
writes it to the kiosk config as `input.keyboard`. A layout `lys-wm` cannot compile is logged
and `lys-wm`'s US default is used.

### State

Kept beside the `--state` file (`/var/lib/lys-greeter/`, mode `0700`, owned by
`lys-greeter`, or `greeter` under greetd):

| File | Holds |
| --- | --- |
| `last-session` (the `--state` file) | Last session id |
| `last-user` | Last username |
| `last-layout/<user>` | Each user's keyboard layout |
| `accessibility` | Accessibility choices |
| `cache/` | The greeter's `XDG_CACHE_HOME` |

## The kiosk under greetd

```text
greetd → lys-login kiosk → lys-wm → lys-login greet → (login) → your session
```

`lys-login kiosk` writes the display manager's `lys-wm` kiosk config (no binds,
no borders or animations, the system keyboard layout, the greeter's cursor) to
`$XDG_RUNTIME_DIR/kiosk.yaml` and becomes `lys-wm` with it, the greeter as its
one program. It first waits, up to 10 s, until the greeter account may open
every device udev tags `uaccess` on its seat (`XDG_SEAT`, else `seat0`):
logind grants those through ACLs only after it marks the session active, and
a `lys-wm` started before the grant misses a device it opens once, such as
lavapipe's `/dev/udmabuf`. A device still closed after 10 s ends
`lys-login kiosk` with an error naming it, and greetd starts the greeter again.

## Logging in before the network

systemd lets nobody log in, the greeter included, before
`systemd-user-sessions.service`, and starts that after `network.target`. With
`greeter.enable` the NixOS module installs the unit without that ordering, so the
login screen does not wait for the network. This holds for every login on the
machine: a console login no longer waits for the network either.

At shutdown the order stays as it was: `lys-login-network-hold.service` keeps the
network until all sessions have ended. What else the unit waits for, such as
remote file systems and Home Manager's activation, the login screen waits for too.
The .deb and .rpm packages cannot replace systemd's unit, so there the login
screen still waits.

## Upgrading in place

`lys-login-daemon upgrade`, run from a new build, asks the daemon on `upgrade.sock` to
become that build. The daemon `execve`s it: the pid, systemd's main pid and the
children stay.

| What | During an upgrade |
| --- | --- |
| Running sessions | Keep running. |
| Each session's worker | Stays on its build until the session ends (a PAM handle cannot cross an exec); the new daemon follows it. |
| A lock screen that is up | Keeps running its build until it unlocks, and still opens Secrets. |
| The next lock screen | The new build, once it is `lys-login` on the PATH. |
| The next greeter and login | The new build and arguments. |
| A greeter that is up | Replaced by the new build's. A login in progress gets 10 s to finish, then is cancelled. |
| VT and DRM cards | The held cards pass through the exec; the console never takes the screen back. |
| Sockets | Listening sockets pass through the exec; queued requests are answered. |

State goes over in a memfd: versioned JSON with the descriptors, each session's
worker, VT, user, logind session and channel, and unread channel data. A build
that does not know the version or a worker's protocol refuses it.

An upgrade can fail at three points, each leaving the old daemon running:

1. **Before the exec**: the new build runs `lys-login-daemon daemon-resume --check`
   (10 s limit), checking the state, arguments, greeter account, compositor,
   `lys-login` and libpam. Nothing has changed yet.
2. **The exec**: the call returns an error and the daemon continues.
3. **After the exec**: a new build that cannot take over, or panics, re-executes
   the old program from a descriptor it was handed (valid even if the package
   manager replaced the file), which resumes and reports the reason.

The reply travels on the same connection through the exec, so exit 0 means the
new daemon is running. A new build that dies outright after passing its check
is restarted by systemd like any crash.

## Sockets and files

| Path | Access | Purpose |
| --- | --- | --- |
| `/run/lys-login/greeter.sock` | Greeter account (`0600`) | greetd protocol. |
| `/run/lys-login/apply.sock` | Root, users with a running session, others through polkit | [`apply-config`](/login/guide/configuration#change-the-login-screen-from-your-session). |
| `/run/lys-login/cursor.sock` | Users with a running session | [`record-cursor`](#the-cursor). |
| `/run/lys-login/splash.sock` | Root, greeter account | Greeter's first frame: quits Splash, and tells the daemon the greeter is on screen. |
| `/run/lys-login/upgrade.sock` | Root | [`upgrade`](/login/reference/cli#lys-login-daemon-upgrade). |
| `/run/lys-login/switch.sock` | Root, users with a running session | [`switch-user`](/login/reference/cli#lys-login-switch-user). |
| `/run/lys-login/kiosk.yaml` | Read by the greeter account | Generated `lys-wm` config. |
| `/run/lys-login/autologin.done` | Root | Marks the boot's autologin as done. |
| `/var/lib/lys-greeter/` | Greeter account (`0700`) | [Greeter state](#state). |
| `/var/lib/lys-login/cursor/<uid>` | World-readable, written by the daemon | Cursor records. |
| `/etc/lys-shell/config.yaml` | Read by the greeter | System config. |
| `/var/lib/lys-login/greeter/runtime.yaml` | Written by `apply-config` and the daemon's apply socket, read by the greeter | Overlay on the system config, with its background beside it. |

All sockets except `greeter.sock` are mode `0666`; the daemon checks the peer's
uid on every request and replies to a refusal with its reason.
