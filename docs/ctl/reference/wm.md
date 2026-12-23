---
title: wm
outline: 2
---

<div v-pre>

# lysctl wm

The compositor lys-wm: its config, its binds and its actions.

## status

Show the state of the compositor. It changes nothing.

```sh
lysctl wm status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `binary` | string |
| `protocol` | integer |
| `problems` | integer |
| `submap` | string |
| `overview` | boolean |
| `reduced_motion` | boolean |
| `cast` | object |
| `cast.kind` | string |
| `cast.window` | integer, left out when empty |
| `cast.output` | string, left out when empty |

## binary

Print the path of the lys-wm the session runs. It changes nothing.

```sh
lysctl wm binary [OPTION]...
```

With `--json` it prints a string.

## reload

Read the config again and list what of it was not applied. It changes what can be changed back.

```sh
lysctl wm reload [OPTION]...
```

A config that cannot be read is refused, and the running one stays.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `rejected` | boolean |
| `messages` | array of strings |

## problems

List what the last load of the config did not apply. It changes nothing.

```sh
lysctl wm problems [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `rejected` | boolean |
| `messages` | array of strings |

## dismiss-notice

Hide the notice on screen about the config or a failed upgrade. It changes what can be changed back.

```sh
lysctl wm dismiss-notice [OPTION]...
```

With `--json` it prints an empty object.

## dispatch

Run actions by their names, as a keybind does. What it does cannot be undone.

```sh
lysctl wm dispatch ACTION... [OPTION]...
```

Each ACTION is one action with its arguments, quoted. They run in order and at once, and stop at the first that fails. https://stubbedev.github.io/lys/wm/actions lists them; most have a command of their own under window, workspace, output and input.

| Argument | Meaning |
| --- | --- |
| `ACTION` | The name of an action, then its arguments |

```sh
# start a terminal from the compositor
lysctl wm dispatch "exec foot"
# start one on workspace 3
lysctl wm dispatch "workspace 3" "exec foot"
# show what each frame draws anew
lysctl wm dispatch "debug damage on"
```

With `--json` it prints an empty object.

## watch

Print what happens until lys-wm exits. It changes nothing.

```sh
lysctl wm watch [EVENT...] [OPTION]...
```

https://stubbedev.github.io/lys/wm/ipc describes the events.

| Argument | Meaning |
| --- | --- |
| `EVENT` | The events to print, every one when left out (output, workspace, focused_output, open, close, move, title, app_id, rect, icon, urgent, minimized, asleep, mode, unresponsive, pin, swallow, stack, focus, submap, layout, locks, reduced_motion, dispatch, overview, config_problems, window_menu, show_desktop, scratchpad, layer, group, bell, cast_target, binds, mru, switcher) |

| Option | Meaning |
| --- | --- |
| `-s, --snapshot` | Print the events that build the current state first |

```sh
# print every event, one JSON object on a line
lysctl wm watch --json
# print the submap now and whenever it changes
lysctl wm watch submap --snapshot
```

With `--json` it prints for each value, on a line of its own, any JSON.

## binds

List the keybinds. It changes nothing.

```sh
lysctl wm binds [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].submap` | string |
| `[].chord` | string |
| `[].action` | string |
| `[].description` | string |
| `[].flags` | array of strings |
| `[].long_press_ms` | integer, left out when empty |
| `[].cooldown_ms` | integer, left out when empty |

## submap

Print or choose the submap whose binds are in force. It changes what can be changed back.

```sh
lysctl wm submap [SUBMAP] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `SUBMAP` | The name of the submap, or reset for the default binds |

```sh
# switch to the binds of the submap resize
lysctl wm submap resize
# go back to the default binds
lysctl wm submap reset
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `submap` | string |

## layers

List the bars, panels and wallpapers. It changes nothing.

```sh
lysctl wm layers [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | integer |
| `[].namespace` | string |
| `[].layer` | string |
| `[].output` | string |
| `[].rect` | object |
| `[].rect.x` | integer |
| `[].rect.y` | integer |
| `[].rect.width` | integer |
| `[].rect.height` | integer |
| `[].keyboard_interactivity` | string |

## overview

Print whether the overview is open, or open and close it. It changes what can be changed back.

```sh
lysctl wm overview [STATE] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `STATE` | Open it, close it, or switch between the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `--of STRING` | The windows to show: those of the workspace, the output or the focused app (workspace, output, app) (workspace when left out) |

```sh
# open the overview, or close it
lysctl wm overview toggle
# show every window of the focused app
lysctl wm overview on --of app
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `open` | boolean |

## show-desktop

Slide the windows aside to reach the desktop, or back. It changes what can be changed back.

```sh
lysctl wm show-desktop STATE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `STATE` | Slide them aside, back, or to the other of the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-a, --all` | On every output instead of the one under the pointer |

With `--json` it prints an empty object.

## cast

Print what the dynamic screencasts show. It changes nothing.

```sh
lysctl wm cast [OPTION]...
```

The cast commands of window and output point them at one.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `kind` | string |
| `window` | integer, left out when empty |
| `output` | string, left out when empty |

## stop-cast

Show nothing in the dynamic screencasts. It changes what can be changed back.

```sh
lysctl wm stop-cast [OPTION]...
```

With `--json` it prints an empty object.

## upgrade

Move the session to another lys-wm, keeping its windows. It changes what can be changed back.

```sh
lysctl wm upgrade BINARY [OPTION]...
```

It is refused, and the session stays as it was, when a client cannot be kept.

| Argument | Meaning |
| --- | --- |
| `BINARY` | The path of the new lys-wm |

| Option | Meaning |
| --- | --- |
| `--notice` | Show a refusal or a failure on every output until it is dismissed |

```sh
# move to the installed lys-wm
lysctl wm upgrade "$(command -v lys-wm)"
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `pid` | integer |
| `binary` | string |
| `clients` | integer |
| `windows` | integer |
| `unchanged` | boolean, left out when empty |
| `refused` | string, left out when empty |

## exit

End the session. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl wm exit [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

</div>
