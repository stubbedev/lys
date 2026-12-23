---
title: session
outline: 2
---

<div v-pre>

# lysctl session

Locking the session, logging out, and suspending or turning off the machine.

## lock

Lock the session, and return once it is locked. It changes what can be changed back.

```sh
lysctl session lock [OPTION]...
```

It fails, and the session is not locked, while login.lock.enabled is off or when the compositor refuses the lock.

With `--json` it prints an empty object.

## logout

Log out of the session. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl session logout [OPTION]...
```

lys-wm exits when it runs. Otherwise logind ends the session of the caller, or the graphical one when the caller has none.

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

## suspend

Suspend the machine, or hibernate it. It changes what can be changed back.

```sh
lysctl session suspend [HOW] [OPTION]...
```

auto suspends, and hibernates later where logind allows that without asking. The way the idle policy and the power menu sleep is idle.suspend-action.

| Argument | Meaning |
| --- | --- |
| `HOW` | How to sleep (auto, suspend, hibernate, hybrid-sleep, suspend-then-hibernate) (auto when left out) |

```sh
# write the memory to disk and turn off
lysctl session suspend hibernate
```

With `--json` it prints an empty object.

## reboot

Restart the machine. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl session reboot [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

## shutdown

Turn the machine off. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl session shutdown [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

</div>
