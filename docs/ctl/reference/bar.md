---
title: bar
outline: 2
---

<div v-pre>

# lysctl bar

The bars of the outputs: showing, hiding and using them.

## list

List the outputs that have a bar, and whether it is hidden. It changes nothing.

```sh
lysctl bar list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].hidden` | boolean |

## show

Show a hidden bar. It changes what can be changed back.

```sh
lysctl bar show [OUTPUT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, every one when left out |

With `--json` it prints an empty object.

## hide

Hide a bar until it is shown again. It changes what can be changed back.

```sh
lysctl bar hide [OUTPUT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, every one when left out |

With `--json` it prints an empty object.

## toggle

Hide a bar, or show a hidden one. It changes what can be changed back.

```sh
lysctl bar toggle [OUTPUT] [OPTION]...
```

Without OUTPUT every bar is shown when one is hidden, and all are hidden when none is.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, every one when left out |

With `--json` it prints an empty object.

## reveal

Show for a few seconds a bar that hides by itself. It changes what can be changed back.

```sh
lysctl bar reveal [OUTPUT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, every one when left out |

With `--json` it prints an empty object.

## focus

Give a bar the keyboard. It changes what can be changed back.

```sh
lysctl bar focus [OUTPUT] [OPTION]...
```

The arrows walk its modules, Enter or Space opens one, and Escape leaves.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, the focused one when left out |

With `--json` it prints an empty object.

## dashboard

Open the dashboard of a bar, or close it. It changes what can be changed back.

```sh
lysctl bar dashboard [OUTPUT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, the focused one when left out |

With `--json` it prints an empty object.

## watch

Print each bar now and when it comes, is hidden or shown, or goes. It changes nothing.

```sh
lysctl bar watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `hidden` | boolean |
| `gone` | boolean |

</div>
