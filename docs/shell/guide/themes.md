---
title: Themes
---

# Themes

A theme is a palette of ten colors for the shell and every lys app. Pick one, take the colors from your wallpaper, or write your own.

<Shot name="settings-theme" alt="The Theme page of Settings" />

## Pick a theme

Open **Theme** in [Settings](/settings/) and click one, or type its name in the [launcher](/shell/guide/launcher).

<Shot name="shell-light" alt="The desktop in catppuccin-latte, a light theme" />

| Family | Themes |
| --- | --- |
| lys | `lys-shell` (default) |
| Catppuccin | `catppuccin-mocha`, `catppuccin-macchiato`, `catppuccin-frappe`, `catppuccin-latte` |
| Dracula | `dracula` |
| Everforest | `everforest-dark`, `everforest-dark-hard`, `everforest-dark-soft`, `everforest-light`, `everforest-light-hard`, `everforest-light-soft` |
| Gruvbox | `gruvbox-dark`, `gruvbox-dark-hard`, `gruvbox-dark-soft`, `gruvbox-light`, `gruvbox-light-hard`, `gruvbox-light-soft` |
| Kanagawa | `kanagawa-wave`, `kanagawa-dragon`, `kanagawa-lotus` |
| Monokai | `monokai`, `monokai-pro-classic`, `monokai-pro-octagon`, `monokai-pro-machine`, `monokai-pro-ristretto`, `monokai-pro-spectrum` |
| Nightfox | `nightfox-carbonfox`, `nightfox-nightfox`, `nightfox-duskfox`, `nightfox-nordfox`, `nightfox-terafox`, `nightfox-dayfox` |
| Nord | `nord` |
| One | `one-dark`, `one-light` |
| Rosé Pine | `rose-pine-main`, `rose-pine-moon`, `rose-pine-dawn` |
| Solarized | `solarized-dark`, `solarized-light` |
| Tokyo Night | `tokyo-night-night`, `tokyo-night-storm`, `tokyo-night-moon`, `tokyo-night-day` |

Settings writes the theme's colors to [`styling.palette`](/shell/config/styling).

## Switch between light and dark

```yaml
styling:
  appearance: light   # dark, or auto to follow the theme
```

A built-in theme switches to its light or dark variant where it has one. In the launcher, type `light` or `dark`.

## Take the colors from the wallpaper

```yaml
styling:
  theme-provider: wallpaper
```

`wallpaper` is built in. `matugen`, `pywal` and `wallust` work too when the tool is installed. Their options are under [`styling`](/shell/config/styling), and `appearance` sets their mode.

With several monitors, `lysctl wallpaper theming DP-1` says whose wallpaper counts.

## Change one color

```yaml
styling:
  palette:
    primary: "#7aa2f7"
```

The keys are `bg`, `surface`, `elevated`, `fg`, `fg-muted`, `primary`, `red`, `yellow`, `green` and `blue`. A module's own color fields take these and more [by name](/shell/config/types#color-value).

## Theme files

Put a YAML file in `~/.config/lys-shell/themes/` and it appears among the themes under its file name. All ten keys are required:

```yaml
# ~/.config/lys-shell/themes/my-theme.yaml
bg: "#1a1b26"        # darkest background
surface: "#24283b"   # cards and sidebars
elevated: "#2f334d"  # raised elements
fg: "#c0caf5"        # primary text
fg_muted: "#9aa5ce"  # secondary text
primary: "#7aa2f7"   # accent
red: "#f7768e"
yellow: "#e0af68"
green: "#9ece6a"
blue: "#7aa2f7"
```

::: warning
A theme file spells it `fg_muted`, the config `fg-muted`.
:::

The folder is watched, so changes show at once. A file that does not parse, misses a key or has the name of another theme is skipped, and the log says why.
