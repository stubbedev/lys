# Command line

You rarely type these: the display manager's unit and the shell run them. From
your session, use [`lysctl login`](/ctl/reference/login).

| Command | What it is |
| --- | --- |
| [`lys-login-daemon run`](#lys-login-daemon-run) | The display manager, a root service on a VT. |
| [`lys-login-daemon upgrade`](#lys-login-daemon-upgrade) | Moves the running daemon to a new build in place. |
| [`lys-login greet`](#lys-login-greet) | The greeter, under `lys-login-daemon` or under greetd. |
| [`lys-login kiosk`](#lys-login-kiosk) | greetd's greeter command. |
| [`lys-login lock`](#lys-login-lock) | The session lock, started by Shell. |
| [`lysctl login`](#lysctl-login) | `apply-config`, `record-cursor`, `check-pam` and `switch-user` from your session. |

`lys-login` has the last four too, for root under greetd and for a system without
`lysctl`.

## lys-login greet

```text
lys-login greet [--config PATH] [--sessions DIR]... [--no-sessions] [--xsessions DIR]... [--no-xsessions] [--state PATH] [--env KEY=VAL]... [--system-account NAME]... [--hand-over] [-- <session argv...>]
```

| Flag | Default | Effect |
| --- | --- | --- |
| `--config PATH` | `/etc/lys-shell/config.yaml` | Shell config to theme from. |
| `--sessions DIR` | `wayland-sessions` in each `$XDG_DATA_DIRS` directory: `/usr/local/share/wayland-sessions`, `/usr/share/wayland-sessions` when it names none | Wayland session directory. Repeatable; replaces the defaults. |
| `--xsessions DIR` | `xsessions` in each `$XDG_DATA_DIRS` directory: `/usr/local/share/xsessions`, `/usr/share/xsessions` when it names none | X11 session directory, started through `startx`. Repeatable; replaces the defaults. |
| `--no-sessions` | | Offer no Wayland session from a directory. Contradicts `--sessions`. |
| `--no-xsessions` | | Offer no X11 session. Contradicts `--xsessions`. |
| `--state PATH` | `$XDG_STATE_HOME/lys-greeter/last-session`, else `$HOME/.local/state/lys-greeter/last-session`; a variable that holds no absolute path counts as unset, and with neither the flag is required | Last-session file; other [state](/login/reference/architecture#state) goes beside it. |
| `--env KEY=VAL` | | Extra session environment, applied after the `XDG_SESSION_TYPE` derived from the session kind. Repeatable. |
| `--system-account NAME` | | Leave `NAME` out of the user list; it still logs in by typing its name. Repeatable. The daemon passes one for each account `/var/lib/AccountsService/users/NAME` marks `SystemAccount=true`. |
| `--hand-over` | off | Set by the daemon: after a login, keep showing the background until the daemon stops the compositor. Without it the greeter exits so greetd can start the session. |
| `-- <argv...>` | | Fallback session offered as "Custom" (type `wayland`). |

Every `PATH` and `DIR` is absolute. Exits 2 on a malformed command line or when
there is no session to offer.

## lys-login kiosk

```text
lys-login kiosk [--compositor PATH] [-- <greet args...>]
```

Writes the kiosk config and becomes `lys-wm` with it, hosting `lys-login greet`:
[under greetd](/login/install/other#greeter-under-greetd). `--compositor` defaults
to `lys-wm`.

## lys-login-daemon run

```text
lys-login-daemon run [--vt N] [--service NAME] [--greeter-user NAME] [--compositor PATH] [--runtime-dir DIR] [--splash PATH] [--autologin USER [--autologin-session ID]] [-- <greet args...>]
```

The display manager, a program of its own that starts the `lys-login` installed
beside it as the greeter. Runs as root. Arguments after `--` are `lys-login greet`'s; an empty session list
stops it at startup. The daemon resolves what they leave unsaid once, in its own
environment, and starts the greeter with every flag given: the session
directories default to those of the daemon's `$XDG_DATA_DIRS`, and `--state` to
`/var/lib/lys-greeter/last-session`, whatever the daemon's own home is.

| Flag | Default | Effect |
| --- | --- | --- |
| `--vt N` | `1` | Virtual terminal. |
| `--service NAME` | `lys-login` | [PAM service](/login/guide/pam) of a password login; a [fingerprint login](/login/guide/sign-in#log-in-with-a-fingerprint) goes through `lys-login-fingerprint`. |
| `--greeter-user NAME` | `lys-greeter` | Account the greeter runs as. |
| `--compositor PATH` | `lys-wm` | The greeter's compositor. |
| `--runtime-dir DIR` | `/run/lys-login` | Sockets and kiosk config. |
| `--splash PATH` | | Splash, quit with `--retain-splash` once the greeter's first frame is presented. |
| `--autologin USER` | | Log USER in once per boot via `lys-login-autologin` ([Autologin](/login/guide/sign-in#autologin)). |
| `--autologin-session ID` | last session, else first | Session to autologin into (a session file's name, `-x11` suffix for X11). An unknown ID, or this flag without `--autologin`, stops the daemon at startup. |

The packaged unit's `ExecStart` and `ExecReload` both use
`LYS_LOGIN_DAEMON_ARGS`:

```text
--vt 1 --service lys-login --greeter-user lys-greeter --compositor /usr/bin/lys-wm --splash /usr/bin/lys-splash -- --config /etc/lys-shell/config.yaml --state /var/lib/lys-greeter/last-session
```

## lys-login-daemon upgrade

```text
lys-login-daemon upgrade [-- <run args...>]
```

Run as root from the new build, normally by `systemctl reload lys-login`. Moves
the running daemon to this build and these arguments
([Upgrading in place](/login/reference/architecture#upgrading-in-place)) and prints the
program it now runs.

| Exit | Meaning |
| --- | --- |
| 0 | The new daemon took over. |
| 1 | The upgrade failed; the reason is printed and the old daemon keeps running. |
| 2 | Arguments the daemon would refuse. |

## lys-login lock

```text
lys-login lock [--standby]
```

Locks the session; with `--standby`, prepares the lock and waits for the line
`lock` on its stdin before it does. Output, exit codes and the standby:
[How the lock screen works](/login/reference/lock-screen#interface-with-shell).

## lysctl login

`lysctl login apply-config FILE`, `record-cursor`, `check-pam SERVICE` and
`switch-user` do from a session what the four commands of `lys-login` below do.
They exit 3 when no display manager runs (for `check-pam`, when `lys-login` is
not on the `PATH`), and 4 when the change is invalid, not authorized or its
authentication was dismissed. `apply-config` has no `--config` and `--runtime`,
which are root's.

## lys-login apply-config

```text
lys-login apply-config [--config PATH] [--runtime PATH] <STAGED.yaml>
```

Changes the login screen and prints the file written. `--config` (the system
config an old overlay is moved from) and `--runtime` (the overlay written) are
root-only.
See [Configuration](/login/guide/configuration#change-the-login-screen-from-your-session).

## lys-login migrate-greeter

```text
lys-login migrate-greeter [--config PATH] [--runtime PATH]
```

Moves an overlay an earlier version wrote beside the system config to the current
place, as root, before greetd starts. A second run moves nothing and succeeds. See
[Changes from a session](/login/reference/architecture#changes-from-a-session).

## lys-login record-cursor

```text
lys-login record-cursor
```

Sends the session's cursor to the daemon and prints the file written. Exits 0
without recording when the session names no cursor. See
[Configuration](/login/reference/architecture#the-cursor).

## lys-login check-pam

```text
lys-login check-pam SERVICE
```

Tells whether the lock can unlock you through the PAM service `SERVICE`,
without asking for a password: the service is a file in `/etc/pam.d` or
`/usr/lib/pam.d`, and its account stack accepts you. It authenticates nothing,
so no failed attempt is counted. Exits 0 when it can, 1 with the reason when it
cannot, and 2 on a usage error. Settings runs it before it saves
`login.lock.pam-service`.

## lys-login switch-user

```text
lys-login switch-user
```

In a session started by the daemon: locks the running sessions and shows a
greeter on a free VT. See [Switching users](/login/reference/architecture#switching-users).

## Internal modes

`lys-login-daemon worker` and `lys-login-daemon daemon-resume` are started by
`lys-login-daemon` itself, `lys-login vault-unlock` by the lock screen.

## Environment

| Variable | Effect |
| --- | --- |
| `LYS_UI_RENDERER` | `cpu` always draws on the CPU; `gpu` makes an unusable GPU an error; unset or `auto` picks. |
| `XCURSOR_THEME`, `XCURSOR_SIZE` | Last step of [cursor resolution](/login/reference/architecture#the-cursor). |
