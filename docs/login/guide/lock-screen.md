# The lock screen

The lock screen covers every display until you type your password or touch the
fingerprint reader. If it ever crashes, the session stays locked.

<Shot name="login-lock" alt="The lock screen with the clock, the song that plays and the password field" />

## Lock now

Pick **Lock** in the power menu, or:

```sh
lysctl session lock
```

`loginctl lock-session` works too, for other programs that lock.

## Choose when it locks by itself

Settings' **Idle & Power** page sets the time, plugged in and on battery. In
Shell's config:

```yaml
idle:
  lock:
    ac: 10m
    battery: 3m
  lock-before-sleep: true
```

The other steps of idling are in [`idle`](/shell/config/idle).

## Change how it looks

Settings' **Login & Lock Screen** page, or the `login` section of
`~/.config/lys-shell/config.yaml`:

```yaml
login:
  background-mode: wallpaper
  blur: 30
  lock:
    show-media: false
```

The [login screen](/login/guide/configuration) has the background and clock keys;
the lock screen reads the same ones from your own config.

## Show the next event

**Next Event** on Settings' lock screen page, or:

```yaml
login:
  lock:
    next-event: time
```

`time` says when it starts, `time-and-title` also what it is called. It shows on
the day of the event, until it starts. An event marked private never shows its
title, and guests, notes and todos never show at all.

## Unlock without a password just after locking

```yaml
login:
  lock:
    grace-period-ms: 5000
```

<kbd>Enter</kbd> unlocks for the first five seconds.

## Turn the lock screen black after a while

```yaml
login:
  lock:
    blank-timeout-ms: 60000
```

Any key brings it back.

## Unlock with a fingerprint

Enrol a finger on Settings' **Users** page. The lock screen then takes the finger
or the password, whichever comes first.

- Typing, or clicking the fingerprint prompt, brings the password field back.
- A finger that does not match counts as a failed attempt.
- With the lid closed only the password unlocks.
- A fingerprint opens no keyring; a password does.

`login.lock.fingerprint: false` turns it off.

## Open the Bitwarden vault with it

If your master password is your login password, one unlock can open both:

```yaml
modules:
  bitwarden:
    unlock-with-session: true
```

The password is tried once per unlock. The keyring needs no setting: the password
you unlock with [opens it](/login/guide/sign-in#the-keyring).

## Use another locker

```yaml
login:
  lock:
    enabled: false
    external-confirms: true
```

Leave `external-confirms` out if the locker does not set logind's `LockedHint`.

## What it shows

- Clock and date.
- The track that plays, with play/pause and next. Only local cover art is drawn.
- The next event of [Calendar](/calendar/), if you ask for it. It is off, because
  everybody who passes your screen can read it.
- Battery charge, on machines with a battery.
- The keyboard layout, when there are several; click it or use the compositor's
  layout keys to switch.
- **Switch User**, when Login is the display manager and another account exists.
- The number of failed attempts.

## Configuration

| Key | Type | Default | Effect |
| --- | --- | --- | --- |
| `login.lock.enabled` | bool | `true` | Off makes `lys-login lock` exit 4 without locking, and `lysctl session lock` and `lys-lock` fail. The other triggers start no lock screen and leave them to another locker. |
| `login.lock.external-confirms` | bool | `false` | With `enabled` off: the other locker sets logind's `LockedHint` once it has locked, and Shell holds a sleep until it has, five seconds at most. Without it a sleep is not held for a lock. |
| `login.lock.lock-on-start` | bool | `false` | Lock as the session starts. |
| `login.lock.grace-period-ms` | uint | `0` | Pressing Enter within this time after locking unlocks without a password. |
| `login.lock.blank-timeout-ms` | uint | `0` | Blank the lock screen after this idle time; any key restores it. `0` never blanks. |
| `login.lock.pam-service` | string | `lys-shell` | [PAM service](/login/guide/pam#the-lock-screen-s-service) for the unlock. |
| `login.lock.show-media` | bool | `true` | Show the media track. |
| `login.lock.show-battery` | bool | `true` | Show the battery. |
| `login.lock.fingerprint` | bool | `true` | Use fprintd. |
| `login.lock.show-switch-user` | bool | `true` | Offer Switch User. |
| `login.lock.next-event` | string | `nothing` | `time` or `time-and-title`: what to say of the next event. |
| `login.max-attempts` | uint | `0` | Block input after this many failures; the session stays locked. `0` is unlimited. |
| `login.show-failed-attempts` | bool | `true` | Show the failure count. |

[How the lock screen works](/login/reference/lock-screen) covers the process
behind it.
