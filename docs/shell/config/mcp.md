---
title: mcp
outline: [2, 3]
---

# mcp

<div v-pre>

MCP server access policy: denied groups and tools, per-area denies,
and the tools that ask the shell before running. The Settings MCP page
edits these values as runtime overrides; a running lys-mcp server
reloads them and emits tools/list_changed.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `deny` | [`MCPDenyConfig`](/shell/config/types#m-c-p-deny-config) | `{...}` | Denied groups and tools. |
| `mail` | [`MCPMailConfig`](/shell/config/types#m-c-p-mail-config) | `{...}` | Denied mail accounts and folders. |
| `files` | [`MCPFilesConfig`](/shell/config/types#m-c-p-files-config) | `{...}` | Denied file paths. |
| `apps` | [`MCPListDeny`](/shell/config/types#m-c-p-list-deny) | `{...}` | Denied desktop applications. |
| `confirm` | array of string | `[...]` | Tool patterns that require confirmation in a shell dialog. |

## Default configuration

```yaml
mcp:
  deny:
    groups: []
    tools: []
  mail:
    accounts:
      deny: []
    folders:
      deny: []
  files:
    paths:
      deny: []
  apps:
    deny: []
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
