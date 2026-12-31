---
title: agent
outline: 2
---

<div v-pre>

# lysctl agent

The sessions of the coding agents and their models.

## run

Ask an agent, and print what it answers. What it does cannot be undone.

```sh
lysctl agent run PROMPT [INPUT] [OPTION]...
```

It works in the project of a folder, in a new session unless one is named. A call that needs an approval is denied in a new session, since nobody is there to answer. What the tools do is told on standard error. Ctrl+C stops it.

| Argument | Meaning |
| --- | --- |
| `PROMPT` | What to ask (- reads standard input) |
| `INPUT` | What goes along with it, such as a diff (- reads standard input) |

| Option | Meaning |
| --- | --- |
| `--approve-all` | Allow every tool call without asking, whatever the settings say; what your rules deny stays denied |
| `--effort STRING` | How much the model thinks (none, minimal, low, medium, high, xhigh, max) |
| `-m, --model STRING` | The model to ask, as provider/model |
| `--project STRING` | The folder to work in, the current one when left out |
| `-q, --quiet` | Print only the last answer |
| `-s, --session STRING` | The id of a session to go on with, or the beginning of one |
| `--small-model STRING` | The model that writes titles and summaries, as provider/model |

```sh
# Ask about the project in this folder
lysctl agent run "Why does the build fail?"
# Have a message written about what git diff prints, piped to it
lysctl agent run --quiet "Write a commit message for this" -
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `type` | string (session, text, tool-call, usage, approval, tool-result, outcome) |
| `session` | object or null, left out when empty |
| `session.id` | string |
| `session.title` | string |
| `session.project` | string |
| `session.model` | string |
| `session.updated` | string |
| `session.tokens` | integer |
| `session.cost` | number or null, left out when empty |
| `text` | string, left out when empty |
| `call` | object or null, left out when empty |
| `call.id` | string |
| `call.tool` | string |
| `call.arguments` | string |
| `result` | object or null, left out when empty |
| `result.call` | string |
| `result.status` | string |
| `result.text` | string |
| `usage` | object or null, left out when empty |
| `usage.input` | integer |
| `usage.cache_read` | integer |
| `usage.cache_write` | integer |
| `usage.output` | integer |
| `usage.reasoning` | integer |
| `usage.cost` | number or null, left out when empty |
| `approval` | string, left out when empty |

## list

List the sessions, the last changed first. It changes nothing.

```sh
lysctl agent list [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-n, --limit INTEGER` | How many to list at most |
| `--project STRING` | The folder of the only project to list |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].title` | string |
| `[].project` | string |
| `[].model` | string |
| `[].updated` | string |
| `[].tokens` | integer |
| `[].cost` | number or null, left out when empty |

## show

Print what was said in a session. It changes nothing.

```sh
lysctl agent show SESSION [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `SESSION` | The id of a session, or the beginning of one |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `title` | string |
| `project` | string |
| `model` | string |
| `updated` | string |
| `tokens` | integer |
| `cost` | number or null, left out when empty |
| `messages` | array of objects |
| `messages[].by` | string |
| `messages[].at` | string |
| `messages[].text` | string, left out when empty |
| `messages[].files` | array of strings, left out when empty |
| `messages[].did` | array of strings, left out when empty |

## rename

Give a session another title. It changes what can be changed back.

```sh
lysctl agent rename SESSION TITLE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `SESSION` | The id of a session, or the beginning of one |
| `TITLE` | The title it is to have |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `title` | string |
| `project` | string |
| `model` | string |
| `updated` | string |
| `tokens` | integer |
| `cost` | number or null, left out when empty |

## stop

Stop what a session is doing. It changes what can be changed back.

```sh
lysctl agent stop SESSION [OPTION]...
```

The prompts that wait in it are dropped.

| Argument | Meaning |
| --- | --- |
| `SESSION` | The id of a session, or the beginning of one |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `title` | string |
| `project` | string |
| `model` | string |
| `updated` | string |
| `tokens` | integer |
| `cost` | number or null, left out when empty |

## delete

Delete a session. It changes what can be changed back.

```sh
lysctl agent delete SESSION [OPTION]...
```

lysctl agent restore brings it back for 30 days.

| Argument | Meaning |
| --- | --- |
| `SESSION` | The id of a session, or the beginning of one |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `title` | string |
| `project` | string |
| `model` | string |
| `updated` | string |
| `tokens` | integer |
| `cost` | number or null, left out when empty |

## restore

Bring a deleted session back. It changes what can be changed back.

```sh
lysctl agent restore SESSION [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `SESSION` | The id of a session, or the beginning of one |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `title` | string |
| `project` | string |
| `model` | string |
| `updated` | string |
| `tokens` | integer |
| `cost` | number or null, left out when empty |

## models

List the models that a session may use. It changes nothing.

```sh
lysctl agent models [OPTION]...
```

What a model costs is for a million tokens, in US dollars.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].model` | string |
| `[].default` | boolean, left out when empty |
| `[].small` | boolean, left out when empty |
| `[].window` | integer, left out when empty |
| `[].max_output` | integer, left out when empty |
| `[].pictures` | boolean |
| `[].efforts` | array of strings, left out when empty |
| `[].input` | number or null, left out when empty |
| `[].output` | number or null, left out when empty |

## watch

Print the sessions, now and when they change. It changes nothing.

```sh
lysctl agent watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].title` | string |
| `[].project` | string |
| `[].model` | string |
| `[].updated` | string |
| `[].tokens` | integer |
| `[].cost` | number or null, left out when empty |

</div>
