# First steps

The window manager tiles your windows and switches between them by key.
[Install](/install/) the desktop, pick the `lys-wm` session at the login
screen, and try the keys below.

<Shot name="wm-tiles" alt="Two windows tiled side by side under the bar" />

## Try it

1. `SUPER + Return` opens a terminal. Press it again: the two share the screen.
2. `SUPER + Left` and `SUPER + Right` move between them.
3. `SUPER + SHIFT + Right` moves the window itself.
4. `SUPER + 2` goes to another workspace, `SUPER + 1` comes back.
5. `SUPER + Tab` shows every window and workspace at once.
6. `SUPER + Q` closes the window.

`SUPER` is the key with the Windows or Command logo. The terminal is `ghostty`;
[change the bind](./keys#open-an-app) for another one.

## Default binds

| Keys | Does |
| --- | --- |
| `SUPER + Return` | Open a terminal, `ghostty` |
| `SUPER + Space` | Open the Shell's launcher |
| `SUPER + A` | Open the Shell's dashboard |
| `SUPER + Q` | Close the window |
| `SUPER + H J K L` or arrows | Move focus |
| `SUPER + SHIFT + H J K L` or arrows | Move the window |
| `SUPER + 1` … `0` | Show workspace 1–10 |
| `SUPER + SHIFT + 1` … `0` | Move the window to workspace 1–10 |
| `SUPER` + scroll | Step through the open workspaces |
| `SUPER + T`, `S`, `D` | Wrap the window in a tab, vertical or horizontal group |
| `SUPER + F` | Fullscreen |
| `SUPER + V` | Float the window, or tile it again |
| `SUPER` + left / right drag | Move / resize the window under the pointer |
| `SUPER + R` | Resize mode: arrows resize, `Return` or `Escape` leaves |
| `SUPER + Tab` | Overview |
| `ALT + Tab`, `ALT + SHIFT + Tab` | Switch windows, the last used first |
| ``ALT + ` `` | Switch between the windows of the same app |
| `SUPER + =`, `SUPER + -`, `SUPER + Backspace` | Zoom in, out, reset |
| `SUPER + CTRL` + scroll, `SUPER` + two-finger pinch | Zoom smoothly |
| Three-finger swipe sideways / up | Switch workspaces / open the overview |
| `SUPER + SHIFT + R` | Reload the config |
| `SUPER + SHIFT + E` | End the session, without asking |

`CTRL + ALT + F1` and up switch to another text console on most keyboard
layouts. `lysctl compositor binds` lists the keys that are bound now.

## Change something {#configure}

[Settings](/settings/) changes everything in this guide, and each page names the
Settings page to open. A change there applies at once.

To write it in a file instead, start from a copy of the built-in config:

```sh
mkdir -p ~/.config/lys-wm
lys-wm --default-config > ~/.config/lys-wm/config.yaml
```

Your file replaces the built-in config, so a file without `binds` has no keys
at all. Change a value or add one:

::: code-group

```yaml [~/.config/lys-wm/config.yaml]
input:
  keyboard:
    layout: dk
```

```nix [home-manager]
programs.lys-wm.settings = {
  input.keyboard.layout = "dk";
  # also the binds: this set is the whole config
};
```

:::

Then press `SUPER + SHIFT + R`, or:

```sh
lysctl compositor reload
```

::: details When a change does not show
- Saving the file does nothing by itself; reload it.
- A file with an error is refused whole. An unknown key is skipped and the rest
  applies.
- A red notice names the file, line and key, and `lysctl compositor problems`
  lists them.
- Settings writes to `runtime.yaml` beside your file, and that wins over
  `config.yaml`. `lys-wm --effective-config` shows which file each key comes from.
:::

<Shot name="wm-notice" alt="A red notice along the top: the config was rejected, with the file, the line and what is wrong" />

[Config](/wm/config) lists every key.

## Do it from a terminal

```sh
lysctl window list
lysctl workspace focus 3
lysctl window move-to-workspace 3 --follow
```

The pages of this guide give the command beside the key.
[`lysctl window`](/ctl/reference/window) and
[`lysctl workspace`](/ctl/reference/workspace) have all of them.

## Without the rest of the desktop

`lys-wm` draws windows only. The bar, launcher, wallpaper and portals are the
[Shell](/shell/)'s and the lock screen is [Login](/login/)'s, but any
layer-shell bar and `ext-session-lock-v1` locker work too. Start them from the
config:

```yaml
autostart:
  - waybar
```

User services wanted by `graphical-session.target` start with the session as
well. [Starting it](./command-line) has the other ways to run `lys-wm`.
