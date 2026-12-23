---
title: capture
outline: 2
---

<div v-pre>

# lysctl capture

Screenshots, recordings, and the text and colors on the screen.

## region

Take a screenshot of a region that is dragged, or of a window that is clicked, and print its file. It changes what can be changed back.

```sh
lysctl capture region [OPTION]...
```

It is saved, copied and announced as the settings say. Escape cancels it, which ends the command with status 4.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## output

Take a screenshot of an output, and print its file. It changes what can be changed back.

```sh
lysctl capture output [OUTPUT] [OPTION]...
```

It is saved, copied and announced as the settings say. 

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## window

Take a screenshot of a window, and print its file. It changes what can be changed back.

```sh
lysctl capture window [WINDOW] [OPTION]...
```

It is saved, copied and announced as the settings say. 

| Argument | Meaning |
| --- | --- |
| `WINDOW` | The ID of the window, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## screen

Take a screenshot of every output side by side, and print its file. It changes what can be changed back.

```sh
lysctl capture screen [OPTION]...
```

It is saved, copied and announced as the settings say. 

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## text

Copy the text in a region that is dragged, and print it. It changes what can be changed back.

```sh
lysctl capture text [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `text` | string |

## qr

Read the QR code in a region that is dragged, and print what it says. It changes what can be changed back.

```sh
lysctl capture qr [OPTION]...
```

A notification offers to copy it, and to open a link.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `text` | string |

## color

Pick a color on the screen, and print it. It changes what can be changed back.

```sh
lysctl capture color [OPTION]...
```

Tab goes on to the next format. Escape cancels it, which ends the command with status 4.

| Option | Meaning |
| --- | --- |
| `-c, --copy` | Copy the color as well |
| `-f, --format STRING` | The format to start in, instead of the one of the settings or the last one used (hex, rgb, hsl, hsv, oklch, cmyk) |
| `--no-loupe` | Show a crosshair instead of the magnifier |

```sh
# pick one as oklch(...) and copy it
lysctl capture color --format oklch --copy
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `color` | string |

## start

Record the screen, and print the file once the recording has begun. It changes what can be changed back.

```sh
lysctl capture start [OPTION]...
```

What to record is picked first, unless the settings name it. Closing that ends the command with status 4.

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## stop

Stop the recording, and print the file once it is finished. It changes what can be changed back.

```sh
lysctl capture stop [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## toggle

Stop the recording, or start one if there is none, and print its file. It changes what can be changed back.

```sh
lysctl capture toggle [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

## pause

Pause the recording. It changes what can be changed back.

```sh
lysctl capture pause [OPTION]...
```

With `--json` it prints an empty object.

## resume

Go on with a paused recording. It changes what can be changed back.

```sh
lysctl capture resume [OPTION]...
```

With `--json` it prints an empty object.

## status

Show what is recorded, and the instant replay. It changes nothing.

```sh
lysctl capture status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `state` | string |
| `file` | string |
| `started` | string or null |
| `replay` | string |
| `seconds` | integer |
| `replay_bytes` | integer |

## watch

Print what is recorded and the state of the instant replay, now and when they change. It changes nothing.

```sh
lysctl capture watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `state` | string |
| `file` | string |
| `started` | string or null |
| `replay` | string |

## replay

Print, set or toggle the instant replay. It changes what can be changed back.

```sh
lysctl capture replay [STATE] [OPTION]...
```

While it is on, the last seconds of an output are kept in memory, for save-replay to write to a file.

| Argument | Meaning |
| --- | --- |
| `STATE` | Whether to keep the last seconds, instead of printing it (on, off, toggle) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `replay` | boolean |

## save-replay

Write the last seconds that the instant replay kept to a file, and print it. It changes what can be changed back.

```sh
lysctl capture save-replay [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |

</div>
