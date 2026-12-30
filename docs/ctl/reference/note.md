---
title: note
outline: 2
---

<div v-pre>

# lysctl note

The notes and their folders.

## list

List the notes, the last changed first. It changes nothing.

```sh
lysctl note list [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `--folder STRING` | The only folder to list |
| `--pinned` | List only the pinned notes |
| `--tag STRING` | The tag that the listed notes have |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].path` | string |
| `[].title` | string |
| `[].excerpt` | string, left out when empty |
| `[].tags` | array of strings |
| `[].pinned` | boolean |
| `[].modified` | string |

## search

Find notes by the words in them. It changes nothing.

```sh
lysctl note search WORDS... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WORDS` | The words to look for |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].path` | string |
| `[].title` | string |
| `[].excerpt` | string, left out when empty |
| `[].tags` | array of strings |
| `[].pinned` | boolean |
| `[].modified` | string |

## read

Print the text of a note. It changes nothing.

```sh
lysctl note read NOTE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

| Option | Meaning |
| --- | --- |
| `--version INTEGER` | The version to print, as versions lists it, instead of what the note holds now |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `text` | string, left out when empty |
| `data` | string, left out when empty |

## create

Write a new note. It changes what can be changed back.

```sh
lysctl note create TEXT [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TEXT` | The text in Markdown (- reads standard input) |

| Option | Meaning |
| --- | --- |
| `--folder STRING` | The folder to put it in, that of all notes unless given |

```sh
# start a note in the folder home
lysctl note create '# Groceries' --folder home
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## write

Replace the text of a note. It changes what can be changed back.

```sh
lysctl note write NOTE [OPTION]...
```

What it held before is kept as a version.

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

| Option | Meaning |
| --- | --- |
| `-t, --text STRING` | The text in Markdown (- reads standard input) |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## delete

Put a note in the trash. It changes what can be changed back.

```sh
lysctl note delete NOTE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## pin

Pin a note. It changes what can be changed back.

```sh
lysctl note pin NOTE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## unpin

Let go of a pinned note. It changes what can be changed back.

```sh
lysctl note unpin NOTE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## move

Move a note to another folder. It changes what can be changed back.

```sh
lysctl note move NOTE [FOLDER] [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |
| `FOLDER` | The folder to move it to, that of all notes unless given |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## versions

List what a note once held. It changes nothing.

```sh
lysctl note versions NOTE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].version` | integer |
| `[].written` | string |
| `[].bytes` | integer |

## restore

Give a note the text it once had. It changes what can be changed back.

```sh
lysctl note restore NOTE VERSION [OPTION]...
```

What it holds now is kept as a version.

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |
| `VERSION` | The version, as versions lists it |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## folders

List the folders of the notes. It changes nothing.

```sh
lysctl note folders [OPTION]...
```

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].folder` | string |
| `[].notes` | integer |

## create-folder

Make a folder for notes. It changes what can be changed back.

```sh
lysctl note create-folder FOLDER [OPTION]...
```

The folder it goes into has to be there.

| Argument | Meaning |
| --- | --- |
| `FOLDER` | The path of a folder in the folder of the notes |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `notes` | integer |

## rename-folder

Rename a folder of notes, or move it into another. It changes what can be changed back.

```sh
lysctl note rename-folder FOLDER TO [OPTION]...
```

The notes in it go with it.

| Argument | Meaning |
| --- | --- |
| `FOLDER` | The path of a folder in the folder of the notes |
| `TO` | The path it is to have |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `notes` | integer |

## delete-folder

Put a folder of notes in the trash with all that is in it. It changes what can be changed back.

```sh
lysctl note delete-folder FOLDER [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `FOLDER` | The path of a folder in the folder of the notes |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `folder` | string |
| `notes` | integer |

## open

Open a note in the Notes window. It changes what can be changed back.

```sh
lysctl note open NOTE [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `NOTE` | The path of a note in the folder of the notes, or its title |

| Option | Meaning |
| --- | --- |
| `--small` | In a small window that floats over the others |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `id` | string |
| `path` | string |
| `title` | string |
| `excerpt` | string, left out when empty |
| `tags` | array of strings |
| `pinned` | boolean |
| `modified` | string |

## compose

Begin a note in the Notes window. It changes what can be changed back.

```sh
lysctl note compose [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `--small` | In a small window that floats over the others |

```sh
# begin a quick note, over the other windows
lysctl note compose --small
```

With `--json` it prints an empty object.

## watch

Print the notes, now and when they change. It changes nothing.

```sh
lysctl note watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an array of objects:

| JSON | Holds |
| --- | --- |
| `[].id` | string |
| `[].path` | string |
| `[].title` | string |
| `[].excerpt` | string, left out when empty |
| `[].tags` | array of strings |
| `[].pinned` | boolean |
| `[].modified` | string |

</div>
