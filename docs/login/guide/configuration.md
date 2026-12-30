# Change the login screen

The background, the clock and what else the login screen shows. The easy way is
Settings; a config file does the same for every user of the machine.

## In Settings

<Shot name="settings-lock" alt="The Login & Lock Screen page of Settings with a preview of the lock screen" />

1. Open **Login & Lock Screen** and pick **Login screen** above the preview.
2. Change the background, the clock or the cursor.
3. Press **Apply to login screen**.

The next login screen shows the change. The lock screen follows your own settings
at once, without this step.

## In a config file

The login screen cannot read your home, so it has a file of its own:
`/etc/lys-shell/config.yaml`. Its `login` section has the same keys as
[Shell's config](/shell/config/login).

::: code-group

```yaml [/etc/lys-shell/config.yaml]
styling:
  appearance: dark
login:
  background-mode: color
  background-color: "#1e1e2e"
```

```nix [NixOS]
programs.lys-login.greeter.settings = {
  styling.appearance = "dark";
  login.background-mode = "color";
  login.background-color = "#1e1e2e";
};
```

:::

A config the login screen cannot load is logged, and the defaults are used. A
change made from Settings wins over the file.

## Use a picture as the background

```yaml
login:
  background-mode: image
  background-image: /usr/share/backgrounds/hills.jpg
  blur: 20
```

The picture must be readable by every user. `background-mode: wallpaper` shows
the picture `wallpaper.wallpaper` names in the same file, and `color` shows
`background-color`.

## Change the clock

```yaml
login:
  clock-format: "%I:%M %p"
  date-format: "%A, %-d %B"
```

`show-clock: false` hides it.

## Hide the user list or the power buttons

```yaml
login:
  greeter:
    show-user-list: false
    show-power-buttons: false
```

Without the list, everyone types their username.

## Keyboard layout

The login screen uses the system's layout:

::: code-group

```sh [Command]
sudo localectl set-x11-keymap de,us
```

```nix [NixOS]
services.xserver.xkb.layout = "de,us";
```

:::

With several layouts, a button in the top right shows the active one. Click it,
or use the switch key of your XKB options (`grp:caps_toggle`,
`grp:alt_shift_toggle` and the like). Each user's last layout is remembered.

The layout comes from systemd-localed, else
`/etc/X11/xorg.conf.d/00-keyboard.conf`, else the `XKB` keys of `/etc/vconsole.conf`.
One that does not compile is logged, and US is used.

## Cursor

By default the login screen shows the cursor of the last user to log in. Shell
hands it over when it starts. In a session without Shell, run this from the
compositor's autostart:

```sh
lysctl login record-cursor
```

To always show the same cursor:

```yaml
login:
  greeter:
    match-cursor: false
    cursor-theme: Bibata-Modern-Classic
    cursor-size: 24
```

The theme must be installed system-wide, where the login screen's account can
read it; otherwise `lys-wm` draws its built-in arrow.

::: details Where the last user's cursor comes from
The first of these that names one:

1. What `lysctl login record-cursor` recorded. Not available under greetd.
2. That user's files, if the login screen's account may enter the home
   (`chmod o+x "$HOME"`): the config of niri or sway, `~/.config/environment.d/*.conf`,
   GTK's `settings.ini`, `~/.icons/default/index.theme`.
3. `XCURSOR_THEME` and `XCURSOR_SIZE` in the environment.
4. `cursor-theme` and `cursor-size` of the config.
:::

## Accessibility

The accessibility button beside the power buttons opens a menu. <kbd>Tab</kbd>
reaches it, <kbd>Space</kbd> or <kbd>Enter</kbd> toggles an option.

<Shot name="login-accessibility" alt="The menu over the button, with a switch each for large text, high contrast, sticky keys and slow keys" />

| Option | Effect |
| --- | --- |
| Screen reader | Starts `login.greeter.screen-reader` and serves the login screen over AT-SPI. <kbd>Super</kbd>+<kbd>Alt</kbd>+<kbd>S</kbd> toggles it. Hidden if the program is missing. |
| Large text | Scales text by 1.5. |
| High contrast | Uses the `prefers-contrast: more` styles. |
| Sticky keys | `lys-wm`'s `input.keyboard.sticky_keys`. Hidden under greetd. |
| Slow keys | `lys-wm`'s `slow_keys`, 300 ms. Hidden under greetd. |

Choices apply to the machine and stay for the next login screen. With every
option off, no accessibility process runs. The NixOS module enables
`services.gnome.at-spi2-core` by default for the screen reader.

## Change the login screen from your session

What the **Apply to login screen** button does, for scripts:

```sh
lysctl login apply-config greeter.yaml
```

```yaml
# greeter.yaml
login:
  background-mode: image
  background-image: /home/sam/Pictures/hills.jpg
```

The picture (at most 32 MiB) is read with your rights and copied, so it may be in
your home. The file holds a `login` table or its keys at top level, and only
these keys, relative to `login`, are taken:

```text
background-mode  background-image  background-color  blur
show-clock  clock-format  date-format
greeter.show-user-list  greeter.show-power-buttons
greeter.match-cursor  greeter.cursor-theme  greeter.cursor-size
greeter.fingerprint
```

Root and a user with a session started from the login screen may do this. Anyone
else is asked for an administrator's password. An invalid change is refused
before the prompt.

Under greetd only root can: `sudo lys-login apply-config greeter.yaml`.

## Where it is stored

| Path | Holds |
| --- | --- |
| `/etc/lys-shell/config.yaml` | Your config file |
| `/var/lib/lys-login/greeter/runtime.yaml` | Changes from a session, over the config file, with the copied background beside it |
| `/var/lib/lys-login/cursor/<uid>` | The recorded cursor of each user |
| `/var/lib/lys-greeter/` | The last user and session, each user's layout, the accessibility choices |

To go back to the config file, delete `runtime.yaml`.

## All keys

| Key | Login screen | Lock screen |
| --- | --- | --- |
| `styling`, `general.font-sans` | yes | yes |
| `login.background-mode`, `background-image`, `background-color`, `blur` | yes | yes |
| `wallpaper.wallpaper` (for `background-mode: wallpaper`) | yes | yes |
| `login.show-clock`, `clock-format`, `date-format` | yes | yes |
| `login.max-attempts`, `show-failed-attempts` | no | yes |
| [`login.lock.*`](/login/guide/lock-screen#configuration) | no | yes |
| `animations` | yes | yes |
| `modules.bitwarden.unlock-with-session` | no | yes |
| `modules.nightlight` with `auto-schedule` | yes | follows the session |
| `login.greeter.*` | yes | no |

The lock screen reads your own config, `~/.config/lys-shell/config.yaml`. The
login screen applies no user stylesheet.

`login.greeter`:

| Key | Type | Default | Effect |
| --- | --- | --- | --- |
| `show-user-list` | bool | `true` | Show the users to pick from. |
| `show-power-buttons` | bool | `true` | Show sleep, restart and shut down. |
| `match-cursor` | bool | `true` | Show the last user's [cursor](#cursor). |
| `cursor-theme` | string | `""` | Cursor theme; empty is the system's. |
| `cursor-size` | int | `24` | Cursor size. |
| `screen-reader` | string | `orca` | Program the accessibility menu starts. |
| `fingerprint` | bool | `true` | Accept an [enrolled finger](/login/guide/sign-in#log-in-with-a-fingerprint). |
