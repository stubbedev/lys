---
title: power
outline: 2
---

<div v-pre>

# lysctl power

The power profile, the battery's charge, energy use and sleep.

## status

Show the profile, the charge, the power drawn, what is paused and the last sleep. It changes nothing.

```sh
lysctl power status [OPTION]...
```

A part that lys-power runs without, as on a machine without the hardware, is off.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `profile` | string, left out when empty |
| `charge` | object or null, left out when empty |
| `charge.limit_percent` | integer |
| `charge.resume_percent` | integer |
| `charge.reason` | string |
| `charge.full_by` | string, left out when empty |
| `charge.dock` | string |
| `energy` | object or null, left out when empty |
| `energy.covered_seconds` | number |
| `energy.measured_by` | string |
| `energy.watts` | number or null, left out when empty |
| `energy.apps` | array of objects |
| `energy.apps[].command` | string |
| `energy.apps[].unit` | string |
| `energy.apps[].pids` | array of integers |
| `energy.apps[].watts` | number or null, left out when empty |
| `energy.apps[].cpu_percent` | number |
| `energy.apps[].gpu_percent` | number |
| `energy.apps[].wakeups_per_second` | number |
| `energy.apps[].impact_percent` | number |
| `energy.panels` | array of objects |
| `energy.panels[].device` | string |
| `energy.panels[].mode` | string |
| `energy.panels[].refreshed_percent` | number |
| `paused` | array of objects |
| `paused[].name` | string |
| `paused[].scope` | string |
| `paused[].status` | string |
| `paused[].error` | string, left out when empty |
| `last_sleep` | object or null, left out when empty |
| `last_sleep.slept` | string |
| `last_sleep.woke` | string |
| `last_sleep.depth` | string |
| `last_sleep.deep_percent` | number or null, left out when empty |
| `last_sleep.substates` | array of strings |
| `last_sleep.drain_milliwatts` | integer or null, left out when empty |
| `last_sleep.blockers` | array of strings |
| `last_sleep.wake` | string |
| `last_sleep.woken_by` | array of strings |
| `last_sleep.hibernated_seconds` | number |
| `off` | array of strings |

## profile

Print or switch the power profile. It changes what can be changed back.

```sh
lysctl power profile [PROFILE] [OPTION]...
```

Without PROFILE the active one is printed.

| Argument | Meaning |
| --- | --- |
| `PROFILE` | The profile to switch to (power-saver, balanced, performance, next) |

```sh
# step to the next one, from the most frugal to the fastest
lysctl power profile next
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `profile` | string |

## limit

Print or set the charge the battery stops at. It changes what can be changed back.

```sh
lysctl power limit [PERCENT] [OPTION]...
```

Without PERCENT the limit is printed, with why the battery holds or charges to full. A limit of 100 holds nothing.

| Argument | Meaning |
| --- | --- |
| `PERCENT` | The charge to stop at, in percent (80, 85, 90, 95, 100) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `limit_percent` | integer |
| `resume_percent` | integer |
| `reason` | string |
| `full_by` | string, left out when empty |
| `dock` | string |

## full

Charge to 100% until the next unplug. It changes what can be changed back.

```sh
lysctl power full [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `limit_percent` | integer |
| `resume_percent` | integer |
| `reason` | string |
| `full_by` | string, left out when empty |
| `dock` | string |

## energy

Show the energy each app uses, the hungriest first. It changes nothing.

```sh
lysctl power energy [OPTION]...
```

On battery lys-power measures all the time and answers at once. Otherwise it starts to, and the answer waits until it has covered the time asked for.

| Option | Meaning |
| --- | --- |
| `--for STRING` | The least time to measure over, up to 20s (10s when left out) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `covered_seconds` | number |
| `measured_by` | string |
| `watts` | number or null, left out when empty |
| `apps` | array of objects |
| `apps[].command` | string |
| `apps[].unit` | string |
| `apps[].pids` | array of integers |
| `apps[].watts` | number or null, left out when empty |
| `apps[].cpu_percent` | number |
| `apps[].gpu_percent` | number |
| `apps[].wakeups_per_second` | number |
| `apps[].impact_percent` | number |
| `panels` | array of objects |
| `panels[].device` | string |
| `panels[].mode` | string |
| `panels[].refreshed_percent` | number |

## paused

List the background units picked to pause on battery, and which are paused. It changes nothing.

```sh
lysctl power paused [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].scope` | string |
| `[].status` | string |
| `[].error` | string, left out when empty |

## resume

Resume the paused units until the next unplug. It changes what can be changed back.

```sh
lysctl power resume [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].scope` | string |
| `[].status` | string |
| `[].error` | string, left out when empty |

## sleeps

Show how the last sleeps went, the newest first. It changes nothing.

```sh
lysctl power sleeps [OPTION]...
```

Each with how deep it was, what it drew from the battery, what kept it shallow and what woke it.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].slept` | string |
| `[].woke` | string |
| `[].depth` | string |
| `[].deep_percent` | number or null, left out when empty |
| `[].substates` | array of strings |
| `[].drain_milliwatts` | integer or null, left out when empty |
| `[].blockers` | array of strings |
| `[].wake` | string |
| `[].woken_by` | array of strings |
| `[].hibernated_seconds` | number |

</div>
