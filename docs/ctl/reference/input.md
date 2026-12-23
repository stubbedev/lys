---
title: input
outline: 2
---

<div v-pre>

# lysctl input

The input devices, the keyboard layout and the lock keys.

## list

List the input devices. It changes nothing.

```sh
lysctl input list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].capabilities` | array of strings |
| `[].class` | string |
| `[].layout` | object or null, left out when empty |
| `[].layout.index` | integer |
| `[].layout.name` | string |

## layouts

List the layouts of the keyboard and mark the active one. It changes nothing.

```sh
lysctl input layouts [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].index` | integer |
| `[].name` | string |
| `[].active` | boolean |

## layout

Print or choose the layout of the keyboard. It changes what can be changed back.

```sh
lysctl input layout [LAYOUT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `LAYOUT` | The number or the name of a layout, as layouts lists them, or next |

```sh
# go to the next layout, and from the last to the first
lysctl input layout next
# type with the Danish layout
lysctl input layout "Danish"
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `index` | integer |
| `name` | string |
| `active` | boolean |

## locks

Show which lock keys are on. It changes nothing.

```sh
lysctl input locks [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `caps` | boolean |
| `num` | boolean |
| `scroll` | boolean |

## sticky-keys

Let a modifier pressed alone hold for the next key. It changes what can be changed back.

```sh
lysctl input sticky-keys STATE [OPTION]...
```

Pressed twice, the modifier stays on until it is pressed again.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on or off (on, off) |

With `--json` it prints an empty object.

## slow-keys

Take a key only once it was held for a time. It changes what can be changed back.

```sh
lysctl input slow-keys DELAY [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DELAY` | How long to hold a key, or off |

```sh
# ignore keys that are only brushed
lysctl input slow-keys 300ms
# take every key at once
lysctl input slow-keys off
```

With `--json` it prints an empty object.

</div>
