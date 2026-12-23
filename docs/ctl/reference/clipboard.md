---
title: clipboard
outline: 2
---

<div v-pre>

# lysctl clipboard

The clipboard, and what it remembers.

## list

List what the clipboard remembers, newest first. It changes nothing.

```sh
lysctl clipboard list [OPTION]...
```

The preview is the start of a text on one line, or the paths of files; get prints all that an entry holds. An ID is good until the shell restarts. What a password manager marks as secret is not remembered.

| Option | Meaning |
| --- | --- |
| `-k, --kind STRING` | Only entries of this kind (text, files, image, other) |
| `-n, --limit INTEGER` | How many entries to list (20 when left out) |

```sh
# show the last image that was copied
lysctl clipboard list --kind image -n 1
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].mime` | string |
| `[].kind` | string (text, files, image, other) |
| `[].pinned` | boolean |
| `[].size` | integer |
| `[].preview` | string, left out when empty |

## status

Print how many entries the clipboard remembers. It changes nothing.

```sh
lysctl clipboard status [OPTION]...
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `entries` | integer |

## get

Print what an entry holds. It changes nothing.

```sh
lysctl clipboard get ID [OPTION]...
```

It is printed byte for byte, an image too. In JSON it is text, or base64 data when it is no UTF-8 text.

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of an entry, as list shows it |

```sh
# save an image that was copied
lysctl clipboard get 12 > picture.png
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `text` | string, left out when empty |
| `data` | string, left out when empty |

## copy

Put a text on the clipboard. It changes what can be changed back.

```sh
lysctl clipboard copy TEXT [OPTION]...
```

It stays there after the command is done. Standard input is copied as it is, with the end of its last line.

| Argument | Meaning |
| --- | --- |
| `TEXT` | The text (- reads standard input) |

```sh
# copy a text
lysctl clipboard copy "See you at 8"
# copy what a file holds
lysctl clipboard copy - < notes.txt
```

With `--json` it prints an empty object.

## restore

Put an entry back on the clipboard. It changes what can be changed back.

```sh
lysctl clipboard restore ID [OPTION]...
```

An entry comes back in the type that list shows, and a text in every type of text. It is on the clipboard once the command is done.

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of an entry, as list shows it |

With `--json` it prints an empty object.

## pin

Keep an entry until it is unpinned or removed. It changes what can be changed back.

```sh
lysctl clipboard pin ID [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of an entry, as list shows it |

With `--json` it prints an empty object.

## unpin

Let an entry make way for newer ones again. It changes what can be changed back.

```sh
lysctl clipboard unpin ID [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of an entry, as list shows it |

With `--json` it prints an empty object.

## remove

Forget an entry, pinned or not. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl clipboard remove ID [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `ID` | The ID of an entry, as list shows it |

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

## clear

Forget every entry that is not pinned. What it does cannot be undone. It may ask first, and `--yes` answers yes.

```sh
lysctl clipboard clear [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `-y, --yes` | Do it without asking |

With `--json` it prints an empty object.

## watch

Print how many entries the clipboard remembers, and whenever that changes. It changes nothing.

```sh
lysctl clipboard watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an object:

| JSON | Holds |
| --- | --- |
| `entries` | integer |

</div>
