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
| `small-model` | string | `""` | Model for the titles and summaries of sessions, for judging their goals and for the agents that look things up for them, as `provider/model`. A small one is faster and costs less. Empty for the model of the session. |
| `effort` | [`AgentEffort`](/shell/config/types#agent-effort) | `"default"` | How much the model of a new session thinks. A model that is known not to take the effort goes by its own. |
| `small-effort` | [`AgentEffort`](/shell/config/types#agent-effort) | `"default"` | How much the small model thinks, for titles, summaries and goals and in the agents that have it. A model that is known not to take the effort goes by its own. |
| `max-output` | u32 | `0` | Most tokens of one answer, with what the model thinks before it. Zero for 32000. A model that gives fewer gives as many as it can, and at least three quarters of what it holds are left for the conversation. |
| `approvals` | [`AgentApprovals`](/shell/config/types#agent-approvals) | `"rules"` | When a new session asks before it acts. |
| `notifications` | [`AgentNotifications`](/shell/config/types#agent-notifications) | `"always"` | When you are told of a session that is not on screen in the window or the terminal you type in. |
| `search` | [`AgentSearchConfig`](/shell/config/types#agent-search-config) | `{...}` | Who searches the web for the agents. |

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
```


</div>
