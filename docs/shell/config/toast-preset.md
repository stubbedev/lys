---
title: toast-preset
outline: [2, 3]
---

# toast-preset

<div v-pre>

A reusable toast preset, triggerable by id with `lysctl widget toast --preset <id>`.

A preset captures a toast's text and icon so it can be fired by name. The
label/icon can still be overridden per invocation, and runtime-only fields
(`--percentage`, `--duration`, `--class`) are supplied at invoke time, not
stored on the preset. Duration always follows the OSD config.

## Example

```yaml
osd: {presets: [{id: saved, label: Saved, icon: ld-check-symbolic}]}

# Fire it: lysctl widget toast --preset saved
# With a progress bar: lysctl widget toast --preset saved --percentage 80
```

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `id` | string | required | Unique identifier. Trigger with `lysctl widget toast --preset <id>`. |
| `label` | string or null | `null` | Toast text. An explicit label on the command line overrides this. |
| `icon` | string or null | `null` | Symbolic icon name shown beside the text. |

## Default configuration

Required fields (must be set in your config): `id`.


</div>
