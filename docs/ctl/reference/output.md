---
title: output
outline: 2
---

<div v-pre>

# lysctl output

The outputs: their focus, their power, their light and what they show.

## list

List the outputs and mark the focused one. It changes nothing.

```sh
lysctl output list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].description` | string |
| `[].rect` | object |
| `[].rect.x` | integer |
| `[].rect.y` | integer |
| `[].rect.width` | integer |
| `[].rect.height` | integer |
| `[].scale` | number |
| `[].mode` | object |
| `[].mode.width` | integer |
| `[].mode.height` | integer |
| `[].mode.refresh_mhz` | integer |
| `[].workspace` | integer |
| `[].focused` | boolean |
| `[].powered` | boolean |
| `[].shader` | string, left out when empty |
| `[].shader_error` | string, left out when empty |
| `[].hdr` | boolean, left out when empty |
| `[].zoom` | number, left out when empty |
| `[].transform` | string (normal, 90, 180, 270, flipped, flipped-90, flipped-180, flipped-270), left out when empty |
| `[].mirror_of` | string, left out when empty |
| `[].capabilities` | object |
| `[].capabilities.hdr` | boolean |
| `[].capabilities.vrr` | boolean |
| `[].capabilities.max_bitdepth` | integer |
| `[].capabilities.oled` | boolean |
| `[].primary` | boolean, left out when empty |

## show

Show an output. It changes nothing.

```sh
lysctl output show [OUTPUT] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output, the focused one when left out |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |
| `description` | string |
| `rect` | object |
| `rect.x` | integer |
| `rect.y` | integer |
| `rect.width` | integer |
| `rect.height` | integer |
| `scale` | number |
| `mode` | object |
| `mode.width` | integer |
| `mode.height` | integer |
| `mode.refresh_mhz` | integer |
| `workspace` | integer |
| `focused` | boolean |
| `powered` | boolean |
| `shader` | string, left out when empty |
| `shader_error` | string, left out when empty |
| `hdr` | boolean, left out when empty |
| `zoom` | number, left out when empty |
| `transform` | string (normal, 90, 180, 270, flipped, flipped-90, flipped-180, flipped-270), left out when empty |
| `mirror_of` | string, left out when empty |
| `capabilities` | object |
| `capabilities.hdr` | boolean |
| `capabilities.vrr` | boolean |
| `capabilities.max_bitdepth` | integer |
| `capabilities.oled` | boolean |
| `primary` | boolean, left out when empty |

## focus

Focus an output and the window focused there. It changes what can be changed back.

```sh
lysctl output focus OUTPUT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The output: its name, a direction from the focused one, or next |

With `--json` it prints an empty object.

## power

Turn the outputs on or off. It changes what can be changed back.

```sh
lysctl output power STATE [OUTPUT] [OPTION]...
```

An output that is off keeps its windows, and only this turns it on again.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn them on, off, or to the other of the two (on, off, toggle) |
| `OUTPUT` | The name of the output, all of them when left out |

```sh
# turn every output off
lysctl output power off
# turn one off, or on again
lysctl output power toggle DP-1
```

With `--json` it prints an empty object.

## modes

List the modes the outputs can show and mark the current ones. It changes nothing.

```sh
lysctl output modes [OUTPUT] [OPTION]...
```

