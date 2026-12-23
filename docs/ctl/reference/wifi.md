---
title: wifi
outline: 2
---

<div v-pre>

# lysctl wifi

The wireless networks around the computer and the saved ones.

## status

Show whether Wi-Fi is on and the network it is on. It changes nothing.

```sh
lysctl wifi status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `enabled` | boolean |
| `network` | object or null, left out when empty |
| `network.name` | string |
| `network.connected` | boolean |
| `network.saved` | boolean |
| `network.in_range` | boolean |
| `network.security` | string, left out when empty |
| `network.signal` | integer, left out when empty |
| `network.frequency_mhz` | integer, left out when empty |

## power

Print whether Wi-Fi is on, or turn it on or off. It changes what can be changed back.

```sh
lysctl wifi power [STATE] [OPTION]...
```

Without STATE the power is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on or off, or switch between the two (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `enabled` | boolean |

## list

List the networks in range and the saved ones. It changes nothing.

```sh
lysctl wifi list [OPTION]...
```

The networks in range are those heard of late; scan listens anew.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].connected` | boolean |
| `[].saved` | boolean |
| `[].in_range` | boolean |
| `[].security` | string, left out when empty |
| `[].signal` | integer, left out when empty |
| `[].frequency_mhz` | integer, left out when empty |

## scan

Listen for networks and list those in range. It changes what can be changed back.

```sh
lysctl wifi scan [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].connected` | boolean |
| `[].saved` | boolean |
| `[].in_range` | boolean |
| `[].security` | string, left out when empty |
| `[].signal` | integer, left out when empty |
| `[].frequency_mhz` | integer, left out when empty |

## connect

Connect to a network. It changes what can be changed back.

```sh
lysctl wifi connect NETWORK [OPTION]...
```

A saved network needs no passphrase; one that is given replaces the saved one. A network that signs in with an account is joined first from the network menu, and by name after that.

| Argument | Meaning |
| --- | --- |
| `NETWORK` | The name of the network |

| Option | Meaning |
| --- | --- |
| `--hidden` | Look for a network that hides its name |
| `-p, --passphrase -` | The passphrase of the network (- asks for it, or reads standard input) |
| `--security STRING` | How a hidden network is secured, wpa2 when it has a passphrase (open, wep, wpa, wpa2, wpa3) |

```sh
# join a network, asking for its passphrase
lysctl wifi connect Home --passphrase -
# join a network that hides its name with the passphrase in a file
lysctl wifi connect Attic --hidden --passphrase - < key
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `connected` | boolean |
| `saved` | boolean |
| `in_range` | boolean |
| `security` | string, left out when empty |
| `signal` | integer, left out when empty |
| `frequency_mhz` | integer, left out when empty |

## disconnect

Leave the network, which stays saved. It changes what can be changed back.

```sh
lysctl wifi disconnect [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `enabled` | boolean |
| `network` | object or null, left out when empty |
| `network.name` | string |
| `network.connected` | boolean |
| `network.saved` | boolean |
| `network.in_range` | boolean |
| `network.security` | string, left out when empty |
| `network.signal` | integer, left out when empty |
| `network.frequency_mhz` | integer, left out when empty |

## forget

Delete a saved network and its passphrase. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl wifi forget NETWORK [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NETWORK` | The name of a saved network |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `connected` | boolean |
| `saved` | boolean |
| `in_range` | boolean |
| `security` | string, left out when empty |
| `signal` | integer, left out when empty |
| `frequency_mhz` | integer, left out when empty |

## watch

Print the status now and when Wi-Fi changes network. It changes nothing.

```sh
lysctl wifi watch [OPTION]...
```

A signal that only gets stronger or weaker prints nothing.

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `enabled` | boolean |
| `network` | object or null, left out when empty |
| `network.name` | string |
| `network.connected` | boolean |
| `network.saved` | boolean |
| `network.in_range` | boolean |
| `network.security` | string, left out when empty |
| `network.signal` | integer, left out when empty |
| `network.frequency_mhz` | integer, left out when empty |

</div>
