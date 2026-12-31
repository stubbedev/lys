---
title: contact
outline: 2
---

<div v-pre>

# lysctl contact

The contacts and their address books.

## list

List the contacts. It changes nothing.

```sh
lysctl contact list [OPTION]...
```

Cards of the same person in several address books are one contact.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].organization` | string, left out when empty |
| `[].title` | string, left out when empty |
| `[].emails` | array of objects, left out when empty |
| `[].emails[].value` | string |
| `[].emails[].label` | string, left out when empty |
| `[].phones` | array of objects, left out when empty |
| `[].phones[].value` | string |
| `[].phones[].label` | string, left out when empty |
| `[].links` | array of objects, left out when empty |
| `[].links[].value` | string |
| `[].links[].label` | string, left out when empty |
| `[].addresses` | array of objects, left out when empty |
| `[].addresses[].value` | string |
| `[].addresses[].label` | string, left out when empty |
| `[].birthday` | string, left out when empty |
| `[].note` | string, left out when empty |

## search

Find contacts by any of what their cards say. It changes nothing.

```sh
lysctl contact search WORDS... [OPTION]...
```

Words are found by how they begin, initials and parts of a number too, without accents. Those written to most come first.

| Argument | Meaning |
| --- | --- |
| `WORDS` | The words to look for |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].organization` | string, left out when empty |
| `[].title` | string, left out when empty |
| `[].emails` | array of objects, left out when empty |
| `[].emails[].value` | string |
| `[].emails[].label` | string, left out when empty |
| `[].phones` | array of objects, left out when empty |
| `[].phones[].value` | string |
| `[].phones[].label` | string, left out when empty |
| `[].links` | array of objects, left out when empty |
| `[].links[].value` | string |
| `[].links[].label` | string, left out when empty |
| `[].addresses` | array of objects, left out when empty |
| `[].addresses[].value` | string |
| `[].addresses[].label` | string, left out when empty |
| `[].birthday` | string, left out when empty |
| `[].note` | string, left out when empty |

## show

Show a contact in full. It changes nothing.

