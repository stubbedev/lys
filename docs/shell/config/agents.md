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
| `small-model` | string | `""` | Model for the titles and summaries of sessions and for the agents that look things up for them, as `provider/model`. A small one is faster and costs less. Empty for the model of the session. |
| `approvals` | [`AgentApprovals`](/shell/config/types#agent-approvals) | `"rules"` | When a new session asks before it acts. |
| `search` | [`AgentSearchConfig`](/shell/config/types#agent-search-config) | `{...}` | Who searches the web for the agents. |

## Default configuration

```yaml
agents:
  model: ""
  small-model: ""
  approvals: rules
  search:
    provider: off
    url: ""
```


</div>
