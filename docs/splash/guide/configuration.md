# Change how it looks

The look is one file, `/etc/lys-splash/theme.yaml`. Everything has a default, so
write only what you want to change.

## Apply a change

::: code-group

```nix [NixOS]
boot.lys-splash.theme = {
  accent = "#7aa2f7";
  throbber = "dots";
};
```

```sh [Ubuntu, Debian]
sudoedit /etc/lys-splash/theme.yaml
sudo update-initramfs -u   # copies it into the boot image
```

:::

The next boot shows it. The fields are the same in Nix and YAML.

## Change the colours

```yaml
accent: "#7aa2f7"
background: "#1a1b26"
```

`accent` colours lys's logo, the throbber and the progress bar. Keep the
background black if you use the firmware's logo, which is drawn on black.

## Always show lys's logo

```yaml
logo: lys
```

The default, `firmware`, keeps the logo your computer's maker put on screen.

## Use dots instead of the spinner

```yaml
throbber: dots
```

![The boot splash with three dots as its throbber](../../../splash/internal/theme/testdata/golden/boot-dots.png)

## See what is starting

```yaml
units: true
```

The name of each service shows under the message as systemd starts it.

## Turn the fades off

```yaml
reduced-motion: true
```

## All fields

| Field | Values | Default | Effect |
| --- | --- | --- | --- |
| `background` | `#rrggbb` | `#000000` | Background colour |
| `foreground` | `#rrggbb` | the palette's text colour | Message and prompt text |
| `secondary` | `#rrggbb` | the palette's muted text colour | Unit names, the disk under a prompt, placeholder and prompt hints |
| `accent` | `#rrggbb` | the palette's primary colour | The lys logo, the throbber, progress bars and the lock over a prompt |
| `error` | `#rrggbb` | the palette's red | The field's ring and the "Incorrect passphrase" line when a disk asks again |
| `logo` | `firmware`, `lys` | `firmware` | `firmware`: the firmware's logo (ACPI BGRT) if it left one on screen, else lys's. `lys`: always lys's |
| `throbber` | `spinner`, `dots` | `spinner` | Busy animation |
| `units` | bool | `false` | Shows the name of each unit systemd starts on its own line under the message, in the secondary size and colour |
| `prompt-hints` | bool | `true` | Adds "Caps Lock is on" and the console keymap to the hints under a prompt's field, beside "Esc: boot messages" |
| `reduced-motion` | bool | `false` | Cuts instead of fading: no fade in from the firmware, no crossfade between states, no fade out before a hand-over or the power going, and the login screen replaces the splash's last frame in one cut |

The colour defaults are the desktop's default palette (`desktop/tokens`), the same
one the login and lock screens draw with. The logo image, the font (Inter
Regular), the scale and the
[length of the fades](/splash/guide/how-it-works#fades) are fixed.

`prompt-hints`:

![A password prompt with the Caps Lock warning](../../../splash/internal/theme/testdata/golden/password-capslock.png)

## When a change does not show

A theme with an unknown field, a colour that is not `#rrggbb` or a value outside
its list is rejected whole. The splash logs a warning naming the file, line and
field, and uses its defaults. NixOS does not check the theme at build time.
[Where the logs are](/splash/guide/install#check-that-it-works).

`lys-splash reload` makes a running splash read the file again, and `--theme`
names another file.
