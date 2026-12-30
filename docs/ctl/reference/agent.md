---
title: agent
outline: 2
---

<div v-pre>

# lysctl agent

The sessions of the coding agents and their models.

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

## delete

Delete a session. It changes what can be changed back.

```sh
lysctl agent delete SESSION [OPTION]...
```

It can be brought back in the Agents window for 30 days.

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

</div>
