---
title: bluetooth
outline: 2
---

<div v-pre>

# lysctl bluetooth

The Bluetooth adapter and the devices around it.

## status

Show the adapter and what is connected. It changes nothing.

```sh
lysctl bluetooth status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `powered` | boolean |
| `name` | string |
| `address` | string |
| `discoverable` | boolean |
| `scanning` | boolean |
| `connected` | array of objects |
| `connected[].name` | string |
| `connected[].address` | string |
| `connected[].kind` | string, left out when empty |
| `connected[].connected` | boolean |
| `connected[].paired` | boolean |
| `connected[].trusted` | boolean |
| `connected[].battery` | integer or null, left out when empty |
| `connected[].signal_dbm` | integer or null, left out when empty |

## power

Print whether Bluetooth is on, or turn it on or off. It changes what can be changed back.

```sh
lysctl bluetooth power [STATE] [OPTION]...
```

Without STATE the power is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on or off, or switch between the two (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `powered` | boolean |

## discoverable

Print or set whether other devices can find this computer. It changes what can be changed back.

```sh
lysctl bluetooth discoverable [STATE] [OPTION]...
```

Without STATE it is printed. The adapter turns it off by itself after a while.

| Argument | Meaning |
| --- | --- |
| `STATE` | Let them find it or not, or switch between the two (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `discoverable` | boolean |

## name

Print or set the name other devices see. It changes what can be changed back.

```sh
lysctl bluetooth name [NAME] [OPTION]...
```

Without NAME the name is printed.

| Argument | Meaning |
| --- | --- |
| `NAME` | What to call this computer |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |

## list

List the devices and mark the connected ones. It changes nothing.

```sh
lysctl bluetooth list [OPTION]...
```

The devices are those that were paired and those heard of late; scan listens for more.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].address` | string |
| `[].kind` | string, left out when empty |
| `[].connected` | boolean |
| `[].paired` | boolean |
| `[].trusted` | boolean |
| `[].battery` | integer or null, left out when empty |
| `[].signal_dbm` | integer or null, left out when empty |

## show

Show a device, its battery and its signal. It changes nothing.

```sh
lysctl bluetooth show DEVICE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the address of a device, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `address` | string |
| `kind` | string, left out when empty |
| `connected` | boolean |
| `paired` | boolean |
| `trusted` | boolean |
| `battery` | integer or null, left out when empty |
| `signal_dbm` | integer or null, left out when empty |

## scan

Listen for devices and list them. It changes what can be changed back.

```sh
lysctl bluetooth scan [OPTION]...
```

A device tells of itself only while it is on and ready to pair.

| Option | Meaning |
| --- | --- |
| `--for STRING` | How long to listen, at most 20s (10s when left out) |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].address` | string |
| `[].kind` | string, left out when empty |
| `[].connected` | boolean |
| `[].paired` | boolean |
| `[].trusted` | boolean |
| `[].battery` | integer or null, left out when empty |
| `[].signal_dbm` | integer or null, left out when empty |

## connect

Connect a device, pairing it first if it is new. It changes what can be changed back.

```sh
lysctl bluetooth connect DEVICE [OPTION]...
```

The desktop asks for the code when pairing needs one. A device that was never paired has to be ready to pair and heard by scan just before.

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the address of a device, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `address` | string |
| `kind` | string, left out when empty |
| `connected` | boolean |
| `paired` | boolean |
| `trusted` | boolean |
| `battery` | integer or null, left out when empty |
| `signal_dbm` | integer or null, left out when empty |

## disconnect

Disconnect a device, which stays paired. It changes what can be changed back.

```sh
lysctl bluetooth disconnect DEVICE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the address of a device, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `address` | string |
| `kind` | string, left out when empty |
| `connected` | boolean |
| `paired` | boolean |
| `trusted` | boolean |
| `battery` | integer or null, left out when empty |
| `signal_dbm` | integer or null, left out when empty |

## trust

Print or set whether a device connects without asking. It changes what can be changed back.

```sh
lysctl bluetooth trust DEVICE [STATE] [OPTION]...
```

Without STATE it is printed.

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the address of a device, as list shows them |
| `STATE` | Trust it or not, or switch between the two (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `trusted` | boolean |

## rename

Give a device a name of your own. It changes what can be changed back.

```sh
lysctl bluetooth rename DEVICE NAME [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the address of a device, as list shows them |
| `NAME` | What to call it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `address` | string |
| `kind` | string, left out when empty |
| `connected` | boolean |
| `paired` | boolean |
| `trusted` | boolean |
| `battery` | integer or null, left out when empty |
| `signal_dbm` | integer or null, left out when empty |

## forget

Remove a device and its pairing. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl bluetooth forget DEVICE [OPTION]...
```

To use the device again it has to be paired again.

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the address of a device, as list shows them |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `address` | string |
| `kind` | string, left out when empty |
| `connected` | boolean |
| `paired` | boolean |
| `trusted` | boolean |
| `battery` | integer or null, left out when empty |
| `signal_dbm` | integer or null, left out when empty |

## watch

Print the status now and whenever it changes. It changes nothing.

```sh
lysctl bluetooth watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `powered` | boolean |
| `name` | string |
| `address` | string |
| `discoverable` | boolean |
| `scanning` | boolean |
| `connected` | array of objects |
| `connected[].name` | string |
| `connected[].address` | string |
| `connected[].kind` | string, left out when empty |
| `connected[].connected` | boolean |
| `connected[].paired` | boolean |
| `connected[].trusted` | boolean |
| `connected[].battery` | integer or null, left out when empty |
| `connected[].signal_dbm` | integer or null, left out when empty |

</div>
