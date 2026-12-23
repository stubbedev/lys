---
title: network
outline: 2
---

<div v-pre>

# lysctl network

How the computer is connected, and the saved connections.

## status

Show what the computer is connected to. It changes nothing.

```sh
lysctl network status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `connectivity` | string |
| `primary` | string |
| `wired` | object or null, left out when empty |
| `wired.state` | string |
| `wired.network` | string, left out when empty |
| `wired.signal` | integer, left out when empty |
| `wired.frequency_mhz` | integer, left out when empty |
| `wired.speed_mbps` | integer, left out when empty |
| `wired.address` | string, left out when empty |
| `wired.ipv6` | string, left out when empty |
| `wired.gateway` | string, left out when empty |
| `wired.dns` | array of strings, left out when empty |
| `wired.hardware_address` | string, left out when empty |
| `wifi` | object or null, left out when empty |
| `wifi.state` | string |
| `wifi.network` | string, left out when empty |
| `wifi.signal` | integer, left out when empty |
| `wifi.frequency_mhz` | integer, left out when empty |
| `wifi.speed_mbps` | integer, left out when empty |
| `wifi.address` | string, left out when empty |
| `wifi.ipv6` | string, left out when empty |
| `wifi.gateway` | string, left out when empty |
| `wifi.dns` | array of strings, left out when empty |
| `wifi.hardware_address` | string, left out when empty |
| `wifi_enabled` | boolean |

## airplane

Print whether airplane mode is on, or turn it on or off. It changes what can be changed back.

```sh
lysctl network airplane [STATE] [OPTION]...
```

Airplane mode turns off every radio, Wi-Fi and Bluetooth among them. Without STATE it is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on or off, or switch between the two (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `airplane` | boolean |

## list

List the saved connections and mark those that are up. It changes nothing.

```sh
lysctl network list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].uuid` | string |
| `[].kind` | string |
| `[].network` | string, left out when empty |
| `[].state` | string |
| `[].autoconnect` | boolean |

## show

Show a saved connection. It changes nothing.

```sh
lysctl network show CONNECTION [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `CONNECTION` | The name or the UUID of a connection, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## connect

Bring a saved connection up. It changes what can be changed back.

```sh
lysctl network connect CONNECTION [OPTION]...
```

The desktop asks for a password that is not saved. A new Wi-Fi network is joined with wifi connect.

| Argument | Meaning |
| --- | --- |
| `CONNECTION` | The name or the UUID of a connection, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## disconnect

Take a connection down, which stays saved. It changes what can be changed back.

```sh
lysctl network disconnect CONNECTION [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `CONNECTION` | The name or the UUID of a connection, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## autoconnect

Print or set whether a connection comes up by itself. It changes what can be changed back.

```sh
lysctl network autoconnect CONNECTION [STATE] [OPTION]...
```

Without STATE it is printed.

| Argument | Meaning |
| --- | --- |
| `CONNECTION` | The name or the UUID of a connection, as list shows them |
| `STATE` | Let it come up by itself or not, or switch between the two (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `autoconnect` | boolean |

## proxy

Print or set how a connection finds its proxy. It changes what can be changed back.

```sh
lysctl network proxy CONNECTION [PROXY] [OPTION]...
```

PROXY is none, auto, which asks the network, or the address of a PAC file. Without it the proxy is printed. A change applies the next time the connection comes up.

| Argument | Meaning |
| --- | --- |
| `CONNECTION` | The name or the UUID of a connection, as list shows them |
| `PROXY` | What to use from now on |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `proxy` | string |

## forget

Delete a saved connection and its password. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl network forget CONNECTION [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `CONNECTION` | The name or the UUID of a connection, as list shows them |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `uuid` | string |
| `kind` | string |
| `network` | string, left out when empty |
| `state` | string |
| `autoconnect` | boolean |

## watch

Print the status now and whenever it changes. It changes nothing.

```sh
lysctl network watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `connectivity` | string |
| `primary` | string |
| `wired` | object or null, left out when empty |
| `wired.state` | string |
| `wired.network` | string, left out when empty |
| `wired.signal` | integer, left out when empty |
| `wired.frequency_mhz` | integer, left out when empty |
| `wired.speed_mbps` | integer, left out when empty |
| `wired.address` | string, left out when empty |
| `wired.ipv6` | string, left out when empty |
| `wired.gateway` | string, left out when empty |
| `wired.dns` | array of strings, left out when empty |
| `wired.hardware_address` | string, left out when empty |
| `wifi` | object or null, left out when empty |
| `wifi.state` | string |
| `wifi.network` | string, left out when empty |
| `wifi.signal` | integer, left out when empty |
| `wifi.frequency_mhz` | integer, left out when empty |
| `wifi.speed_mbps` | integer, left out when empty |
| `wifi.address` | string, left out when empty |
| `wifi.ipv6` | string, left out when empty |
| `wifi.gateway` | string, left out when empty |
| `wifi.dns` | array of strings, left out when empty |
| `wifi.hardware_address` | string, left out when empty |
| `wifi_enabled` | boolean |

</div>
