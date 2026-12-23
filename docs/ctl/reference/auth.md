---
title: auth
outline: 2
---

<div v-pre>

# lysctl auth

The admin authorizations that are in force without asking again.

## list

List the retained authorizations and when they expire. It changes nothing.

```sh
lysctl auth list [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].action` | string |
| `[].obtained` | string |
| `[].expires` | string |

## revoke

Give up one retained authorization or all of them. It changes what can be changed back.

```sh
lysctl auth revoke [ID] [OPTION]...
```

Without ID every one is given up. The next action that needs one asks for the password again. The authorizations given up are listed.

| Argument | Meaning |
| --- | --- |
| `ID` | The authorization, as list shows it |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].action` | string |
| `[].obtained` | string |
| `[].expires` | string |

</div>
