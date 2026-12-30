---
title: agents
outline: [2, 3]
---

# agents

<div v-pre>

The coding agents.

## General

| Field | Type | Default | Description |
|---|---|---|---|
| `model` | string | `""` | Model that a new session asks, as `provider/model`, of a provider in `launcher.search.ai.providers`. Empty for the one that the launcher asks. |
| `small-model` | string | `""` | Model for titles, summaries and other small jobs, as `provider/model`. A small one is faster and costs less. Empty for the model of the session. |
| `effort` | [`AgentEffort`](/shell/config/types#agent-effort) | `"default"` | How much the model of a new session thinks. A model that is known not to take the effort goes by its own. |
| `small-effort` | [`AgentEffort`](/shell/config/types#agent-effort) | `"default"` | How much the small model thinks, for titles, summaries and goals and in the agents that have it. A model that is known not to take the effort goes by its own. |
| `max-output` | u32 | `0` | Most tokens of one answer, with what the model thinks before it. Zero for 32000, or as many as the model gives. |
| `approvals` | [`AgentApprovals`](/shell/config/types#agent-approvals) | `"rules"` | When a new session asks before it acts. |
| `notifications` | [`AgentNotifications`](/shell/config/types#agent-notifications) | `"always"` | When you are told of a session that is not on screen in the window or the terminal you type in. |
| `search` | [`AgentSearchConfig`](/shell/config/types#agent-search-config) | `{...}` | Who searches the web for the agents. |
| `mcp-servers` | map of [`AgentMCPServer`](/shell/config/types#agent-m-c-p-server) | `{}` | Servers of MCP whose tools the agents have, by their names. |
| `hooks` | array of [`AgentHook`](/shell/config/types#agent-hook) | `[]` | Programs that run at moments of a session and may refuse what is about to happen. |
| `language-servers` | map of [`AgentLanguageServer`](/shell/config/types#agent-language-server) | `{}` | Language servers beside those that lys knows, or in place of the one of the same name. |

## Default configuration

```yaml
agents:
  model: ""
  small-model: ""
  effort: default
  small-effort: default
  max-output: 0
  approvals: rules
  notifications: always
  search:
    provider: off
    url: ""
  mcp-servers: {}
  hooks: []
  language-servers: {}
```


</div>
