---
title: vault
outline: 2
---

<div v-pre>

# lysctl vault

The Bitwarden vault.

## status

Show whether the vault is open, and for which account. It changes nothing.

```sh
lysctl vault status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `state` | string |
| `email` | string, left out when empty |
| `items` | integer |
| `syncing` | boolean |
| `last_sync` | string, left out when empty |
| `error` | string, left out when empty |

## list

List the vault's items, without what they hold. It changes nothing.

```sh
lysctl vault list [QUERY] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `QUERY` | Only those with these words in the name, username, folder or addresses |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].type` | string |
| `[].name` | string |
| `[].folder` | string, left out when empty |
| `[].organization` | string, left out when empty |
| `[].favorite` | boolean |
| `[].reprompt` | boolean |
| `[].undecryptable` | boolean |
| `[].username` | string, left out when empty |
| `[].uris` | array of strings |
| `[].card_brand` | string, left out when empty |
| `[].fields` | array of strings |

## get

Print one field of an item. It changes nothing.

```sh
lysctl vault get ITEM [FIELD] [OPTION]...
```

Without FIELD it is the item's first, which is the password of a login.

| Argument | Meaning |
| --- | --- |
| `ITEM` | The name or the ID of an item, as list shows them |
| `FIELD` | What to print of it (username, password, totp, card-number, card-code, email, notes) |

| Option | Meaning |
| --- | --- |
| `--password -` | The master password, for an item that asks for it (- asks for it, or reads standard input) |

```sh
# print the code of this moment
lysctl vault get GitHub totp
# ask for the master password, which a guarded item needs
lysctl vault get Bank --password -
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `item` | string |
| `field` | string (username, password, totp, card-number, card-code, email, notes) |
| `value` | string |
| `expires` | string, left out when empty |

## lock

Lock the vault. It changes what can be changed back.

```sh
lysctl vault lock [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `state` | string |

## sync

Fetch the open vault from its server again. It changes what can be changed back.

```sh
lysctl vault sync [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `state` | string |
| `email` | string, left out when empty |
| `items` | integer |
| `syncing` | boolean |
| `last_sync` | string, left out when empty |
| `error` | string, left out when empty |

</div>
