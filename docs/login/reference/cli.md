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
| `--state PATH` | `$XDG_STATE_HOME/lys-greeter/last-session`, else `$HOME/.local/state/lys-greeter/last-session`; a variable that holds no absolute path counts as unset, and with neither the flag is required | Last-session file; other [state](/login/guide/configuration#where-it-is-stored) goes beside it. |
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

The display manager. Runs as root and starts the `lys-login` installed beside it.
Arguments after `--` are [`lys-login greet`'s](#lys-login-greet), with
`/var/lib/lys-greeter/last-session` as the default of `--state`. Without a session to
offer it does not start.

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
the running daemon to this build and these arguments, and prints the program it runs
then. Sessions and lock screens keep running. A login in progress has 10 seconds to
finish.

| Exit | Meaning |
| --- | --- |
| 0 | The new daemon took over. |
| 1 | The upgrade failed; the reason is printed and the old daemon keeps running. |
| 2 | Arguments the daemon would refuse. |

## lys-login lock

```text
lys-login lock [--standby]
```

Locks the session with `ext-session-lock-v1` and stays until you unlock. With
`--standby` it gets ready and locks when it reads the line `lock` on its standard
input; the Shell keeps one waiting, so that locking is instant.

| Line on stdout | Meaning |
| --- | --- |
| `locked` | The compositor confirmed the lock |
| `unlocking` | You unlocked; the session is still locked while the screen fades |
| `unlocked` | The session is unlocked |

| Exit | Meaning |
| --- | --- |
| 0 | Unlocked, or the standard input of a standby ended |
| 1 | Another failure |
| 2 | Bad arguments |
| 3 | Another `lys-login` holds the session locked |
| 4 | Not locked: `login.lock.enabled` is off, or the compositor refused |

## lysctl login

The same commands for your session, without `--config` and `--runtime`, which are
root's:

```sh
lysctl login apply-config greeter.yaml
lysctl login record-cursor
lysctl login check-pam lys-shell
lysctl login switch-user
```

| Exit | Meaning |
| --- | --- |
| 3 | No display manager runs; for `check-pam`, `lys-login` is not on the `PATH` |
| 4 | The change is invalid or not authorized, or you dismissed the prompt |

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

Moves `/etc/lys-shell/runtime.yaml` to
[its place](/login/guide/configuration#where-it-is-stored), as root, before greetd
starts. The NixOS module and `lys-login-daemon` do this themselves. A second run moves
nothing and succeeds.

## lys-login record-cursor

```text
lys-login record-cursor
```

Sends the session's cursor to the daemon and prints the file written. Exits 0
without recording when the session names no cursor. See
[Cursor](/login/guide/configuration#cursor).

## lys-login check-pam

```text
lys-login check-pam SERVICE
```

Tells whether the lock screen can unlock you through the PAM service `SERVICE`: it is a
file in `/etc/pam.d` or `/usr/lib/pam.d`, and its account stack accepts you. It asks
for no password and counts no failed attempt.

Exits 0 when it can, 1 with the reason when it cannot, and 2 on a usage error.

## lys-login switch-user

```text
lys-login switch-user
```

In a session started by the daemon: locks the running sessions and shows a
greeter on a free VT. Choosing a user who is logged in goes to that session's lock
screen.

## Internal modes

`lys-login-daemon worker` and `lys-login-daemon daemon-resume` are started by
`lys-login-daemon` itself, `lys-login vault-unlock` by the lock screen.

## Environment

| Variable | Effect |
| --- | --- |
| `LYS_UI_RENDERER` | `cpu` always draws on the CPU; `gpu` makes an unusable GPU an error; unset or `auto` picks. |
| `XCURSOR_THEME`, `XCURSOR_SIZE` | Last step of [cursor resolution](/login/guide/configuration#cursor). |