```sh
lysctl contact show CONTACT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `CONTACT` | The name, an address or the id of a contact |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `organization` | string, left out when empty |
| `title` | string, left out when empty |
| `emails` | array of objects, left out when empty |
| `emails[].value` | string |
| `emails[].label` | string, left out when empty |
| `phones` | array of objects, left out when empty |
| `phones[].value` | string |
| `phones[].label` | string, left out when empty |
| `links` | array of objects, left out when empty |
| `links[].value` | string |
| `links[].label` | string, left out when empty |
| `addresses` | array of objects, left out when empty |
| `addresses[].value` | string |
| `addresses[].label` | string, left out when empty |
| `birthday` | string, left out when empty |
| `note` | string, left out when empty |

## birthdays

List the birthdays and anniversaries, the next one first. It changes nothing.

```sh
lysctl contact birthdays [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].name` | string |
| `[].occasion` | string |
| `[].date` | string |
| `[].years` | integer, left out when empty |

## create

Add a contact. It changes what can be changed back.

```sh
lysctl contact create NAME [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NAME` | What the contact is called |

| Option | Meaning |
| --- | --- |
| `--birthday STRING` | The birthday, as 1990-03-31, or --03-31 without its year |
| `--book STRING` | The address book to add to, the usual one unless given |
| `--email STRING` | An address to write to, which can be given again |
| `--note STRING` | A note about the contact |
| `--organization STRING` | Where the contact works |
| `--phone STRING` | A number to call, which can be given again |

```sh
# add a contact with an address and a birthday
lysctl contact create "Ana Smith" --email ana@example.org --birthday 1990-03-31
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `organization` | string, left out when empty |
| `title` | string, left out when empty |
| `emails` | array of objects, left out when empty |
| `emails[].value` | string |
| `emails[].label` | string, left out when empty |
| `phones` | array of objects, left out when empty |
| `phones[].value` | string |
| `phones[].label` | string, left out when empty |
| `links` | array of objects, left out when empty |
| `links[].value` | string |
| `links[].label` | string, left out when empty |
| `addresses` | array of objects, left out when empty |
| `addresses[].value` | string |
| `addresses[].label` | string, left out when empty |
| `birthday` | string, left out when empty |
| `note` | string, left out when empty |
| `undo` | string |

## edit

Change a contact. It changes what can be changed back.

```sh
lysctl contact edit CONTACT [OPTION]...
```

Only what is given changes. The addresses or numbers that are given are then all there are.

| Argument | Meaning |
| --- | --- |
| `CONTACT` | The name, an address or the id of a contact |

| Option | Meaning |
| --- | --- |
| `--birthday STRING` | The birthday, as 1990-03-31, or --03-31 without its year |
| `--book STRING` | The address book to move the contact to |
| `--clear STRING` | A part to have nothing in; can be given again (name, email, phone, organization, birthday, note) |
| `--email STRING` | An address to write to, which can be given again |
| `--name STRING` | What the contact is called |
| `--note STRING` | A note about the contact |
| `--organization STRING` | Where the contact works |
| `--phone STRING` | A number to call, which can be given again |

```sh
# change where a contact works, and forget the birthday
lysctl contact edit "Ana Smith" --organization Noma --clear birthday
# add an address to the one there is
lysctl contact edit ana@example.org --email ana@example.org --email ana@noma.example
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `name` | string |
| `organization` | string, left out when empty |
| `title` | string, left out when empty |
| `emails` | array of objects, left out when empty |
| `emails[].value` | string |
| `emails[].label` | string, left out when empty |
| `phones` | array of objects, left out when empty |
| `phones[].value` | string |
| `phones[].label` | string, left out when empty |
| `links` | array of objects, left out when empty |
| `links[].value` | string |
| `links[].label` | string, left out when empty |
| `addresses` | array of objects, left out when empty |
| `addresses[].value` | string |
| `addresses[].label` | string, left out when empty |
| `birthday` | string, left out when empty |
| `note` | string, left out when empty |
| `undo` | string |
| `undo_then` | array of strings, left out when empty |

## delete

Delete a contact. The command it prints takes it back. It may ask first, and `--yes` answers yes.

```sh
lysctl contact delete CONTACT [OPTION]...
```

All cards of the contact are deleted, on the server of an account too.

| Argument | Meaning |
| --- | --- |
| `CONTACT` | The name, an address or the id of a contact |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string, left out when empty |
| `contacts` | integer |
| `undo` | string |

## undo

Take a change back. It changes what can be changed back.

```sh
lysctl contact undo CHANGE [OPTION]...
```

A change can be taken back once, and for as long as lys-contacts runs.

| Argument | Meaning |
| --- | --- |
| `CHANGE` | What the change printed |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `undo` | string |

## import

Add the contacts of a .vcf file. It changes what can be changed back.

```sh
lysctl contact import FILE [OPTION]...
```

One that is there already becomes as the file has it.

| Argument | Meaning |
| --- | --- |
| `FILE` | The .vcf file |

| Option | Meaning |
| --- | --- |
| `--book STRING` | The address book to add to, the usual one unless given |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `name` | string, left out when empty |
| `contacts` | integer |
| `undo` | string |

## export

Write contacts to a .vcf file. It changes what can be changed back.

```sh
lysctl contact export FILE [CONTACTS...] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `FILE` | The file to write |
| `CONTACTS` | The contacts to write, all of them unless given |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `file` | string |
| `contacts` | integer |

## books

List the address books. It changes nothing.

```sh
lysctl contact books [OPTION]...
```

An address book is kept by lys-contacts alone, in a folder of .vcf files or on the server of an account.

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].kind` | string |
| `[].account` | string, left out when empty |
| `[].folder` | string, left out when empty |
| `[].read_only` | boolean |
| `[].state` | string |
| `[].error` | string, left out when empty |
| `[].waiting` | integer |

## sync

Sync the address books now. It changes what can be changed back.

```sh
lysctl contact sync [OPTION]...
```

With `--json` it prints an empty object.

## watch

Print the contacts, now and when they change. It changes nothing.

```sh
lysctl contact watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].name` | string |
| `[].organization` | string, left out when empty |
| `[].title` | string, left out when empty |
| `[].emails` | array of objects, left out when empty |
| `[].emails[].value` | string |
| `[].emails[].label` | string, left out when empty |
| `[].phones` | array of objects, left out when empty |
| `[].phones[].value` | string |
| `[].phones[].label` | string, left out when empty |
| `[].links` | array of objects, left out when empty |
| `[].links[].value` | string |
| `[].links[].label` | string, left out when empty |
| `[].addresses` | array of objects, left out when empty |
| `[].addresses[].value` | string |
| `[].addresses[].label` | string, left out when empty |
| `[].birthday` | string, left out when empty |
| `[].note` | string, left out when empty |

</div>
