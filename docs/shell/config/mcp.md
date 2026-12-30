---
title: mcp
outline: [2, 3]
---

# mcp

<div v-pre>

What an AI assistant may do through MCP: what is kept off it, and the tools
that ask first.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `deny-tools` | array of string | `[]` | Tools kept off it: names, or `noun_*` for all tools of a noun. |
| `deny-apps` | array of string | `[]` | Applications kept off it, with their windows and what they play: ids, or `name.*` for all that begin so. |
| `deny-paths` | array of string | `[]` | Files and folders kept off it, folders with all in them. No wildcards. |
| `deny-mail-accounts` | array of string | `[]` | Mail accounts kept off it, by their ids. |
| `deny-mail-folders` | array of string | `[]` | Mail folders kept off it, in every account. |
| `confirm` | array of string | `[...]` | Tools that ask in a dialog before they run: names, or `noun_*` for all tools of a noun. |

## Default configuration

```yaml
mcp:
  deny-tools: []
  deny-apps: []
  deny-paths: []
  deny-mail-accounts: []
  deny-mail-folders: []
  confirm:
    - mail_send
    - mail_delete
    - network_proxy
    - session_suspend
    - secret_get
    - vault_get
    - window_close
    - bluetooth_discoverable
    - bluetooth_trust
    - idle_duration
    - idle_on
    - idle_toggle
    - widget_toast
```


</div>
