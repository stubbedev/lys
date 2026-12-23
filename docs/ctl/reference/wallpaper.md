---
title: wallpaper
outline: 2
---

<div v-pre>

# lysctl wallpaper

The wallpapers, and what changes them.

## status

Show the wallpaper of every output, what changes them and where the colors come from. It changes nothing.

```sh
lysctl wallpaper status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `outputs` | array of objects |
| `outputs[].name` | string |
| `outputs[].path` | string |
| `outputs[].fit` | string (fill, fit, center, stretch) |
| `cycling` | object or null |
| `cycling.directory` | string |
| `cycling.order` | string (sequential, shuffle) |
| `cycling.interval_seconds` | number |
| `theming_output` | string |

## set

Show an image as the wallpaper. It changes what can be changed back.

```sh
lysctl wallpaper set FILE [OPTION]...
```

It lasts until the shell ends or the configuration changes; the setting wallpaper.wallpaper keeps one.

| Argument | Meaning |
| --- | --- |
| `FILE` | The image |

| Option | Meaning |
| --- | --- |
| `-f, --fit STRING` | How to scale the image, instead of as before (fill, fit, center, stretch) |
| `-o, --output STRING` | The name of an output, instead of every one |

```sh
# show beach.jpg on every output
lysctl wallpaper set beach.jpg
# show it on DP-1, at its own size
lysctl wallpaper set beach.jpg --output DP-1 --fit center
```

With `--json` it prints an empty object.

## fit

Set how the wallpaper is scaled. It changes what can be changed back.

```sh
lysctl wallpaper fit MODE [OPTION]...
```

fill covers the output and crops what is over, fit shows the whole image, center shows it at its own size, and stretch gives it the shape of the output.

| Argument | Meaning |
| --- | --- |
| `MODE` | How to scale it (fill, fit, center, stretch) |

| Option | Meaning |
| --- | --- |
| `-o, --output STRING` | The name of an output, instead of every one |

```sh
# show the whole image on DP-1
lysctl wallpaper fit fit --output DP-1
```

With `--json` it prints an empty object.

## cycle

Change the wallpapers to the images of a directory, one after the other. It changes what can be changed back.

```sh
lysctl wallpaper cycle DIRECTORY [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DIRECTORY` | The directory with the images |

| Option | Meaning |
| --- | --- |
| `-e, --every STRING` | How long each image shows, in whole seconds (5m0s when left out) |
| `--order STRING` | By name, or in a random order (sequential, shuffle) (sequential when left out) |

```sh
# show another picture every half an hour
lysctl wallpaper cycle ~/Pictures --every 30m --order shuffle
```

With `--json` it prints an empty object.

## stop

Stop changing the wallpapers, and keep those that show. It changes what can be changed back.

```sh
lysctl wallpaper stop [OPTION]...
```

With `--json` it prints an empty object.

## next

Show the next wallpaper of the cycle. It changes what can be changed back.

```sh
lysctl wallpaper next [OPTION]...
```

With `--json` it prints an empty object.

## previous

Show the previous wallpaper of the cycle. It changes what can be changed back.

```sh
lysctl wallpaper previous [OPTION]...
```

With `--json` it prints an empty object.

## theming

Print or set the output whose wallpaper the colors of the theme come from. It changes what can be changed back.

```sh
lysctl wallpaper theming [OUTPUT] [OPTION]...
```

Without OUTPUT it is printed. default is the first output by name.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of an output, or default |

```sh
# take the colors from the wallpaper of DP-1
lysctl wallpaper theming DP-1
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `theming_output` | string |

## extract-colors

Take the colors of the theme from the wallpaper again. It changes what can be changed back.

```sh
lysctl wallpaper extract-colors [OPTION]...
```

With `--json` it prints an empty object.

## watch

Print what status shows now, and whenever that changes. It changes nothing.

```sh
lysctl wallpaper watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `outputs` | array of objects |
| `outputs[].name` | string |
| `outputs[].path` | string |
| `outputs[].fit` | string (fill, fit, center, stretch) |
| `cycling` | object or null |
| `cycling.directory` | string |
| `cycling.order` | string (sequential, shuffle) |
| `cycling.interval_seconds` | number |
| `theming_output` | string |

</div>
