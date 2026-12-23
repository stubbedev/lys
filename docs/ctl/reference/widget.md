---
title: widget
outline: 2
---

<div v-pre>

# lysctl widget

The custom widgets of the bar, and toasts.

## list

List the custom widgets by their ID. It changes nothing.

```sh
lysctl widget list [OPTION]...
```

With `--json` it prints an array of strings.

## update

Give a custom widget a text to show. It changes what can be changed back.

```sh
lysctl widget update WIDGET TEXT [OPTION]...
```

It is read as what the widget's own command prints: a plain text, or JSON with text, alt, percentage, class and tooltip.

| Argument | Meaning |
| --- | --- |
| `WIDGET` | The ID of the widget, as list shows it |
| `TEXT` | What to show (- reads standard input) |

```sh
# show a text
lysctl widget update weather 21°
# give it a class for the style too
lysctl widget update weather '{"text": "21°", "class": "warm"}'
# show what another command prints into this one
lysctl widget update weather -
```

With `--json` it prints an empty object.

## list-presets

List the toasts of the settings that toast can start from. It changes nothing.

```sh
lysctl widget list-presets [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].label` | string, left out when empty |
| `[].icon` | string, left out when empty |

## toast

Show a message on the screen for a moment. It changes what can be changed back.

```sh
lysctl widget toast [LABEL] [OPTION]...
```

A preset of osd.presets gives the label and the icon that are left out. An empty LABEL shows an icon alone.

| Argument | Meaning |
| --- | --- |
| `LABEL` | What it says; needed without a preset |

| Option | Meaning |
| --- | --- |
| `-c, --class STRING` | A class for a custom style to select it by |
| `-d, --duration STRING` | How long it shows, instead of the time in the settings |
| `-i, --icon STRING` | The name of an icon |
| `--percentage NUMBER` | The level of a bar, from 0 to 100 |
| `-p, --preset STRING` | The ID of the preset to start from, as list-presets shows it |

```sh
# show a text and an icon
lysctl widget toast Saved --icon ld-check-symbolic
# show a level
lysctl widget toast Volume --percentage 40
# show a preset for five seconds
lysctl widget toast --preset saved --duration 5s
```

With `--json` it prints an empty object.

</div>
