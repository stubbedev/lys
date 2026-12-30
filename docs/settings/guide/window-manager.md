# Window manager settings

Displays, shortcuts, windows and input devices. These pages show while `lys-wm` is
installed, and a running session takes each change at once.

<Shot name="settings-tiling" alt="The Tiling & Tabs page" />

## Arrange your displays

<Shot name="settings-displays" alt="The Displays page with the arrangement and the selected display's settings" />

1. Open **Displays** and drag the displays to where they stand. **Identify** shows each
   one's name on it.
2. Select one to turn it on or off, or to set its resolution, refresh rate and scale.
3. Press **Apply**, then **Keep** on the question every display shows. Without an answer
   the layout goes back after 15 seconds.

**Primary display** makes the selected one the display where the shell shows the OSD and
notifications.

From a terminal, until the window manager reads its config again:

```sh
lysctl output list
lysctl output scale DP-1 1.5
lysctl output primary DP-1
```

## Add or change a shortcut

<Shot name="settings-keys" alt="Keyboard Shortcuts, each with its keys beside what it does" />

**Keyboard Shortcuts** lists each shortcut by what it does, with its keys beside it. The
search field finds one by what it does or by its keys.

To add one, record its keys and pick the action. The action's arguments are a form: a
direction, a workspace, or for a command an app or a line of your own.

Keys used twice are marked on both rows. **Replace** keeps the one you are at. A shortcut
that differs from the built-in one has a button that puts it back.

In the config file:

```yaml
# ~/.config/lys-wm/config.yaml
binds:
  - chord: SUPER + E
    action: exec lys-files
    description: Open Files
```

::: warning
Add to the `binds` that are there: a `config.yaml` replaces the built-in config, so one
without `binds` has no shortcuts. [Keys](/wm/guide/keys) has more examples.
:::

## Give keys another meaning for a while

A mode is a set of shortcuts that work until you leave it, such as arrows that resize.
Press **Add mode**, name it and record the keys that enter it. Settings adds **Escape** to
leave it. Its shortcuts are listed under its name.

Renaming a mode renames every shortcut that enters it. Deleting one asks first, then drops
those shortcuts too.

## Set up one mouse, touchpad or keyboard on its own

**Mouse & Touchpad** and **Keyboard** end with the devices connected. Open a device's card
and change a row: it now differs from the others, and its reset button makes it follow them
again. **Look for devices again** finds one you just plugged in.

A device you have unplugged stays listed as **Not connected** while it has settings of its
own, until you forget them.

## Shape how the pointer speeds up

On **Mouse & Touchpad**, press **Draw a custom curve** and drag the points up or down. A
curve has 2 to 64 points. **Use the acceleration profile** goes back.

## Let a window take its terminal's place

An app started from a terminal can take that terminal's place until it closes. Pick your
terminals under swallowing on **Windows**. The titles that never do so are a pattern on
the new window's title.

## Sleep when the lid closes

The lid's action is on **Idle & Power**, beside the idle times. **Same as Sleep** follows
the way that page's Sleep choice says.

## Home Manager and Nix

A `config.yaml` linked into the Nix store is never written, so every setting stays
editable. To make changes permanent:

1. List the keys that come from Settings:

   ```sh
   lys-wm --effective-config
   ```

2. Copy each key of `~/.config/lys-wm/runtime.yaml` into the attribute set home-manager
   writes `config.yaml` from.
3. Delete `runtime.yaml`.

## Pages and their keys

What each key does is in the window manager's [config reference](/wm/config).

| Page | ID | Keys |
| --- | --- | --- |
| Windows | `wm-windows` | `gaps`, `borders`, corner radius, opacity and dimming under `decoration`, `focus`, `fullscreen`, `floating`, `titlebars`, `swallow` |
| Shadow & Blur | `wm-effects` | `decoration.shadow`, `decoration.blur` |
| Motion | `motion` | `animations.enabled` and `animations.reduced_motion` (one switch each with the shell's), `overview`, `switcher`, `showdesktop`, `drag_preview`, `hot_corners` |
| Tiling & Tabs | `wm-tiling` | `autotile`, `tabs` |
| Keyboard | `wm-keyboard` | `input.keyboard`, `cursor`, each keyboard's `input.devices` layout |
| Mouse & Touchpad | `wm-pointer` | `input.pointer`, `input.touchpad`, `gestures`, `input.trackpoint`, each pointing device's `input.devices` settings |
| Keyboard Shortcuts | `wm-binds` | `binds` and `submaps` in one table, app shortcuts |
| Displays | `wm-outputs` | Output layout, `primary_output`, `color_management`, `tearing`, `gpu` |
| Rules & Session | `wm-session` | `rules`, `env`, `xwayland`, `palette` |
| Idle & Power | `idle` | `lid_action` |

## When a change is refused

The window manager checks each change before it is written. One it refuses leaves the
file and the session as they were, and the page shows its message. A shortcut, rule,
display or gesture stays as a draft with the reason; the reset button discards it.

| The page says | Do |
| --- | --- |
| lys-wm's config cannot be changed here | Make `runtime.yaml` a file you can write, or delete it |
| lys-wm's config cannot be read | Fix the line it names, or delete the file |
| No lys-wm is running here | Nothing: the next session reads the change |

A value that is a YAML anchor or alias is changed by hand.

::: warning
A list, such as `binds`, `rules` or `outputs`, is written whole. After one change in
Settings, later edits to that list in `config.yaml` do nothing until you reset it.
:::
