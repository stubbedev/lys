---
title: launcher
outline: 2
---

<div v-pre>

# lysctl launcher

The launcher: search, run and pick from a menu.

It takes the options of rofi too, each with one dash: -show search opens the launcher, -show drun a mode of it, -dmenu picks one of the lines of standard input, and -help lists them all. The exit status is then that of rofi. A link to lysctl that is called rofi takes them alone.

## search

List what the launcher finds, the best first. It changes nothing.

```sh
lysctl launcher search TEXT [OPTION]...
```

It lists what the launcher shows for the same text, but for passwords and what the clipboard holds. A row without an ID is an answer, and nothing to run.

| Argument | Meaning |
| --- | --- |
| `TEXT` | What to search for |

| Option | Meaning |
| --- | --- |
| `-n, --limit INTEGER` | How many rows to list (20 when left out) |

```sh
# show the best match
lysctl launcher search firefox -n 1
# calculate
lysctl launcher search '12 * 7'
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].title` | string |
| `[].subtitle` | string, left out when empty |
| `[].section` | string, left out when empty |

## run

Do what Enter does to a row of the launcher. What it does cannot be undone.

```sh
lysctl launcher run ROW [OPTION]...
```

The launcher opens only for a row that asks for more, as shutting down does.

| Argument | Meaning |
| --- | --- |
| `ROW` | The ID of a row, as search shows it, or a lys-launcher: link |

```sh
# start an app
lysctl launcher run apps/app:firefox.desktop
# suspend
lysctl launcher run system/system:suspend
```

With `--json` it prints an empty object.

## history

List what was launched in a mode, the last first. It changes nothing.

```sh
lysctl launcher history [MODE] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `MODE` | The mode, as drun for apps, run for commands or ssh for hosts (drun when left out) |

With `--json` it prints an array of strings.

## clear

Forget what was launched, and what searches learned from it. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl launcher clear [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

</div>
