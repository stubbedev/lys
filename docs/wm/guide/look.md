# Look and motion

Corners, gaps, shadows and animations are on from the start. Change any of them
here; the colours follow the [theme](/shell/guide/themes).

In Settings, open **Windows**, **Shadow & Blur** or **Motion**, which show a
preview. The yaml goes in
[`~/.config/lys-wm/config.yaml`](./getting-started#configure).

## Change gaps, borders and corners

```yaml
gaps: {inner: 4, outer: 0}
borders: {width: 2}
decoration: {rounding: 12}
```

For the space around a window that is alone, see
[Drop the gaps for a lone window](./workspaces#drop-the-gaps-for-a-lone-window).

## Color the borders

The focused window's border has the accent colour of the theme. A colour of your
own, or a gradient:

```yaml
borders:
  active: {colors: [mauve, blue], angle: 45}
  inactive: "#ffffff14"
```

The names are those of [Catppuccin Mocha](https://catppuccin.com/palette), and
`accent`.

## Make windows see-through

```yaml
decoration:
  inactive_opacity: 0.9
  blur: {enabled: true, size: 6, passes: 2}
```

For one app, use [a rule](./rules#change-how-one-app-looks).
[`decoration.blur`](/wm/config#decoration-blur) has tints, grain and glass edges.

## Point out the focused window

```yaml
decoration:
  dim_inactive: true
  dim_strength: 0.2
```

## Slow down or turn off animations

```yaml
animations:
  enabled: true
  events:
    global: {curve: ease_out, duration: 200}
    workspaces: {style: fade}
```

`enabled: false` turns all of them off. `reduced_motion: true` keeps the fades and
drops the movement, and the Shell and apps follow it.
[`animations`](/wm/config#animations) lists every event and style.

## Give floating windows a title bar

```yaml
titlebars:
  floating: true
  side: right
  buttons: [minimize, maximize, close]
```

<Shot name="wm-titlebar" alt="A floating terminal with its title and three round buttons on top" />

Apps that draw a title bar of their own keep it.

## Recolour the whole screen

A [screen shader](/wm/shaders) changes everything a display shows, for grayscale
or sharper text.

::: details When blur or shadows are missing
On a machine without a GPU driver, blur starts off, and on the software renderer
shadows and the sliding workspaces as well. A key you set turns its part back on.
[The default look](/wm/config#the-default-look) has the table.
:::
