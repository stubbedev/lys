---
title: secret
outline: 2
---

<div v-pre>

# lysctl secret

The passwords and keys in the keyring.

## list

List the secrets, without what they hold. It changes nothing.

```sh
lysctl secret list [QUERY] [OPTION]...
```

The secrets of a locked collection show nothing but their path.

| Argument | Meaning |
| --- | --- |
| `QUERY` | Only those whose label, path or attributes contain this |

| Option | Meaning |
| --- | --- |
| `-c, --collection STRING` | Only those of a collection, by its label or path |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].path` | string |
| `[].collection` | string |
| `[].label` | string |
| `[].attributes` | object from names to strings |
| `[].locked` | boolean |
| `[].created` | string, left out when empty |
| `[].modified` | string, left out when empty |

## get

Print what a secret holds. It changes nothing.

```sh
lysctl secret get ITEM [OPTION]...
```

A locked keyring is unlocked first, which asks for its password.

| Argument | Meaning |
| --- | --- |
| `ITEM` | The label or the path of a secret, as list shows them |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `item` | string |
| `value` | string |

## set

Keep a secret in the keyring. It changes what can be changed back.

```sh
lysctl secret set LABEL VALUE [OPTION]...
```

A secret with the same attributes is replaced. Without any attribute, the label tells the secrets apart.

| Argument | Meaning |
| --- | --- |
| `LABEL` | What to call the secret |
| `VALUE` | What it holds (- asks for it, or reads standard input) |

| Option | Meaning |
| --- | --- |
| `-a, --attribute STRING` | A NAME=VALUE to find it by, as often as needed |

```sh
# ask for the password and keep it
lysctl secret set "Router" -
# keep it where programs look for that attribute
lysctl secret set "GitHub token" - --attribute service=github
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `label` | string |
| `attributes` | object from names to strings |

## remove

Delete a secret from the keyring. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl secret remove ITEM [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ITEM` | The label or the path of a secret, as list shows them |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `item` | string |

## collections

List the collections that hold the secrets. It changes nothing.

```sh
lysctl secret collections [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].path` | string |
| `[].label` | string |
| `[].locked` | boolean |
| `[].items` | integer |

</div>
