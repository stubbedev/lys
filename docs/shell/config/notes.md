---
title: notes
outline: [2, 3]
---

# notes

<div v-pre>

The Notes application.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `folder` | string | `""` | Folder the notes are in, as a whole path or one that starts with `~/`. It has to be there. Empty for `$XDG_DATA_HOME/lys-shell/notes`. A change here leaves the notes where they are; Settings can move them along. |

## Default configuration

```yaml
notes:
  folder: ""
```


</div>
