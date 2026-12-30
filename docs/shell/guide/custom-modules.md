---
title: Custom modules
outline: [2, 3]
---

# Custom modules

<div v-pre>

A custom module shows the output of a command in the bar.

## Show a command's output

Give the module an `id`, a command and how often to run it, and place it as `custom-<id>`:

```yaml
bar:
  layout:
    - monitor: "*"
      left: [custom-cpu-temp]
modules:
  custom:
    - id: cpu-temp
      command: sensors | awk '/^Tctl:/ {sub(/\+/,"",$2); print $2}'
      interval-ms: 5000
      icon-name: ld-thermometer-symbolic
```

<Shot name="bar-custom" alt="The end of the bar with two custom modules: the space used on a disk and a temperature" />

The **Custom** page of Settings, under the bar items, makes one without a file. Every field is in [`modules.custom`](/shell/config/modules/custom).

::: details How the command runs
It runs through `sh -c` and is killed after 30 seconds. What it writes to stderr is dropped.
:::

## Make a button

Without a `command` the module is an icon and a label that react to clicks:

```yaml
modules:
  custom:
    - id: files
      icon-name: ld-folder-symbolic
      left-click: lys-files
```

`left-click`, `right-click`, `middle-click`, `scroll-up` and `scroll-down` each take a [click action](/shell/guide/bars-and-layouts#click-actions).

To have the bar follow a click at once instead of at the next run, set `on-action` to a command that prints the new output. After scrolling it runs 50 ms after the last step.

## Update as soon as something changes

With `mode: watch` the command keeps running, and each line it prints replaces the output:

```yaml
modules:
  custom:
    - id: unread
      mode: watch
      command: lysctl notification watch --json
      format: "{{ count }}"
      restart-policy: on-failure
```

| `mode` | Behaviour |
| --- | --- |
| `poll` (default) | Runs every `interval-ms` (default 5000). `0` runs it once at startup only. |
| `watch` | Runs once; each stdout line replaces the output. |

When a `watch` command ends, `restart-policy` says what follows, after `restart-interval-ms` (default 1000):

| `restart-policy` | Behaviour |
| --- | --- |
| `never` (default) | Keep the last output |
| `on-exit` | Restart after any exit |
| `on-failure` | Restart after a non-zero exit or a signal |

## Print more than one value

Print JSON, and use its fields in the label and the tooltip:

```yaml
command: echo '{"used":"41G","total":"120G","percentage":34}'
format: "{{ used }} / {{ total }}"
tooltip-format: "{{ percentage }}% used"
```

Output that starts with `{` or `[` is read as JSON, and each top-level field becomes a variable. `{{ output }}` is always the text as printed. These fields do something by themselves:

| Field | Effect |
| --- | --- |
| `text` | Replaces `format` |
| `tooltip` | Replaces `tooltip-format` |
| `percentage` | 0-100, picks from `icon-names` |
| `alt` | Key into `icon-map` and `color-map` |
| `class` | Whitespace-separated CSS classes |

### Templates

`format`, `tooltip-format` and `class-format` use a Jinja2-compatible engine:

```
{{ field }}                 a top-level variable
{{ nested.field }}          a field of an object
{{ items.0 }}               an array element
{{ val | default("?") }}    fallback for a missing value
{{ val | upper }}           also: lower, trim, replace, length, round
```

`class-format` is split on whitespace into CSS classes, added to those from `class`.

## Change the icon and color with the value

Print an `alt`, and map it:

```yaml
icon-map: {muted: ld-volume-x-symbolic, default: ld-volume-2-symbolic}
color-map:
  muted: {icon-color: red}
  default: {icon-color: green}
```

Or print a `percentage` and list the icons from low to high. Four icons stand for 0-24, 25-49, 50-74 and 75-100:

```yaml
icon-names: [ld-battery-warning-symbolic, ld-battery-low-symbolic, ld-battery-medium-symbolic, ld-battery-full-symbolic]
```

`icon-map` goes before `icon-names`, and `icon-names` before `icon-name`; `icon-show: false` hides the icon. A `color-map` entry sets any of `icon-color`, `icon-bg-color`, `label-color`, `button-bg-color` and `border-color`, and the rest stay the module's.

## Hide it when there is nothing to show

```yaml
hide-if-empty: true
```

The module and its gap are gone while the output is empty, `0` or `false`, in any case of letters.

## Update it from another program

```sh
lysctl widget update gpu '{"text":"72°C","alt":"hot","percentage":90}'
```

The text is read as the output of a command would be. It works beside `poll` and `watch`.

## Examples

### Disk usage

`percentage` picks the icon, and the other fields fill the label.

```yaml
modules:
  custom:
    - id: disk
      interval-ms: 30000
      command: |
        df -h / | awk 'NR==2 {
          sub(/%/, "", $5)
          printf "{\"percentage\":%s,\"used\":\"%s\",\"total\":\"%s\"}\n", $5, $3, $2
        }'
      format: "{{ used }} / {{ total }}"
      tooltip-format: "{{ percentage }}% used"
      icon-names:
        - ld-hard-drive-symbolic
        - ld-hard-drive-symbolic
        - ld-hard-drive-symbolic
        - ld-alert-triangle-symbolic
```

### Volume that follows changes

A `watch` command that prints a line whenever PulseAudio reports a change. The built-in `audio` module does this by itself.

```yaml
modules:
  custom:
    - id: volume
      mode: watch
      restart-policy: on-exit
      command: |
        emit_state() {
          vol=$(pactl get-sink-volume @DEFAULT_SINK@ \
            | grep -oP '\d+(?=%)' | head -1)
          mute=$(pactl get-sink-mute @DEFAULT_SINK@ | awk '{print $2}')
          alt=normal
          [ "$mute" = "yes" ] && alt=muted
          printf '{"percentage":%s,"alt":"%s"}\n' "$vol" "$alt"
        }
        emit_state
        pactl subscribe | while read -r line; do
          case "$line" in *sink*) emit_state ;; esac
        done
      scroll-up: pactl set-sink-volume @DEFAULT_SINK@ +5%
      scroll-down: pactl set-sink-volume @DEFAULT_SINK@ -5%
      left-click: pactl set-sink-mute @DEFAULT_SINK@ toggle
      format: "{{ percentage }}%"
      icon-names:
        - ld-volume-x-symbolic
        - ld-volume-1-symbolic
        - ld-volume-2-symbolic
      icon-map: {muted: ld-volume-x-symbolic}
```

</div>
