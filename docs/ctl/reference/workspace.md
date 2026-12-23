---
title: workspace
outline: 2
---

<div v-pre>

# lysctl workspace

The workspaces and scratchpads, and how their windows are laid out.

## list

List the open workspaces and mark the focused one. It changes nothing.

```sh
lysctl workspace list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].name` | string, left out when empty |
| `[].output` | string |
| `[].windows` | integer |
| `[].visible` | boolean |
| `[].focused` | boolean |

## focus

Show a workspace and focus it. It changes what can be changed back.

```sh
lysctl workspace focus WORKSPACE [OPTION]...
```

A workspace is its number, the name a workspace rule gives it, e+1 or e-1 for the next or previous open one of every output, m+1 or m-1 for that of the focused output, empty for the lowest free number, or previous for the one shown before.

| Argument | Meaning |
| --- | --- |
| `WORKSPACE` | The workspace |

```sh
# go to workspace 3
lysctl workspace focus 3
# go back to the one before
lysctl workspace focus previous
```

With `--json` it prints an empty object.

## move-to-output

Move the focused workspace with its windows to an output. It changes what can be changed back.

```sh
lysctl workspace move-to-output OUTPUT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The output: its name, a direction from the focused one, or next |

With `--json` it prints an empty object.

## swap

Swap the workspaces two outputs show. It changes what can be changed back.

```sh
lysctl workspace swap FIRST SECOND [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `FIRST` | One output: its name, a direction from the focused one, or next |
| `SECOND` | The other output: its name, a direction from the focused one, or next |

With `--json` it prints an empty object.

## arrange

Lay out the focused workspace as a tree or a strip of columns. It changes what can be changed back.

```sh
lysctl workspace arrange AS [OPTION]...
```

A tree is of splits and tab groups. A strip scrolls sideways, and each window that is not nested becomes a column of it.

| Argument | Meaning |
| --- | --- |
| `AS` | How to lay out the windows (tree, scroll) |

With `--json` it prints an empty object.

## layouts

List how the windows of each workspace are laid out. It changes nothing.

```sh
lysctl workspace layouts [OPTION]...
```

As JSON each layout is one that set-layout takes.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].workspace` | integer |
| `[].output` | string |
| `[].tiled` | object or null, left out when empty |
| `[].tiled.layout` | string |
| `[].tiled.children` | array of objects |
| `[].tiled.children[].ratio` | number |
| `[].tiled.children[].fixed` | integer, left out when empty |
| `[].tiled.children[].window` | integer, left out when empty |
| `[].tiled.children[].group` | object or null, left out when empty |
| `[].floating` | array of objects, left out when empty |
| `[].floating[].window` | integer |
| `[].floating[].rect` | object |
| `[].floating[].rect.x` | integer |
| `[].floating[].rect.y` | integer |
| `[].floating[].rect.width` | integer |
| `[].floating[].rect.height` | integer |

## set-layout

Build the layout of a workspace. It changes what can be changed back.

```sh
lysctl workspace set-layout LAYOUT [OPTION]...
```

The windows the layout names move to its workspace, its tree is built anew and its floating windows take their places.

| Argument | Meaning |
| --- | --- |
| `LAYOUT` | The JSON of one layout, as in that of layouts (- reads standard input) |

With `--json` it prints an empty object.

## scratchpads

List the scratchpads and mark those that show. It changes nothing.

```sh
lysctl workspace scratchpads [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].output` | string |
| `[].shown` | boolean |
| `[].windows` | integer |

## scratchpad

Show a scratchpad over the focused output, or hide it there. It changes what can be changed back.

```sh
lysctl workspace scratchpad SCRATCHPAD [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `SCRATCHPAD` | The name of the scratchpad |

With `--json` it prints an empty object.

## hide-scratchpad

Hide the scratchpad over the focused output. It changes what can be changed back.

```sh
lysctl workspace hide-scratchpad [OPTION]...
```

With `--json` it prints an empty object.

</div>