It lists the outputs that are disabled as well.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output, all of them when left out |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].output` | string |
| `[].description` | string |
| `[].enabled` | boolean |
| `[].modes` | array of objects |
| `[].modes[].width` | integer |
| `[].modes[].height` | integer |
| `[].modes[].refresh_mhz` | integer |
| `[].modes[].preferred` | boolean, left out when empty |
| `[].modes[].current` | boolean, left out when empty |

## mode

Set the size and the refresh rate of an output. It changes what can be changed back.

```sh
lysctl output mode OUTPUT MODE [OPTION]...
```

Modes lists what an output can show. An output that is disabled has it once it is enabled. This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |
| `MODE` | Its size in pixels, and after an @ its refresh rate in hertz, the fastest when left out |

```sh
# show that size at 144 hertz
lysctl output mode DP-1 2560x1440@144
# show that size as fast as the output can
lysctl output mode DP-1 1920x1080
```

With `--json` it prints an empty object.

## scale

Set how large an output draws. It changes what can be changed back.

```sh
lysctl output scale OUTPUT SCALE [OPTION]...
```

An output that is disabled has it once it is enabled. This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |
| `SCALE` | How many times the size of its pixels, from 0.25 to 10 |

```sh
# draw half as large again
lysctl output scale eDP-1 1.5
```

With `--json` it prints an empty object.

## rotate

Turn or flip what an output shows. It changes what can be changed back.

```sh
lysctl output rotate OUTPUT ROTATION [OPTION]...
```

An output that is disabled has it once it is enabled. This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |
| `ROTATION` | How far it is turned counter-clockwise, in degrees, a flipped one after it is mirrored left to right (normal, 90, 180, 270, flipped, flipped-90, flipped-180, flipped-270) |

```sh
# show it on a monitor that stands on its side
lysctl output rotate DP-1 90
```

With `--json` it prints an empty object.

## enable

Bring a disabled output back into the layout. It changes what can be changed back.

```sh
lysctl output enable OUTPUT [OPTION]...
```

This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |

With `--json` it prints an empty object.

## disable

Take an output out of the layout. It changes what can be changed back.

```sh
lysctl output disable OUTPUT [OPTION]...
```

Its workspaces move to another output, which power off does not do. The last output that shows the desktop stays. This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |

With `--json` it prints an empty object.

## primary

Make an output the primary one. It changes what can be changed back.

```sh
lysctl output primary OUTPUT [OPTION]...
```

This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |

With `--json` it prints an empty object.

## clear-primary

Leave no output the primary one. It changes what can be changed back.

```sh
lysctl output clear-primary [OPTION]...
```

This lasts until lys-wm reads its config again.

With `--json` it prints an empty object.

## mirror

Make an output show what another one does. It changes what can be changed back.

```sh
lysctl output mirror OUTPUT SHOWN [OPTION]...
```

This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |
| `SHOWN` | The name of the output it shows |

```sh
# show the laptop's screen on the projector
lysctl output mirror HDMI-A-1 eDP-1
```

With `--json` it prints an empty object.

## unmirror

Give an output that mirrors another its own workspaces again. It changes what can be changed back.

```sh
lysctl output unmirror OUTPUT [OPTION]...
```

This lasts until lys-wm reads its config again.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |

With `--json` it prints an empty object.

## create

Add a virtual output and print its name. It changes what can be changed back.

```sh
lysctl output create MODE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MODE` | Its size in pixels, and its refresh rate in hertz after an @ when it is not 60 |

| Option | Meaning |
| --- | --- |
| `-n, --name STRING` | Its name, one lys-wm chooses when left out |
| `-s, --scale STRING` | Its scale, that of the config when left out |

```sh
# add an output to share or to stream
lysctl output create 1920x1080
# add one for a tablet
lysctl output create 2560x1600@120 --scale 2 --name tablet
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string |

## remove

Remove a virtual output. It changes what can be changed back.

```sh
lysctl output remove OUTPUT [OPTION]...
```

Its workspaces move to another output, as when a cable is pulled.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output |

With `--json` it prints an empty object.

## zoom

Magnify the output under the pointer. It changes what can be changed back.

```sh
lysctl output zoom TO [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TO` | In, out, reset, or a factor from 1 to 16 |

```sh
# magnify half as much again, around the pointer
lysctl output zoom in
# magnify three times
lysctl output zoom 3
# show everything again
lysctl output zoom reset
```

With `--json` it prints an empty object.

## cast

Show an output in the dynamic screencasts. It changes what can be changed back.

```sh
lysctl output cast [OUTPUT] [OPTION]...
```

A dynamic screencast goes on without a stop when it is pointed at something else.

| Argument | Meaning |
| --- | --- |
| `OUTPUT` | The name of the output, the focused one when left out |

With `--json` it prints an empty object.

## frames

Count the frames each output has shown. It changes nothing.

```sh
lysctl output frames [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].output` | string |
| `[].flips` | integer |

## brightness

Print or set how bright an output is. It changes what can be changed back.

```sh
lysctl output brightness [LEVEL] [OPTION]...
```

Without LEVEL the brightness is printed. A change stops at the lowest level that the config of lys-shell allows, and the level it reached is printed.

| Argument | Meaning |
| --- | --- |
| `LEVEL` | The level from 0 to 100, or a step such as +5 or -10 |

| Option | Meaning |
| --- | --- |
| `-o, --output STRING` | The name of the output, the focused one when left out |

```sh
# set the focused output to 50%
lysctl output brightness 50
# raise it by 10 points
lysctl output brightness +10
# lower another one by 10 points
lysctl output brightness -10 --output DP-1
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `brightness` | integer |

## resume-auto-brightness

Let the light in the room set the brightness again. It changes what can be changed back.

```sh
lysctl output resume-auto-brightness [OPTION]...
```

Automatic brightness pauses when the brightness is changed by hand.

With `--json` it prints an empty object.

## night-light

Print or set whether the outputs show warmer colours for the night. It changes what can be changed back.

```sh
lysctl output night-light [STATE] [OPTION]...
```

Without STATE it is printed, with the colour temperature while it is on. A schedule turns it on or off again at its next change.

| Argument | Meaning |
| --- | --- |
| `STATE` | Turn it on or off, or switch between the two (on, off, toggle) |

```sh
# turn it on, or off when it is on
lysctl output night-light toggle
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `night_light` | boolean |
| `temperature_kelvin` | integer, left out when empty |

## preview-night-light

Show a colour temperature for 5 seconds. It changes what can be changed back.

```sh
lysctl output preview-night-light KELVIN [OPTION]...
```

Afterwards the outputs show what they did before, the night light when it is on.

| Argument | Meaning |
| --- | --- |
| `KELVIN` | The colour temperature, from 1000, the warmest, to 20000 |

```sh
# see how warm 3000 kelvin is
lysctl output preview-night-light 3000
```

With `--json` it prints an empty object.

</div>
