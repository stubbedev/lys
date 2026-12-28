# Displays

A display works when you plug it in, at its preferred size and to the right of
the others. Change that in Settings, for now with a command, or for good in the
config.

<Shot name="settings-displays" alt="The Displays page of Settings, with the displays on a canvas to arrange" />

In Settings, open **Displays**, drag the displays into place and press **Apply**.
If you do not confirm within 15 seconds, the old layout comes back.

## Find a display's name

```sh
lysctl output list
lysctl output modes DP-1
```

The names are those of the connectors, such as `eDP-1` for a laptop's panel. The
commands below last until the config is read again.

## Write it in the config

Each display takes the first rule that matches it, and the rule for `"*"` when
none does:

```yaml
outputs:
  - {match: eDP-1, scale: 1.5, position: 0x0}
  - {match: "desc:LG Electronics 27GL850", mode: 2560x1440@144, position: 1920x0}
  - {match: "*"}
```

`desc:` is the start of the display's description, and follows the monitor to
any port. `lysctl output show DP-1 --json | jq -r .description` prints it. The
yaml goes in
[`~/.config/lys-wm/config.yaml`](./getting-started#configure).

## Make everything larger or smaller

```sh
lysctl output scale eDP-1 1.5
```

```yaml
outputs:
  - {match: eDP-1, scale: 1.5}
```

::: details An X11 app is tiny
X11 programs draw at the display's own pixels, sharp but small. To have them
stretched to the right size, a little blurry, set this and log in again:

```yaml
xwayland:
  zero_scaling: false
```
:::

## Place displays beside each other

`position` is the top left corner in scaled pixels. A 2880x1800 panel at scale
1.5 is 1920 wide, so what stands to its right starts at `1920x0`:

```yaml
outputs:
  - {match: eDP-1, scale: 1.5, position: 0x0}
  - {match: DP-1, position: 1920x0}
```

## Set the size and refresh rate

```sh
lysctl output mode DP-1 2560x1440@144
```

```yaml
outputs:
  - {match: DP-1, mode: 2560x1440@144}
  - {match: HDMI-A-1, mode: highres}
```

## Turn a display on its side

```sh
lysctl output rotate DP-1 90
```

```yaml
outputs:
  - {match: DP-1, transform: 90}
```

## Show the same on a projector

```sh
lysctl output mirror HDMI-A-1 eDP-1     # the projector shows the laptop
lysctl output unmirror HDMI-A-1
```

In the config, `mirror: eDP-1` in the rule of the projector.

## Turn a display off

```sh
lysctl output disable HDMI-A-1      # its workspaces move to the others
lysctl output enable HDMI-A-1
lysctl output power off             # dark, the windows stay
lysctl output power on
```

In the config, `disabled: true`.

## Choose where notifications show

The Shell shows notifications and the volume on the primary display:

```sh
lysctl output primary DP-1
```

```yaml
primary_output: DP-1
```

## Keep a workspace on a display

```yaml
workspaces:
  - {id: 1, output: eDP-1, default: true}
  - {id: 2, output: DP-1, default: true}
```

[Workspaces](./workspaces#give-a-workspace-its-own-display-name-or-layout) has
the rest.

## Dim it, or warm it for the night

```sh
lysctl output brightness +10
lysctl output brightness 40 --output DP-1
lysctl output night-light toggle
```

## Close the lid

With another display on, closing the lid turns the panel off and moves its
workspaces over. On battery with no other display the machine sleeps, the way
**Idle** in Settings says. To leave it running:

```yaml
lid_action: ignore
```

This one is read at login. [`lid_action`](/wm/config#lid_action) lists the kinds
of sleep.

## Play games smoothly

```yaml
outputs:
  - {match: DP-1, vrr: fullscreen}
```

`fullscreen` turns adaptive sync on while a game or video fills the display; `on`
keeps it on. For the lowest delay, let a game tear:

```yaml
tearing: true
rules:
  - {app_id: ^cs2$, tearing: true}
```

[Tearing](/wm/config#tearing) needs Linux 6.8 or later.

## Turn on HDR

```yaml
outputs:
  - {match: DP-1, hdr: fullscreen, sdr_brightness: 250}
```

`fullscreen` switches to HDR while one HDR video or game fills the display, `true`
keeps it on. `sdr_brightness` is how bright everything else is then, in cd/m².
Check first that the display can:

```sh
lysctl output show DP-1 --json | jq .capabilities.hdr
```

[HDR](/wm/config#hdr) lists what it needs and what changes while it is on. A
colour profile for a display without HDR goes in `icc`, and
[a screen shader](/wm/shaders) recolours the whole image.

## Use a tablet as a second screen

Create a display that exists only in memory, and stream it with a program such as
Sunshine or wayvnc:

```sh
lysctl output create 2048x1536 --name tablet
lysctl output remove tablet
```

To have it at every login:

```yaml
virtual_outputs:
  - {name: tablet, mode: 2048x1536}
```

## Pick the graphics card

With several cards, `lys-wm` renders on the one the firmware starts with. Name
another, then log in again:

```yaml
gpu: card1
```

[`outputs`](/wm/config#outputs) lists every key of a display.
