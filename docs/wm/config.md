# Config

`~/.config/lys-wm/config.yaml` holds every setting of the window manager. Start
from a copy of the
[built-in config](https://github.com/stubbedev/lys/blob/main/wm/internal/config/default.yaml):

```sh
mkdir -p ~/.config/lys-wm
lys-wm --default-config > ~/.config/lys-wm/config.yaml
lys-wm --check-config          # check your changes
lysctl compositor reload       # apply them
```

- Your file replaces the built-in config. A key you leave out takes the default on
  this page, so a file without `binds` has no keys.
- Saving the file does not apply it. `lysctl compositor reload`, the `reload`
  action and `SIGHUP` do.
- A file with an error is rejected whole, and the running config stays.
- An unknown key is skipped with a warning, and the rest applies.

Errors and warnings show as a red notice on every output, and
`lysctl compositor problems` lists them with file, line and key:

```
config.yaml:12: binds[3].action: bad action: unknown action "teleport"
```

| Flag of `lys-wm` | Effect |
| --- | --- |
| `--config <file>` | Read this file instead; it must exist |
| `--runtime <file>` | Read this override file instead of `runtime.yaml`; it must exist |
| `--check-config` | Load the config and overrides as a reload would, then exit: status 0 and no output when accepted, the errors and status 1 when not |
| `--default-config` | Print the built-in config |
| `--config-schema` | Print the [JSON schema](https://github.com/stubbedev/lys/blob/main/wm/schema/lys-wm-config.schema.json), for editors |
| `--effective-config` | Print, as JSON, every key that is set, with its file, line and value |

## Kinds of values

The JSON schema gives these string keys a `format`:

| Format | Keys | Value | Empty |
| --- | --- | --- | --- |
| `lys-wm-color` | every colour | A palette name or `#rgb[a]` or `#rrggbb[aa]` | Refused |
| `lys-wm-font-file` | `tabs.font` | A TrueType or OpenType file; relative to lys-wm's working directory | The built-in Inter Regular |
| `lys-wm-icon-theme` | `tabs.icon_theme` | An installed freedesktop icon theme's directory name; never a path | `Adwaita` |
| `lys-wm-xkb-layout` | `input.keyboard.layout` | Layout names, comma-separated without spaces: `us,dk` | `XKB_DEFAULT_*`, when every keyboard key is empty |
| `lys-wm-xkb-variant` | `input.keyboard.variant` | One variant per layout, at most as many as layouts; an empty item is that layout's default: `,nodeadkeys` | Each layout's default |
| `lys-wm-xkb-options` | `input.keyboard.options` | `group:option` names, comma-separated without spaces | None |
| `lys-wm-xkb-model` | `input.keyboard.model` | One model name: `pc105` | The rules' default |
| `lys-wm-xkb-rules` | `input.keyboard.rules` | One rules name: `evdev` | `evdev` |
| `lys-wm-drm-device` | `gpu` | `cardN` or `/dev/dri/cardN`; never a render node | Refused; leave the key out |
| `lys-wm-chord` | `binds[].chord`, `submaps.*[].chord` | A [chord](#binds-and-submaps) | Refused |
| `lys-wm-action` | every `action` | An [action](./actions.md) | Refused |
| `lys-wm-command` | `workspaces[].on_created_empty`, `scratchpads.*.exec` | A shell command, run as `exec` runs one | Nothing is run |
| `regex` | `rules[].app_id`, `rules[].title`, `rules[].tag`, `swallow.terminals`, `swallow.except_title` | A Go (RE2) regular expression | Matches everything |

XKB names are those in `/usr/share/X11/xkb/rules/evdev.xml`. A name with a
space or comma, or an empty item in a layout or options list, is an error.

## Runtime overrides

`runtime.yaml` beside the config file is merged over it.
[Settings](/settings/) writes this file, so `config.yaml` can stay read-only.

- Mappings merge key by key.
- A scalar or list replaces the value below it whole.
- `null` (`gaps:` with nothing after it) clears the whole mapping below it.

```yaml
# runtime.yaml
gaps:
  inner: 8
input:
  keyboard:
    layout: us,dk
```

A bad override rejects the whole load. Check one before you use it, and see which
file each key comes from:

```sh
lys-wm --check-config --runtime candidate.yaml
lys-wm --effective-config
```

```json
{
  "layers": [
    {"source": "config", "file": "/home/me/.config/lys-wm/config.yaml"},
    {"source": "runtime", "file": "/home/me/.config/lys-wm/runtime.yaml"}
  ],
  "keys": [
    {"path": ["gaps", "inner"], "source": "runtime", "file": "/home/me/.config/lys-wm/runtime.yaml", "line": 2, "value": 8}
  ]
}
```

`source` is `runtime`, `config`, or `built-in` when there is no `config.yaml`. A key
that is not listed has its default. To fold overrides into a Nix config, move every
key whose `source` is `runtime` there, then delete `runtime.yaml`.

## The default look

Rounded corners, gaps, a soft shadow, a hairline border in the accent colour and
spring animations are on without a config. Some defaults depend on the renderer:

| Renderer | Default look |
| --- | --- |
| Vulkan on a GPU | Everything; blur for clients that ask for it |
| Vulkan on lavapipe or SwiftShader | No blur, the overview's included; `ext_background_effect_v1` is offered without blur |
| Software renderer (`--renderer soft`) | Also no shadow and no animated workspace switch |

A key you set turns its part back on with any renderer.

## outputs

```yaml
outputs:
  - {match: eDP-1, scale: 1.5, position: 0x0}
  - {match: "desc:LG Electronics 27GL850", mode: 2560x1440@144, position: 1920x0}
```

Each output takes the first rule that matches, else the one rule with
`match: "*"`, else its preferred mode at scale 1.

| Key | Value | Default |
| --- | --- | --- |
| `match` | Required. A connector name (`DP-1`), `desc:` plus the start of the EDID make, model and serial (`desc:Samsung Electric Company LC32G5xT`), or `"*"` | |
| `mode` | `preferred`; `highres` (largest, then fastest); `<w>x<h>` (fastest of that size); `<w>x<h>@<hz>` (closest within 1 Hz). A missing mode is reported and the current one kept | `preferred` |
| `position` | `<x>x<y>` logical pixels, or `auto` (right of all others) | `auto` |
| `scale` | 0.25 to 10, in steps of 1/120 | 1 |
| `bitdepth` | `8` or `10`; an output that cannot do 10 stays at 8 and logs it | `8` |
| `vrr` | `off`, `on`, or `fullscreen`: only while one game or video surface (`wp_content_type_v1` or a rule's `content`) alone fills the output | `off` |
| `hdr` | `true`, `false`, or `fullscreen`: only while one surface with an HDR image description alone fills the output, back to SDR a second after. See [HDR](#hdr) | `false` |
| `sdr_brightness` | With `hdr`: cd/m² of SDR white, 1 to 10000 | 203 |
| `hdr_peak` | With `hdr`: display peak in cd/m², 1 to 10000 | EDID, else 400 |
| `icc` | Matrix-shaper ICC profile for an SDR output; absolute, `~/`, or relative to the config file. Runs on the CRTC's colour pipeline where present, else per draw. An unreadable profile is a warning and the output stays sRGB | none |
| `transform` | `normal`, `90`, `180`, `270`, `flipped`, `flipped-90`, `flipped-180`, `flipped-270`. Windows tile in the turned size; absolute pointers, touchscreens and tablets follow; captures stay upright | the connector's `panel orientation`: `180` upside down, `90` left side up, `270` right side up, else `normal` |
| `mirror` | Connector or `desc:` of another output to show, letterboxed. A mirror has no workspaces, is hidden from `wl_output` and the layout, and has `mirror_of` in IPC. Black while nothing matches | none |
| `reserved` | `[top, right, bottom, left]` logical pixels kept free of tiled and maximized windows, on top of what bars reserve | none |
| `disabled` | `true` turns the output off | `false` |
| `shader` | Fragment shader for the final image; see [Screen shaders](./shaders). Re-read on reload | none |
| `hot_corners` | `false` turns every [hot corner](#hot_corners) off here; a mapping of corners replaces those corners here | |

- Tools such as wlr-randr, kanshi and wdisplays, and the `mirror` and `unmirror`
  [actions](./actions), replace these rules until the next reload.
- A change that would leave no output showing the desktop is refused.
- With the lid closed and another output showing, `eDP-*` panels are off and their
  workspaces move over. Without another output they stay on.
- An output that takes no frames for a second, such as a dock that went away, counts
  as unplugged until it works again.

### HDR

```yaml
outputs:
  - match: DP-1
    hdr: true
    sdr_brightness: 250
```

SDR content shows at `sdr_brightness`, HDR content at its own levels. Light above the
display's peak is compressed. The output runs at 10 bits, whatever `bitdepth` says.

The output stays SDR, and the log says why, when one of these is missing:

- the drm or headless backend;
- the connector's `HDR_OUTPUT_METADATA` and `Colorspace`;
- ST 2084 and BT.2020 RGB in the display's EDID;
- a renderer with float targets.

While HDR is on, screen shaders and gamma control are off, and captures are SDR.

Apps get `wp_color_manager_v1` when any output has `hdr: true` or `fullscreen`, or
with top-level `color_management: true` (default `false`), which also shows HDR apps
on SDR outputs. An app's ICC profile must be matrix-shaper with a parametric, gamma
or sRGB curve.

## primary_output {#primary_output}

```yaml
primary_output: desc:Dell Inc. DELL U2720Q
```

Where the [Shell](/shell/) shows notifications and the volume, while their `monitor`
is `"primary"`. It takes a connector name or `desc:` as an [`outputs`](#outputs)
`match` does, but not `"*"`. When several outputs match, the first placed one is
primary. Without a match, shells pick their own: lys-shell the first output.

## virtual_outputs {#virtual_outputs}

Outputs that exist only in memory, to stream a second screen with Sunshine, wayvnc
or RustDesk, or to share a screen at its own size.

```yaml
virtual_outputs:
  - name: tablet
    mode: 2048x1536
```

| Key | Value |
| --- | --- |
| `name` | Required, unique. [`outputs`](#outputs) rules match it like a connector |
| `mode` | Required. `<w>x<h>` or `<w>x<h>@<hz>`; 60 Hz without a rate |

They render only while captured. A reload adds, removes and remakes them, and
`lysctl output remove` refuses them. For one until logout, use
[`lysctl output create`](./guide/displays#use-a-tablet-as-a-second-screen).

## input.keyboard

```yaml
input:
  keyboard:
    layout: us,dk
    options: caps:escape
```

| Key | Value | Default |
| --- | --- | --- |
| `rules`, `model`, `layout`, `variant`, `options` | XKB names, as in `setxkbmap` | `XKB_DEFAULT_*` when all are unset |
| `repeat_rate` | Repeats per second; 0 turns repeat off | 50 |
| `repeat_delay` | Milliseconds before repeat | 300 |
| `sticky_keys` | A modifier tapped alone applies to the next key; tapped twice it locks until tapped again | `false` |
| `slow_keys` | Milliseconds a key must be held to count; 0 is off | 0 |
| `numlock` | Num Lock on at startup and after every reload | `false` |

`lysctl input sticky-keys on|off` and `lysctl input slow-keys <delay>` change them until
the next reload.

## input.pointer, input.touchpad, input.trackpoint and input.devices {#input_devices}

| Section | Applies to |
| --- | --- |
| `input.touchpad` | Touchpads |
| `input.trackpoint` | Pointing sticks |
| `input.pointer` | Mice, trackballs and other pointers |
| `input.devices` | One device by its name, over the three above. `lysctl input list` prints the names |

```yaml
input:
  pointer:
    accel_profile: flat
  touchpad:
    tap: true
    natural_scroll: true
  devices:
    "Logitech MX Master 3":
      scroll_factor: 0.5
```

| Key | Value |
| --- | --- |
| `tap`, `drag_lock` | Bool: tap to click; keep a tap-and-drag after the finger lifts |
| `natural_scroll` | Bool: content follows the fingers; also sets [gesture](#gestures) direction |
| `disable_while_typing` | Bool |
| `middle_emulation` | Bool: left and right together is a middle click |
| `left_handed` | Bool: swap buttons (a tablet: turn it around) |
| `click_method` | `button_areas`, `clickfinger`, `none` |
| `scroll_method` | `two_finger`, `edge`, `on_button_down`, `none` |
| `scroll_button` | Button for `on_button_down`: `left`, `right`, `middle`, `side`, `extra`, `forward`, `back`, `task`, or an evdev code from 1 to 65535 (`275`) |
| `scroll_button_lock` | Bool: a click on `scroll_button` toggles scrolling |
| `tap_button_map` | `lrm` or `lmr`: buttons for one-, two-, three-finger taps |
| `accel_profile` | `adaptive` or `flat`. Default `flat` under `input.pointer`, `adaptive` under `input.touchpad` and `input.trackpoint`; under `input.devices` the device's class |
| `accel_points` | `{step, points}`: libinput custom curve, pointer speeds at device speeds 0, `step`, 2·`step`, … `step` above 0 up to 10000; 2 to 64 `points`, each 0 to 10000. Not with `accel_profile` |
| `accel_speed` | -1 to 1 |
| `scroll_factor` | Above 0, up to 100. Default 1 |
| `disabled_on_external_mouse` | Bool: touchpad off while another pointer is plugged in |

Under `input.devices` a device also takes:

| Key | Value |
| --- | --- |
| `output` | For an absolute device (touchscreen, tablet): the output it covers, by connector or `desc:`. While that output is off the device does nothing |
| `calibration` | `[a, b, c, d, e, f]`: libinput calibration matrix on normalized coordinates |
| `region` | `[x, y, width, height]`, fractions of a tablet's surface, stretched over its output |
| `keyboard` | `rules`, `model`, `layout`, `variant`, `options` for this keyboard alone, replacing the seat's names whole (an unset key takes the XKB default) |

A key that is not set keeps libinput's default. A setting the device lacks is
skipped, and reported when it is under `devices`. None of this applies to `lys-wm`
in a window of another desktop.

## cursor

```yaml
cursor:
  hide_after: 3000
  shake_to_find: true
```

| Key | Value | Default |
| --- | --- | --- |
| `hide_while_typing` | Hide the pointer when a key that is neither a bind nor a lone modifier reaches a window | `false` |
| `hide_after` | Milliseconds without pointer input before hiding; 0 never. Never during a button hold, move, resize, drag or pointer lock | 0 |
| `shake_to_find` | Shaking the mouse grows the pointer to three times its size briefly | `false` |

Any pointer, touch or pen event shows it again. The size of the pointer comes from
`XCURSOR_SIZE`.

## Colours

A colour is a palette name or `#rgb[a]` or `#rrggbb[aa]`. The palette is
[Catppuccin Mocha](https://catppuccin.com/palette) (`mauve`, `crust`,
`surface0`, …) plus `accent`. `palette` adds or overrides names, with
`#rgb[a]` or `#rrggbb[aa]` values:

```yaml
palette:
  accent: "#ff8800"
```

`accent` follows the theme of the [Shell](/shell/guide/themes) at once, or any
portal that publishes `accent-color`. Without one it is `#e0947a`. Set it under
`palette` to pin it.

## borders

| Key | Value | Default |
| --- | --- | --- |
| `width` | Logical pixels, 0 or more | 1 |
| `active` | Colour or gradient | `accent` |
| `inactive` | Colour or gradient | `#ffffff14` |

A gradient is 2 to 10 colours along `angle` degrees, clockwise from left to right:

```yaml
borders:
  active: {colors: [mauve, blue], angle: 45}
```

## decoration

```yaml
decoration:
  rounding: 12
  dim_inactive: true
  dim_strength: 0.2
```

| Key | Value | Default |
| --- | --- | --- |
| `rounding` | Corner radius in logical pixels, 0 or more. Fullscreen windows stay square | 8 |
| `active_opacity` | 0 to 1 | 1 |
| `inactive_opacity` | 0 to 1 | 1 |
| `fullscreen_opacity` | 0 to 1 | 1 |
| `dim_inactive` | Darken every window but the focused one | `false` |
| `dim_strength` | 0 to 1, for `dim_inactive` and `dim_around` | 0.5 |

Opacity multiplies what the client draws; borders stay opaque. A rule's
`opacity` replaces these.

### decoration.shadow

```yaml
decoration:
  shadow: {range: 16, offset: [0, 4], color: "#00000050"}
```

| Key | Value | Default |
| --- | --- | --- |
| `enabled` | Shadow under every non-fullscreen window (see [the default look](#the-default-look)) | `true` |
| `range` | Fade distance in logical pixels, 0 or more | 24 |
| `render_power` | Fade speed, 1 (linear) to 4 | 2 |
| `sharp` | Hard edge, no fade | `false` |
| `offset` | `[x, y]` logical pixels | `[0, 8]` |
| `scale` | Size relative to the window, above 0 up to 1 | 1 |
| `color` | Colour | `#00000060` |
| `color_inactive` | Colour for unfocused windows | `#00000038`, or `color` when set |

### decoration.blur

Blurs what lies behind translucent windows, and behind bars and panels whose
[layer rule](#layer_rules) sets `blur`.

```yaml
decoration:
  inactive_opacity: 0.9
  blur: {enabled: true, size: 6, passes: 2}
```

| Key | Value | Default |
| --- | --- | --- |
| `enabled` | Blur behind every translucent window and its popups, and behind the [switcher](#switcher), whose panel is solid without it | `false` |
| `size` | Distance between taps, logical pixels, 1 or more | 6 |
| `passes` | 1 to 4; each doubles the reach | 2 |
| `xray` | Blur only the `background` and `bottom` layers, one shared blur per output | `false` |
| `live_tiled` | `true` blurs what is behind each tiled window; `false` gives tiled windows the shared background blur | `false` |
| `tint` | Colour over the blurred backdrop | none |
| `saturation` | 0 to 4, CSS `saturate()` | 1.3 |
| `brightness` | 0 to 4, CSS `brightness()` | 1 |
| `contrast` | 0 to 4, CSS `contrast()` | 1 |
| `grain` | Luminance noise, 0 to 1 | 0 |
| `refraction.bezel` | Logical pixels in from the edge where the backdrop bends, 0 or more | 16 when `refraction` is set |
| `refraction.amount` | Logical pixels it looks past the edge, 0 or more | 8 when `refraction` is set |
| `specular.strength` | Rim sheen brightness, 0 to 1 | 0.6 when `specular` is set |
| `specular.width` | Rim width, logical pixels, 1 or more | 1 when `specular` is set |
| `mica.enabled` | Draw translucent window parts over a heavy blur of the `background` and `bottom` layers, shared per output | `false` |
| `mica.size` | As `size` | 16 |
| `mica.passes` | As `passes` | 4 |
| `mica.tint` | Replaces `tint` for mica windows | none |

Apps that ask for blur (`ext_background_effect_v1`) get it whether or not `enabled`
is set, except on a CPU renderer. A window rule's `blur: false` turns it off for
that window.

## drag_preview {#drag_preview}

```yaml
drag_preview:
  snap_windows: true
```

While you drag a window, a translucent rectangle shows where it will land. A floating
window snaps when the pointer is within `snap_distance` of a screen edge that has no
other output behind it:

| Pointer near | Window lands on |
| --- | --- |
| Left or right edge | That half |
| Bottom edge | Bottom half |
| Top edge | Whole usable area |
| A corner | That quarter |

| Key | Value | Default |
| --- | --- | --- |
| `enabled` | Off: no preview and no snapping | `true` |
| `opacity` | Fill opacity, 0 to 1 | 0.25 |
| `blur` | Blur behind the rectangle with `decoration.blur` | `false` |
| `snap_distance` | Logical pixels, 1 or more | 16 |
| `snap_windows` | Floating windows also snap beside (`gaps.inner` apart) or aligned with other floating windows | `false` |
| `drag_switch.width` | Logical pixels from an output edge with no neighbour, 1 or more | 4 |
| `drag_switch.frames` | Frames a drag must be held there, 1 or more | 30 |

Hold a drag at such an edge for `drag_switch.frames` to switch to the previous or
next workspace with it.

## floating

```yaml
floating:
  step: 20
  popup_windows: false
```

| Key | Value | Default |
| --- | --- | --- |
| `step` | Logical pixels `move <dir>` moves a floating window, 1 or more | 40 |
| `popup_windows` | `true` opens [popup windows](#rules) floating | `true` |

At the edge the window crosses to the next output.

## gaps

```yaml
gaps:
  inner: 4
  outer: [0, 8, 8, 8]
```

| Key | Value | Default |
| --- | --- | --- |
| `inner` | Logical pixels between tiled windows, 0 or more | 8 |
| `outer` | Logical pixels to the usable area's edges: one number or `[top, right, bottom, left]`, 0 or more | 8 |

Floating and fullscreen windows ignore gaps.

## animations

```yaml
animations:
  enabled: true
  reduced_motion: false
  curves:
    snappy: {bezier: [0.05, 0.9, 0.1, 1.05]}
    wobbly: {spring: {stiffness: 200, damping: 12, mass: 1}}
  events:
    global: {curve: snappy, duration: 300}
    windows_move: {curve: wobbly}
```

| Key | Value | Default |
| --- | --- | --- |
| `enabled` | Bool | `true` |
| `reduced_motion` | Bool: events marked **still** below happen at once; **fade** and **cross-fade** become plain `ease_out` fades. Reported by `lysctl compositor status` and IPC; lys-shell follows it and publishes it to apps through the portal | `false` |
| `curves` | Named curves: `bezier: [x1, y1, x2, y2]` (x in 0 to 1) or `spring: {stiffness, damping, mass}` (all above 0, `mass` default 1) | |
| `events` | Per event: `enabled`, `curve`, `duration` (milliseconds, above 0; bézier only), `style` | |

Built-in curves, which you cannot redefine: `linear`, `ease`, `ease_in`, `ease_out`,
`ease_in_out` (CSS) and `spring` (stiffness 170, damping 26).

An event takes what you do not set from its parent, else from this table. A
`duration` without a curve runs `ease_out`.

| Event | Default motion | Default style |
| --- | --- | --- |
| `windows_move` | spring 800, 54 | |
| `windows_in` | spring 700, 40 | `popin 92%` |
| `windows_out` | spring 900, 56 | `popin 94%` |
| `windows_minimize` | spring 220, 30 | `genie` |
| `workspaces` | spring 900, 60 | `slide` |
| `scratchpad` | spring 900, 60 | `slidevert` |
| `overview` | spring 300, 34 (a spring unless this event names a curve) | |
| `layers_in` | spring 800, 54 | `fade` |
| `layers_out` | spring 900, 58 | `popin 108%` |
| `fade` | spring 800, 56 | |
| `fade_out` | spring 900, 56 | |
| `snap`, `zoom` | `spring` unless given a curve or duration | |
| `borderangle` | off | `once` |
| others | inherited; `global` is `ease_out` over 250 ms | |

| Event | Parent | Animates | Styles | Reduced motion |
| --- | --- | --- | --- | --- |
| `global` | | Defaults for all | | fade |
| `windows` | `global` | Every window animation | | still |
| `windows_move` | `windows` | A tile moving or resizing. It starts once every window has drawn its new size, 100 ms at most | `morph` (stretches toward its target as a liquid blob), `elastic` (a mouse-dragged window bends like jelly) | still |
| `windows_in` | `windows` | A window appearing | `popin <percent>`, `slide`, `bud` (grows out of the nearest window) | still |
| `windows_out` | `windows` | A window closing | `popin <percent>` (up to 200%: above 100% it grows as it fades), `slide`, `bud` | still |
| `windows_minimize` | `windows` | Minimizing and restoring | `genie` (toward the taskbar's rectangle, else the nearest edge), `fade` | cross-fade |
| `overview` | `global` | The [overview](#overview) opening, closing and rearranging | | still |
| `fade` | `global` | Every fade | | fade |
| `fade_in` | `fade` | A window or the lock screen fading in, the desktop at login, and an output that powers on | | fade |
| `fade_out` | `fade` | A window or the lock screen fading out, and an output that powers off | | fade |
| `fade_switch` | `fade` | Active/inactive opacity change | | fade |
| `fade_dim` | `fade` | `dim_inactive` coming and going | | fade |
| `fade_shadow` | `fade` | Shadow `color`/`color_inactive` change | | fade |
| `borderangle` | `global` | A gradient border's angle | `once` (one turn on focus change), `loop` (one turn per `duration`, continuously) | still |
| `workspaces` | `global` | Switching an output's workspace | `slide`, `slidevert`, `fade`, `popin <percent>`, `goo` | cross-fade |
| `scratchpad` | `global` | A [scratchpad](#scratchpads) showing or hiding | `slidevert`, `fade`, `popin <percent>` | cross-fade |
| `layers` | `global` | Every layer-shell surface animation | | fade |
| `layers_in` | `layers` | A layer surface mapping | `slide`, `popin <percent>`, `fade` | cross-fade |
| `layers_out` | `layers` | A layer surface unmapping | `slide`, `popin <percent>` (up to 200%: above 100% it grows as it fades), `fade` | cross-fade |
| `snap` | `windows` | The [drag preview](#drag_preview) moving | | still |
| `fade_snap` | `fade` | The drag preview appearing and going | | fade |
| `zoom` | `global` | The `zoom` action changing magnification | | still |

The `zoom` [action](./actions.md) magnifies an output around the pointer, up to 16×.
Captures show it unzoomed.

## gestures

Touchpad swipes, pinches and holds, and [touchscreen](#touchscreens) swipes. Any
other gesture goes to the window under the pointer.

```yaml
gestures:
  distance: 400
  swipe:
    - {fingers: 3, direction: horizontal, drive: workspaces}
    - {fingers: 4, direction: up, action: exec ghostty}
  pinch:
    - {fingers: 3, direction: in, action: kill}
    - {fingers: 2, modifiers: SUPER, direction: both, drive: zoom}
  hold:
    - {fingers: 4, action: fullscreen}
```

| Key | Value | Default |
| --- | --- | --- |
| `swipe` | List of entries. Setting it replaces the default; `[]` turns swipes off | 3 fingers `horizontal` drive `workspaces`, `vertical` drive `overview`; with `workspaces` style `slidevert`, only `vertical` drive `workspaces` |
| `pinch` | List of entries | none |
| `hold` | List of entries | none |
| `distance` | Unaccelerated touchpad units for one whole swipe (about 12 per mm), above 0 | 400 |

Each entry:

| Key | Value |
| --- | --- |
| `fingers` | Required. Swipe at least 3, pinch at least 2, hold at least 1 |
| `direction` | Required for swipes and pinches, not allowed for holds. Swipe: `left`, `right`, `up`, `down`, `horizontal`, `vertical`, `any` (only with `move`/`resize`). Pinch: `in`, `out`, `both` |
| `modifiers` | Optional, as in a chord (`SUPER + CTRL`). With modifiers, fires only with exactly those held, ahead of an entry without |
| `action` | Any [action](./actions.md) except `movewindow` and `resizewindow` |
| `drive` | Instead of `action`, follow the fingers: `workspaces` (swipe, `horizontal`/`vertical`), `overview` (swipe, `up`/`down`/`vertical`), `view` (swipe, `horizontal`), `move` and `resize` (swipe, `any`), `zoom` (pinch, `both`) |
| `scope` | Only with `drive: overview`: `workspace` (default), `output` or `app` |

Two entries that can match the same movement are an error. While the screen is locked
or a window inhibits shortcuts, gestures go to the window.

| `drive` | Follows your fingers to |
| --- | --- |
| `workspaces` | The next or previous workspace; past halfway it goes there when you let go |
| `overview` | The open overview: up for `up` and `vertical`, down for `down` |
| `view` | The next columns of a [scrolling workspace](#layout-and-scroll) |
| `zoom` | A zoom from 1 to 16 |
| `move`, `resize` | Another place or size of the window |

Swipes move the content. For the other direction set `natural_scroll: false` for the
touchpad.

### Touchscreens

```yaml
gestures:
  edge_width: 16
  touch:
    - {edge: bottom, drive: overview}
    - {fingers: 3, direction: horizontal, drive: workspaces}
    - {fingers: 4, direction: any, drive: move}
```

| Key | Value |
| --- | --- |
| `edge_width` | Pixels from an output edge where an `edge` swipe starts, 1 or more. Default 16 |
| `touch[].edge` | `top`, `bottom`, `left`, `right`: one finger swiping in from that edge; no `direction` |
| `touch[].fingers` | Instead of `edge`: 3 to 10 fingers anywhere, with a `direction` as for touchpad swipes |
| `touch[].action`, `touch[].drive` | As for touchpad swipes; no `zoom` |

The window gets the touches until the swipe is about 12 pixels long. Then lys-wm takes
them over.

## hot_corners {#hot_corners}

```yaml
hot_corners:
  top_left: {action: overview toggle}
  bottom_right: {action: global dev.stubbe.lys.shell:dashboard, modifiers: SUPER}
  pressure: 80
  fullscreen: false
```

| Key | Value | Default |
| --- | --- | --- |
| `top_left`, `top_right`, `bottom_left`, `bottom_right` | `{action, modifiers}`: any [action](./actions.md) but `movewindow`/`resizewindow`; optional `modifiers` must be held. `false`: off | off |
| `pressure` | Unaccelerated pointer units of push into the corner before it fires, above 0 | 80 |
| `fullscreen` | Fire while a fullscreen window has focus | `false` |

A corner fires again once the pointer has left it. Corners beside another output never
fire, nor does any while the screen is locked or a game holds the pointer. [`outputs[].hot_corners`](#outputs) overrides them per output.

## overview

```yaml
overview: {blur: true, dim: 0.5}
binds:
  - {chord: SUPER + Tab, action: overview toggle}
  - {chord: SUPER + SHIFT + Tab, action: overview toggle output}
```

| Key | Value | Default |
| --- | --- | --- |
| `blur` | Blur the layers below the windows, independent of `decoration.blur.enabled` | `true` on a GPU, `false` on a [slower renderer](#the-default-look) |
| `dim` | How far those layers darken, 0 to 1 | 0.35 |

The [overview](./guide/workspaces#see-everything-at-once) shows all windows side by
side under a strip of the workspaces. Built-in bind: `SUPER + Tab`.

`overview [toggle|show|hide] [workspace|output|app]`:

| Scope | Shows |
| --- | --- |
| `workspace` | Default. The shown workspace's windows |
| `output` | Every workspace of each output, grouped and labelled; dropping a window on another group moves it there |
| `app` | Windows sharing the focused window's `app_id`, from everywhere, on the focused output |

`toggle` with another scope switches the open overview. Typing filters by title and
`app_id`. Minimized windows wait in a row at the bottom. Binds with modifiers still
run.

| Input | Does |
| --- | --- |
| Hover | Rings a window and shows its title, or highlights a thumbnail |
| Click a window | Focuses (or restores) it and closes |
| Click a thumbnail | Shows that workspace; on the shown one, closes |
| Click `+` | Shows the lowest free workspace number |
| Click elsewhere, `Escape` | Closes; `Escape` first clears a filter |
| Drag a window onto a thumbnail, `+` or another output | Moves it there with its dialogs |
| Arrow keys, then `Return` or `Alt + Space` | Move the ring, then act as a click |
| `Down` with nothing below, `Up` with nothing above | Switch to the `app` scope for the ringed window, and back |
| Printable keys, `BackSpace` | Edit the filter |
| `Tab`, `Shift + Tab` | Next or previous window, wrapping |
| `Alt + 1` … `Alt + 9`, `Alt + 0` | Show that workspace (`0` is 10) |
| `Delete`, `Alt + x` | Close the ringed window |
| `Shift + Left`, `Shift + Right` | Move the ringed window to the workspace one below or above |
| Touch | As the pointer, first finger |

During a drag from an app, hold it over a thumbnail or a window to go there.

## switcher

```yaml
switcher: {open_delay: 0}
binds:
  - {chord: ALT + Tab, action: switcher next}
  - {chord: ALT + grave, action: switcher next app}
```

| Key | Value | Default |
| --- | --- | --- |
| `open_delay` | Milliseconds the modifiers must be held before the preview strip shows, 0 or more | 150 |

The `switcher` action is Alt-Tab over all windows, the last used first;
`switcher next app` keeps to the focused app. Let go of the modifiers to focus the
selection, or press `Escape` to cancel. A quick tap goes to the previous window
without showing the strip.

## tabs

```yaml
tabs:
  height: 28
  active: {background: mauve, text: crust}
```

| Key | Value | Default |
| --- | --- | --- |
| `height` | Logical pixels, 1 or more | 24 |
| `padding` | Between strip and windows, 0 or more. At 0 strip and window share one outline | 0 |
| `text_height` | 1 or more | 11 |
| `text_padding` | 0 or more | 8 |
| `font` | A TrueType or OpenType file; one that cannot be read or loaded fails the config | The built-in Inter Regular |
| `icon_theme` | Freedesktop icon theme name | `Adwaita` (then `hicolor`) |
| `active`, `inactive`, `urgent` | `{background, text}`; a colour left out keeps its default | `accent`/`crust`, `surface0`/`text`, `red`/`crust` |

Tabs at least four icons wide show the window's `xdg_toplevel_icon_v1` icon.

## titlebars

```yaml
titlebars: {floating: true, side: right}
```

A title bar on floating windows, off by default. Apps that draw their own keep it.
The buttons are coloured dots that show their glyphs under the pointer.

| Key | Value | Default |
| --- | --- | --- |
| `floating` | `true` turns bars on | `false` |
| `height` | Logical pixels, taken from the floating rect, 1 or more | 24 |
| `buttons` | Any of `minimize`, `maximize`, `close`, in order, each once | `close`, `minimize`, `maximize` |
| `side` | `right` or `left` | `left` |
| `double_click` | `maximize` toggles maximize; `float` tiles the window | `maximize` |
| `active`, `inactive`, `urgent` | `{background, text}`; a colour left out keeps its default | `#1c1c2c`/`#d4d6e8`, `#1c1c2c`/`#8a8ca4`, `red`/`crust` |
| `lights.close`, `lights.minimize`, `lights.maximize` | Colour of that button's dot | `#e46870`, `#e0b870`, `#68c898` |

Drag the bar to move the window, or middle-click it to minimize. A right click sends
the `window_menu` [IPC event](./ipc#events).

## layout and scroll

```yaml
layout: tree
scroll:
  presets: [0.333, 0.5, 0.667, 1280px]
  center: never
```

| Key | Value | Default |
| --- | --- | --- |
| `layout` | `tree` (splits and tab groups) or `scroll` (a strip of columns): a new workspace's layout. A workspace rule's `layout` wins; `setlayout` converts | `tree` |
| `scroll.presets` | Non-empty list of widths `columnwidth` cycles: shares above 0 up to 1, or pixels (`1280px`) | `[1/3, 0.5, 2/3]` |
| `scroll.center` | When the view scrolls to the focused column: `never` (just enough to show it), `always`, `on-overflow` (when not wholly shown) | `never` |

In `scroll`, a new window opens as a column right of the focused one, half the output
wide. [Scroll through columns](./guide/windows#scroll-through-columns) has the keys.

## autotile

```yaml
autotile:
  min_trigger: 600
  divisor: 2
```

| Key | Value | Default |
| --- | --- | --- |
| `enabled` | Bool | `true` |
| `ephemeral` | Groups autotile creates dissolve at one window | `true` |
| `min_trigger` | Pixels, 0 or more | 400 |
| `divisor` | 1 or more | 3 |

When one more column would be narrower than `min_trigger`, or than the output's width
divided by `divisor`, the new window opens under the focused one.

## binds and submaps

```yaml
binds:
  - chord: SUPER + SHIFT + Q
    action: kill
  - {chord: SUPER + R, action: submap resize}
  - {chord: SUPER, action: global shell:launcher, description: Open the launcher}
  - {chord: SUPER + L, action: exec lock, long_press: 600}
  - {chord: XF86AudioPlay, action: exec lysctl media toggle, flags: [pass]}
  - {chord: XF86AudioStop, action: exec lysctl media stop, flags: [pass]}
  - {chord: SUPER + mouse_down, action: workspace e+1, cooldown: 150}
submaps:
  resize:
    - {chord: Right, action: resizeactive 20 0, flags: [repeating]}
    - {chord: Escape, action: submap reset}
```

| Key | Value |
| --- | --- |
| `chord` | Required. Modifiers and a trigger joined by `+` |
| `action` | Required. See [actions](./actions.md). `submap <name>` must name a defined submap |
| `flags` | List of flags, below |
| `long_press` | Milliseconds, 1 or more: fire on release only if held that long |
| `cooldown` | Milliseconds, 1 or more: ignore the bind within that time of its last firing |
| `description` | Text listed by `lysctl compositor binds` and the IPC `binds` query |

| Part of a chord | Takes |
| --- | --- |
| Modifier | `SUPER` (`MOD4`, `WIN`, `LOGO`), `SHIFT`, `CTRL` (`CONTROL`), `ALT` (`MOD1`) |
| Key | A keysym of the first layout: `Return`, `Q`, `XF86AudioRaiseVolume` |
| Mouse | `mouse:<code>`, where `mouse:272` is the left button; `mouse_up` and `mouse_down` for the wheel |

A modifier alone (`SUPER`, `SUPER_L`, `ALT_R`) fires when you let go of it without
pressing anything else. Two binds with the same chord are an error.

| Flag | Effect |
| --- | --- |
| `locked` | Works while the session is locked |
| `repeating` | Repeats at the keyboard repeat rate while held |
| `release` | Fires on release, only if nothing else was pressed in between |
| `pass` | The focused window gets the input too |
| `inhibit_proof` | Runs while a window inhibits shortcuts |

A bind that fires on release cannot repeat. Virtual machines and remote desktops
inhibit shortcuts: only `locked` and `inhibit_proof` binds run in them.

## client_hotkeys {#client_hotkeys}

```yaml
client_hotkeys: true
```

Default `false`. Lets apps bind keys that work in every window, through the
experimental `xx_hotkey_v1` protocol. A key needs `CTRL`, `ALT` or `SUPER`, unless it
types no text. Keys of your `binds` or of another app are refused, and sandboxed apps
cannot ask.

## focus

```yaml
focus:
  follows_mouse: off
  warp_pointer: on_keyboard_focus
  on_activate: urgent
```

| Key | Value | Default |
| --- | --- | --- |
| `follows_mouse` | `always`: hover focuses; `loose`: as `always`, but after focus moves another way the pointer must enter a different window first; `off`: click to focus | `loose` |
| `raise_on_hover` | Hover focus also raises a floating window | `false` |
| `warp_pointer` | `off`; `on_keyboard_focus`: centre the pointer on a window a key bind focuses; `on_workspace_switch`: only when a key bind changes the shown workspace or output | `off` |
| `on_close` | After the focused window closes, focus `next` (the last used before it) or `under_pointer` | `next` |
| `on_activate` | `focus` or `urgent`: what a valid `xdg_activation_v1` request does | `focus` |

An app may take the focus only right after you clicked or typed in the window that
asks for it. Otherwise its window is marked urgent. A program you start opens on the
workspace you started it from.

## fullscreen

```yaml
fullscreen: {new_window: take_over}
```

| Key | Value | Default |
| --- | --- | --- |
| `new_window` | A window opening where another is fullscreen or maximized: `behind` (the other keeps focus), `take_over` (gets the state), `exit` (state ends, new window focused) | `behind` |

`fullscreen on fake` tells a window it is fullscreen while it stays in its
tile.

## layer_rules {#layer_rules}

```yaml
layer_rules:
  - {namespace: ^lys-shell-notification-popup$, block_out_from: screencast}
```

Rules for bars, panels, notifications and wallpapers. Later rules override earlier
ones, and `lysctl compositor layers` lists the namespaces.

| Key | Value |
| --- | --- |
| `namespace` | Required. Regular expression on the namespace |
| `enabled` | `false`: the rule is checked but not applied. Default `true` |
| `blur` | `true`: blur behind the surface and its popups with `decoration.blur` |
| `blur_alpha_threshold` | 0 to 1: blur only under texels with alpha above it |
| `animation` | `false`, or `{in: <style>, out: <style>}` with `layers_in`/`layers_out` styles |
| `shadow` | `true`: shadow as `decoration.shadow` |
| `rounding` | Corner radius in pixels, 0 or more |
| `opacity` | 0 to 1 |
| `dim_around` | `true`: darken everything below by `decoration.dim_strength` |
| `block_out_from` | `screencast` or `capture`, as for windows |

Screenshots by lys count as screenshots; a capture by another tool counts as a
screencast, unless it declares itself with `lys_capture_hint_v1`.

## workspaces

```yaml
workspaces:
  - {id: 1, output: "desc:LG Electronics 27GL850", default: true, persistent: true}
  - {id: 9, name: chat, output: eDP-1, on_created_empty: vesktop}
  - {match: single_tiled, gaps: {inner: 0, outer: 0}, borders: {width: 0}, rounding: 0}
```

A rule has exactly one of `id` (a workspace number, 1 or more) or `match`
(`single_tiled`, `fullscreen` or `any`). `match` rules apply after `id` rules,
in order, and take only the look keys.

| Key | Value |
| --- | --- |
| `output` | Connector or `desc:`: the workspace is created there and returns there |
| `default` | `true`: the output shows it first. Needs `output` |
| `persistent` | `true`: exists from startup and is never dropped |
| `name` | Unique; a letter, then letters, digits, `-` or `_`; not `previous` or `empty`. Accepted by `workspace` and `movetoworkspace` |
| `on_created_empty` | Command run each time the workspace is shown empty |
| `layout` | `tree` or `scroll` |
| `gaps`, `borders.width`, `rounding`, `shadow` | Look instead of `gaps`, `borders.width`, `decoration.rounding`, `decoration.shadow.enabled`; window rules still win |

## swallow

```yaml
swallow:
  terminals: ^(com\.mitchellh\.ghostty|foot|kitty|Alacritty|org\.wezfurlong\.wezterm)$
  except_title: wev|lazygit
```

| Key | Value |
| --- | --- |
| `terminals` | Regex on `app_id`. Without it nothing swallows |
| `except_title` | Regex on the new window's title: these never swallow |

A window started from a matching terminal takes its place until it closes. Floating
windows, dialogs, windows that a rule places and sandboxed apps do not.
`lysctl window swallow toggle` shows the terminal again.

## scratchpads

```yaml
scratchpads:
  term: {exec: ghostty --class=dev.stubbe.dropterm, size: 60%x50%}
  music: {exec: spotify, hide_on_workspace_switch: false}
```

| Key | Value | Default |
| --- | --- | --- |
| `exec` | Command run when toggled while empty; its window lands in the scratchpad | none |
| `size` | `<w>%x<h>%`, each 1% to 100% of the usable area, centred | whole area |
| `hide_on_workspace_switch` | Hide when the output switches workspace | `true` |

```yaml
binds:
  - {chord: SUPER + grave, action: scratchpad toggle term}
  - {chord: SUPER + SHIFT + grave, action: movetoscratchpad term}
```

`movetoworkspace` takes a window out again. A scratchpad without `exec` needs no entry
here.

## showdesktop

```yaml
showdesktop: {peek: 5}
binds:
  - {chord: SUPER + D, action: showdesktop toggle all}
```

| Key | Value | Default |
| --- | --- | --- |
| `peek` | Percent of the output's width left visible of each window, 1 to 50 | 2 |

`showdesktop` slides the windows to the edges of the screen. Click one, or run the
action again, to bring them back.

## rules

```yaml
rules:
  - {app_id: ^steam$, float: true}
  - {app_id: ^steam$, title: ^Friends List$, size: 400x900}
  - {app_id: ^(discord|spotify)$, workspace: 9 silent, output: eDP-1}
  - {app_id: ^keepassxc$, title: Unlock, focus: false, position: center}
  - {app_id: ^steam_app_, fullscreen: false, suppress: [fullscreen]}
  - {initial_title: ^Picture-in-Picture$, float: true, size: 25%x25%, position: 74%x72%, pin: true}
```

Later rules override earlier ones, and a rule needs at least one matcher.
`enabled: false` keeps a rule in the file without applying it.
`lysctl window set 7 border '{width: 4}'` gives one window a key until it closes.

| Matcher | Matches |
| --- | --- |
| `app_id`, `title` | [RE2](https://github.com/google/re2/wiki/Syntax) regex. For X11, `app_id` is the `WM_CLASS` class |
| `tag` | Regex on the `xdg_toplevel_tag_v1` tag; the empty string without one |
| `initial_app_id`, `initial_title` | Regex on the values the window opened with |
| `xwayland` | `true` X11, `false` Wayland |
| `is_floating`, `is_focused`, `is_fullscreen`, `is_urgent`, `is_captured` | Bool state, re-checked when it changes |
| `exclude` | A non-empty mapping of matchers; matching windows are dropped |

Placement, applied once, when the window opens:

| Key | Value |
| --- | --- |
| `float`, `tile` | `true` (not both): where a new window goes |
| `workspace` | `<n>` (open there and follow) or `<n> silent` |
| `output` | Connector or `desc:`: open on its shown workspace |
| `focus` | `false`: open without focus or urgency |
| `fullscreen`, `maximized` | `true` opens so; `false` refuses the app's request to open so |
| `position` | Floating: `center`, `cursor`, or `<x>x<y>` in pixels or percent of the usable area |
| `size` | `<w>x<h>` in pixels or percent of the usable area, above 0 |
| `group` | `tab`, `h` or `v`: open inside the focused window's group of that layout |
| `suppress` | List of `fullscreen`, `maximize`, `activate`: always ignore those requests |
| `pin` | `true`: pinned to every workspace of its output, floating |
| `remember` | `true`: a floating window opens where the last one of its app ID closed, with its size. Forgotten when lys-wm exits |

Properties, held while the rule matches:

| Key | Value |
| --- | --- |
| `border` | `{active, inactive, width}`, each optional, as in `borders` |
| `rounding` | Pixels, 0 or more |
| `shadow` | Bool |
| `dim_inactive` | Bool |
| `dim_around` | `true`: darken everything below by `decoration.dim_strength` |
| `opacity` | 0 to 1, focused or not |
| `blur` | Bool, for the window and its popups; `false` also ignores client blur regions and mica |
| `mica` | Bool |
| `blur_look` | `decoration.blur` look keys: `tint`, `saturation`, `brightness`, `contrast`, `grain`, `refraction`, `specular` |
| `animation` | `false`, or `{in: <style>, out: <style>}` with `windows_in`/`windows_out` styles |
| `idle_inhibit` | `visible`, `focus` or `fullscreen`: block idle while the window is shown, focused, or fullscreen |
| `vrr` | `true`: adaptive sync on its output while shown |
| `tearing` | Bool, overriding `wp_tearing_control_v1` (see [tearing](#tearing)) |
| `content` | `none`, `photo`, `video`, `game`, overriding `wp_content_type_v1` (affects `vrr: fullscreen` and tearing) |
| `on_activate` | `focus`, `urgent` or `ignore`, overriding [`focus.on_activate`](#focus) |
| `scroll_factor` | Above 0, up to 100 |
| `min_size`, `max_size` | `<w>x<h>` pixels, above 0 |
| `keep_aspect` | Bool: resizing a floating window keeps its aspect |
| `touch_gestures` | `false`: no [touch gesture](#touchscreens) claims touches starting on it |
| `block_out_from` | `screencast`: black in screencasts but not screenshots; `capture`: black in every capture |
| `above_layers` | `true`: a floating window stays above bars and panels, but below notifications and the lock screen |

These windows float without a rule. A rule with `tile: true` tiles one:

- windows with a parent or a fixed size, and X11 dialogs;
- popups that browsers and Electron apps open beside their main window, such as a
  sign-in. They ask for another kind of title bar than the main window.
  `floating.popup_windows: false` tiles them all;
- lys's Quick Look (`dev.stubbe.lys.QuickLook`), with `remember` and `above_layers`;
- lys's notes (`dev.stubbe.lys.Note`), with `pin` and `remember`.

## env and autostart

```yaml
env:
  QT_QPA_PLATFORM: wayland;xcb
autostart:
  - waybar
```

`env` reaches everything lys-wm runs. `XDG_CURRENT_DESKTOP=lys-wm`,
`XDG_SESSION_DESKTOP=lys-wm` and `XDG_SESSION_TYPE=wayland` are set unless you override
them. `WAYLAND_DISPLAY`, `DISPLAY` and `LYS_WM_SOCKET` are refused. `XCURSOR_*` also
sets the pointer of lys-wm itself.

Each `autostart` command runs once, with `sh -c`. Both keys are read at login; a reload
does not change them.

## xwayland

```yaml
xwayland:
  zero_scaling: false
```

| Key | Value | Default |
| --- | --- | --- |
| `enabled` | `false`: no X sockets, `DISPLAY` unset | `true` |
| `zero_scaling` | X programs see outputs at physical resolution, scale 1 (sharp, small on scaled outputs). `false`: X windows are stretched (right size, blurry) | `true` |

Xwayland starts with the first X11 program and stops 10 to 20 seconds after the last
one. Both keys are read at login.

## tearing

```yaml
tearing: true
rules:
  - {app_id: ^cs2$, tearing: true}
```

Default `false`. When `true`, a window that fills an output may tear, for the lowest
delay, if a rule says `tearing: true`, the app asks for it, or it is a game that says
nothing. A rule with `tearing: false` keeps it in step with the display. Needs Linux
6.8 or later.

## hidden_frame_rate {#hidden_frame_rate}

```yaml
hidden_frame_rate: 5
```

Default 15, a positive integer: how often per second a window that nobody sees may draw.
After two seconds hidden it draws nothing until it is shown again.

## power_saver_frame_rate {#power_saver_frame_rate}

```yaml
power_saver_frame_rate: 0
```

Default 60, an integer 0 or more; 0 is off. While the power profile is `power-saver`:

- a faster output shows every second, third or later frame, to stay at or below this
  rate;
- the laptop's panel (`eDP-*`) switches to its slowest mode of the same size at or
  above it;
- `hdr: true` on that panel acts as `hdr: fullscreen`.

## hold_opening {#hold_opening}

```yaml
hold_opening: true
```

Default `false`: a new window shows at once, and its neighbours are stretched until
they have drawn their new size. `true` waits up to 100 ms for them first.

## lid_action {#lid_action}

```yaml
lid_action: suspend-then-hibernate
```

What happens when you close the lid on battery with no other display on:

| Value | Effect |
| --- | --- |
| `desktop` | Default. Sleeps as [`idle.suspend-action`](/shell/config/idle) of the Shell says, and follows a change at once. Without the Shell, as `auto` |
| `auto` | `suspend-then-hibernate` where logind can, else `suspend` |
| `suspend`, `hibernate`, `hybrid-sleep`, `suspend-then-hibernate` | That sleep, whatever the desktop says |
| `ignore` | Nothing |
| `logind` | Leaves the lid to logind's `HandleLidSwitch` |

Read at login.

## gpu

```yaml
gpu: card1
```

The graphics card that renders, `cardN` or `/dev/dri/cardN`. Default: the one the
firmware starts with if it can render, else the first that can. Read at login.

## Locking

Any locker that speaks `ext-session-lock-v1` works. While locked, only it shows and
gets input, and only `locked` binds run. If the locker dies, the session stays locked
on a red screen.

## Session

`lys-wm --systemd` runs the session with the systemd user manager. Use it from a login
screen, and not for `lys-wm` in a window of another desktop.

- `env`, `PATH`, `WAYLAND_DISPLAY`, `DISPLAY` and `LYS_WM_SOCKET` reach user services
  and D-Bus activation.
- `lys-wm-session.target` starts, and with it the units of
  `graphical-session.target` and the XDG autostart entries. `Hidden=true` turns an
  entry off; `X-GNOME-Autostart-enabled` is ignored.
- Each command lys-wm runs gets a scope of its own under `app.slice`:

  ```sh
  systemctl --user list-units 'app-lys*wm-*.scope'
  ```

- On exit the target stops, and the user manager gets its environment back.

The package installs `lys-wm-portals.conf`, routing every portal to lys-shell's
backend alone. Portal backends are D-Bus activated, so they need `--systemd`.
