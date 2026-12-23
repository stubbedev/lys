---
title: audio
outline: 2
---

<div v-pre>

# lysctl audio

The volume, the mute, the sound devices and the apps that play.

## status

Show the device in use, or another, and how it is set. It changes nothing.

```sh
lysctl audio status [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-d, --device STRING` | The name or the description of a device, as list shows them |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `volume` | integer |
| `muted` | boolean |
| `name` | string |
| `description` | string |
| `state` | string |
| `port` | string, left out when empty |
| `default` | boolean |

## volume

Print or set the volume. It changes what can be changed back.

```sh
lysctl audio volume [LEVEL] [OPTION]...
```

Without LEVEL the volume is printed. A mute stays as it is.

| Argument | Meaning |
| --- | --- |
| `LEVEL` | The level from 0 to 100, or a step such as +5 or -10 |

| Option | Meaning |
| --- | --- |
| `-a, --app STRING` | The name of an app, or its ID as apps shows it when there are several |
| `-d, --device STRING` | The name or the description of a device, as list shows them |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

```sh
# set the output to 50%
lysctl audio volume 50
# raise it by 5 points
lysctl audio volume +5
# lower the microphone by 10 points
lysctl audio volume -10 --input
# set what Firefox plays to 30%
lysctl audio volume 30 --app Firefox
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `volume` | integer |
| `muted` | boolean |

## mute

Print or set the mute. It changes what can be changed back.

```sh
lysctl audio mute [STATE] [OPTION]...
```

Without STATE the mute is printed.

| Argument | Meaning |
| --- | --- |
| `STATE` | Mute, unmute, or switch between the two (on, off, toggle) |

| Option | Meaning |
| --- | --- |
| `-a, --app STRING` | The name of an app, or its ID as apps shows it when there are several |
| `-d, --device STRING` | The name or the description of a device, as list shows them |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

```sh
# mute the output, or unmute it
lysctl audio mute toggle
# mute the microphone
lysctl audio mute on --input
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `muted` | boolean |

## list

List the devices and mark the one in use. It changes nothing.

```sh
lysctl audio list [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].volume` | integer |
| `[].muted` | boolean |
| `[].name` | string |
| `[].description` | string |
| `[].state` | string |
| `[].port` | string, left out when empty |
| `[].default` | boolean |

## use

Choose the device to use. It changes what can be changed back.

```sh
lysctl audio use DEVICE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `DEVICE` | The name or the description of a device, as list shows them |

| Option | Meaning |
| --- | --- |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

```sh
# play through that device
lysctl audio use "HDMI Audio"
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `description` | string |

## watch

Print the device in use and its volume, now and when they change. It changes nothing.

```sh
lysctl audio watch [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

With `--json` it prints for each value, on a line of its own, an object or null:

| JSON | Holds |
| --- | --- |
| `volume` | integer |
| `muted` | boolean |
| `name` | string |
| `description` | string |

## apps

List the apps that play or record. It changes nothing.

```sh
lysctl audio apps [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].volume` | integer |
| `[].muted` | boolean |
| `[].id` | integer |
| `[].app` | string |
| `[].device` | string |

## move

Move an app to another device. It changes what can be changed back.

```sh
lysctl audio move APP DEVICE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `APP` | The name of an app, or its ID as apps shows it when there are several |
| `DEVICE` | The name or the description of a device, as list shows them |

| Option | Meaning |
| --- | --- |
| `-i, --input` | The input (microphone) instead of the output (speakers) |

```sh
# play what Firefox plays through that device
lysctl audio move Firefox "HDMI Audio"
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `description` | string |

## cards

List the sound cards and the profile of each. It changes nothing.

```sh
lysctl audio cards [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].description` | string |
| `[].profile` | string |
| `[].profiles` | array of strings |

## profile

Print or set the profile of a sound card. It changes what can be changed back.

```sh
lysctl audio profile CARD [PROFILE] [OPTION]...
```

Without PROFILE it is printed. The profiles are those that what is plugged in allows.

| Argument | Meaning |
| --- | --- |
| `CARD` | The name or the description of a card, as cards shows them |
| `PROFILE` | The profile to switch to |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `card` | string |
| `profile` | string |

</div>
