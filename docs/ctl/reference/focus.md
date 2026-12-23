---
title: focus
outline: 2
---

<div v-pre>

# lysctl focus

Focus sessions: do-not-disturb with a profile's apps hidden, for a while.

## status

Show the Focus session that runs and how long it has left. It changes nothing.

```sh
lysctl focus status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `running` | boolean |
| `profile` | string, left out when empty |
| `started` | string, left out when empty |
| `ends` | string, left out when empty |
| `remaining_minutes` | integer, left out when empty |

## list

List the profiles a session can be started with. It changes nothing.

```sh
lysctl focus list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].default` | boolean |

## start

Start a Focus session. It changes what can be changed back.

```sh
lysctl focus start [PROFILE] [OPTION]...
```

Do-not-disturb is on and the windows of the profile's blocked apps are hidden until the session ends. It takes the place of one that runs.

| Argument | Meaning |
| --- | --- |
| `PROFILE` | The profile, the first one when left out |

| Option | Meaning |
| --- | --- |
| `-f, --for STRING` | How long, as 45m or 1h30m; 25m unless given |
| `-u, --until STRING` | End at a time of day, as 17:30, instead |

```sh
# start one with the first profile for 25m
lysctl focus start
# start one of the profile Deep Work for an hour and a half
lysctl focus start 'Deep Work' --for 1h30m
# start one that ends at noon
lysctl focus start --until 12:00
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `running` | boolean |
| `profile` | string, left out when empty |
| `started` | string, left out when empty |
| `ends` | string, left out when empty |

## stop

End the Focus session that runs. It changes what can be changed back.

```sh
lysctl focus stop [OPTION]...
```

It succeeds, and says so, when none runs.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `stopped` | boolean |

## watch

Print the Focus session that runs now, and whenever one starts or ends. It changes nothing.

```sh
lysctl focus watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `running` | boolean |
| `profile` | string, left out when empty |
| `started` | string, left out when empty |
| `ends` | string, left out when empty |

</div>
