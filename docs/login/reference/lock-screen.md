# How the lock screen works

`lys-login lock` locks the session with `ext-session-lock-v1`, one surface per
output, and exits on unlock. If the process dies the compositor keeps the session
locked. The lock is its own process, so it survives a shell restart; Shell runs
`lys-login` from the `PATH` and restarts it if it dies while the session is locked.
For what you can set, see [The lock screen](/login/guide/lock-screen).

## Triggers

Shell starts the lock for:

- logind's Lock signal (`loginctl lock-session`, idle daemons);
- `lysctl session lock`;
- `login.lock.lock-on-start`;
- a lock already held when the shell starts.

It reports state to logind with `SetLockedHint` and unlocks by password or on
logind's Unlock signal.

## Fingerprint

With fprintd and an enrolled finger, the lock verifies a fingerprint alongside the
password; a match unlocks. While the reader listens, a fingerprint prompt stands
in for the password field: typing, or clicking it, brings the field back for the
rest of that lock, the first character typed included, and the reader keeps
listening. Typing a password stops the reader. A
non-matching finger counts as a failed attempt. A fingerprint unlock opens no
keyring. While logind reports the lid closed the reader is left alone and the
password alone unlocks; opening the lid starts verifying again.

## Keyring and vault

The verified password opens the login collection of Secrets, else a running
gnome-keyring. Under autologin this is where the keyring is first opened.

With `modules.bitwarden.unlock-with-session` the password is also tried once per
unlock on the Bitwarden vault, through a helper process that reads it from a pipe.
The battery's charge comes from the kernel.

## Interface with Shell

`lys-login lock` locks at once. lys-desktop's `shell/lockclient` is the other
side; `cmd/lys-login/lock_test.go` tests the contract against the binary.
`lysctl session lock`, `lys-lock` and the MCP tool `session_lock` answer once `locked` came or another `lys-login`
turns out to hold the session (exit 3), and fail when the process ends before
that line.

A lock that has to start its process first shows nothing for as long as that
takes, so Shell keeps one waiting: `lys-login lock --standby` connects to
the compositor, loads its fonts and theme and makes its background, logs
`lock: standing by`, and then waits on its stdin. The line `lock` there locks
the session, and from then on it is a lock like any other; its stdin is read
no more, so the shell that started it may restart. A stdin that ends before
that line ends the standby with exit 0 and nothing locked. A standby takes
neither the one-lock-per-session guard nor the fingerprint reader until it is
told to lock. Shell starts the next one when a lock ends, starts one again
(three times a minute at most) when one dies waiting, and does not use one
made under a config that has changed since: that lock starts a process the
old way, and the standby after it is made under the new config. A background
made for outputs that have changed since is made again at the lock. While it waits
the standby holds no pixels of a background its cache keeps, only the cached file,
open, and reads it at the lock. One it cannot read is made again, and where that
fails too, or the disk does not answer within two seconds, the lock shows the color.

| Signal | Meaning |
| --- | --- |
| `locked` on stdout | The compositor confirmed the lock. It comes again when a lock asked for during `unlocking` kept it. |
| `unlocking` on stdout | The user unlocked, and the prompts hide. The session is still locked. |
| `unlocked` on stdout | The compositor has unlocked the session, and another lock can be started; the process ends once it has cleaned up. |
| Exit 0 | Unlocked. |
| Exit 1 | Other failure. |
| Exit 2 | Given an argument. |
| Exit 3 | Another `lys-login` already holds this session locked. |
| Exit 4 | The lock never took: `login.lock.enabled` is off, or the compositor lacks or refused the protocol. |

During a [display manager upgrade](/login/reference/architecture#upgrading-in-place) a
lock screen that is up keeps running on its old build until it unlocks.
