---
title: system
outline: 2
---

<div v-pre>

# lysctl system

The processor, the memory, the disks and the uptime.

## status

Show the host, the uptime, the memory and the disks. It changes nothing.

```sh
lysctl system status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `hostname` | string |
| `uptime_seconds` | integer |
| `memory` | object |
| `memory.total_bytes` | integer |
| `memory.used_bytes` | integer |
| `memory.available_bytes` | integer |
| `memory.used_percent` | number |
| `memory.swap_total_bytes` | integer |
| `memory.swap_free_bytes` | integer |
| `memory.swap_used_percent` | number |
| `disks` | array of objects |
| `disks[].mount_point` | string |
| `disks[].filesystem` | string |
| `disks[].total_bytes` | integer |
| `disks[].used_bytes` | integer |
| `disks[].available_bytes` | integer |

## cpu

Measure how busy the processor and each of its cores is. It changes nothing.

```sh
lysctl system cpu [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `used_percent` | number |
| `average_frequency_mhz` | integer, left out when empty |
| `highest_frequency_mhz` | integer, left out when empty |
| `busiest_frequency_mhz` | integer, left out when empty |
| `temperature_celsius` | number or null, left out when empty |
| `cores` | array of objects |
| `cores[].used_percent` | number |
| `cores[].frequency_mhz` | integer, left out when empty |

## memory

Show how much of the memory and the swap is in use. It changes nothing.

```sh
lysctl system memory [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `total_bytes` | integer |
| `used_bytes` | integer |
| `available_bytes` | integer |
| `used_percent` | number |
| `swap_total_bytes` | integer |
| `swap_free_bytes` | integer |
| `swap_used_percent` | number |

## disks

List the mounted disks and how full they are. It changes nothing.

```sh
lysctl system disks [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].mount_point` | string |
| `[].filesystem` | string |
| `[].total_bytes` | integer |
| `[].used_bytes` | integer |
| `[].available_bytes` | integer |

</div>
