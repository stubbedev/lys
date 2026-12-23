---
title: idle
outline: 2
---

<div v-pre>

# lysctl idle

Keeping the desktop awake while nobody uses it.

## status

Show whether the desktop is kept awake, for how long and by which apps. It changes nothing.

```sh
lysctl idle status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `awake` | boolean |
| `ends` | string, left out when empty |
| `duration_seconds` | integer |
| `holds` | array of objects |
| `holds[].id` | integer |
| `holds[].app` | string |
| `holds[].reason` | string |
| `remaining_seconds` | integer, left out when empty |

## on

Keep the desktop awake. It changes what can be changed back.

```sh
lysctl idle on [DURATION] [OPTION]...
```

The outputs do not dim, the session does not lock and the machine does not suspend because nobody uses it. While it is on already, it gets a new end.

| Argument | Meaning |
| --- | --- |
| `DURATION` | How long, as 90, 30m, 1h30m or forever, the stored duration when left out; a bare number is in minutes |

```sh
# keep it awake for an hour and a half
lysctl idle on 1h30m
# keep it awake until it is turned off
lysctl idle on forever
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `awake` | boolean |
| `duration_seconds` | integer or null, left out when empty |

## off

Stop keeping the desktop awake. It changes what can be changed back.

```sh
lysctl idle off [OPTION]...
```

An app that keeps it awake goes on doing so.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `awake` | boolean |
| `duration_seconds` | integer or null, left out when empty |

## toggle

Keep the desktop awake, or stop when it is kept awake already. It changes what can be changed back.

```sh
lysctl idle toggle [DURATION] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DURATION` | How long, as 90, 30m, 1h30m or forever, the stored duration when left out; a bare number is in minutes |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `awake` | boolean |
| `duration_seconds` | integer or null, left out when empty |

## duration

Print or set how long the desktop is kept awake unless told. It changes what can be changed back.

```sh
lysctl idle duration [DURATION] [OPTION]...
```

Without DURATION it is printed. Setting it starts the time over while the desktop is kept awake.

| Argument | Meaning |
| --- | --- |
| `DURATION` | The new duration, as 90, 30m, 1h30m or forever; a bare number is in minutes |

```sh
# keep it awake for 45 minutes from now on
lysctl idle duration 45m
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `duration_seconds` | integer |

## holds

List the apps that keep the desktop awake, and why. It changes nothing.

```sh
lysctl idle holds [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].app` | string |
| `[].reason` | string |

## watch

Print what keeps the desktop awake now, and whenever that changes. It changes nothing.

```sh
lysctl idle watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `awake` | boolean |
| `ends` | string, left out when empty |
| `duration_seconds` | integer |
| `holds` | array of objects |
| `holds[].id` | integer |
| `holds[].app` | string |
| `holds[].reason` | string |

</div>
