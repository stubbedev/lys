---
title: todo
outline: 2
---

<div v-pre>

# lysctl todo

The todos and their lists.

## list

List the todos that are not done. It changes nothing.

```sh
lysctl todo list [OPTION]...
```

| Option | Meaning |
| --- | --- |
| `--done` | List the last todos that are done instead |
| `--list STRING` | The name of the only list to show |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].uid` | string |
| `[].summary` | string |
| `[].description` | string, left out when empty |
| `[].list` | string |
| `[].due` | string or null |
| `[].all_day` | boolean |
| `[].priority` | integer |
| `[].percent` | integer |
| `[].repeats` | boolean |
| `[].parent` | string, left out when empty |
| `[].assigned` | string, left out when empty |
| `[].original` | string, left out when empty |
| `[].done` | string or null |

## search

Find todos by the words in them. It changes nothing.

```sh
lysctl todo search WORDS... [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `WORDS` | The words to look for |

With `--json` it prints an array of objects:

| JSON | Holds |
| --- | --- |
| `[].uid` | string |
| `[].summary` | string |
| `[].description` | string, left out when empty |
| `[].list` | string |
| `[].due` | string or null |
| `[].all_day` | boolean |
| `[].priority` | integer |
| `[].percent` | integer |
| `[].repeats` | boolean |
| `[].parent` | string, left out when empty |
| `[].assigned` | string, left out when empty |
| `[].original` | string, left out when empty |
| `[].done` | string or null |

## create

Add a todo from words. It changes what can be changed back.

```sh
lysctl todo create WORDS... [OPTION]...
```

A day, a time, how it repeats and !, !! or !!! for how urgent it is are understood.

| Argument | Meaning |
| --- | --- |
| `WORDS` | What to do, and by when |

| Option | Meaning |
| --- | --- |
| `--list STRING` | The list to add it to, the usual one unless given |

```sh
# add a todo that is due on Monday
lysctl todo create buy milk monday
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `description` | string, left out when empty |
| `list` | string |
| `due` | string or null |
| `all_day` | boolean |
| `priority` | integer |
| `percent` | integer |
| `repeats` | boolean |
| `parent` | string, left out when empty |
| `assigned` | string, left out when empty |
| `original` | string, left out when empty |
| `done` | string or null |
| `undo` | string |

## edit

Change a todo that is not done. It changes what can be changed back.

```sh
lysctl todo edit TODO [WORDS...] [OPTION]...
```

Only what is given changes. The words are read as those of a new todo: a day, a time, how it repeats and how urgent it is change those, and what is left is its new name. On another day it keeps its time.

| Argument | Meaning |
| --- | --- |
| `TODO` | The name or the uid of a todo |
| `WORDS` | What is to be another: a new name, a day, a time |

| Option | Meaning |
| --- | --- |
| `--clear STRING` | A part to have nothing in; can be given again (due, repeat, priority, location, categories) |
| `--list STRING` | The list to move it to, with its parts and all its times |
| `--times STRING` | Which times of a todo that repeats: this one, this and later ones, or all (this, later, all) (this when left out) |

```sh
# have a todo be due on Tuesday, and be more urgent
lysctl todo edit "buy milk" tuesday !!
# have a todo be due no more, in another list
lysctl todo edit "buy milk" --clear due --list Home
```

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `description` | string, left out when empty |
| `list` | string |
| `due` | string or null |
| `all_day` | boolean |
| `priority` | integer |
| `percent` | integer |
| `repeats` | boolean |
| `parent` | string, left out when empty |
| `assigned` | string, left out when empty |
| `original` | string, left out when empty |
| `done` | string or null |
| `undo` | string |
| `undo_then` | array of strings, left out when empty |

## done

Check a todo off. It changes what can be changed back.

```sh
lysctl todo done TODO [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TODO` | The name or the uid of a todo |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `description` | string, left out when empty |
| `list` | string |
| `due` | string or null |
| `all_day` | boolean |
| `priority` | integer |
| `percent` | integer |
| `repeats` | boolean |
| `parent` | string, left out when empty |
| `assigned` | string, left out when empty |
| `original` | string, left out when empty |
| `done` | string or null |
| `undo` | string |

## reopen

Take back that a todo is done. It changes what can be changed back.

```sh
lysctl todo reopen TODO [OPTION]...
```

| Argument | Meaning |
| --- | --- |
| `TODO` | The name or the uid of a todo |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `description` | string, left out when empty |
| `list` | string |
| `due` | string or null |
| `all_day` | boolean |
| `priority` | integer |
| `percent` | integer |
| `repeats` | boolean |
| `parent` | string, left out when empty |
| `assigned` | string, left out when empty |
| `original` | string, left out when empty |
| `done` | string or null |
| `undo` | string |

## delete

Delete a todo and its parts. The command it prints takes it back. It may ask first, and `--yes` answers yes.

```sh
lysctl todo delete TODO [OPTION]...
```

A todo that was assigned to you in a document or a chat is only deleted when its original there may go too.

| Argument | Meaning |
| --- | --- |
| `TODO` | The name or the uid of a todo |

| Option | Meaning |
| --- | --- |
| `--originals` | Delete the originals too of todos that were assigned to you in a document or a chat, which no undo brings back |
| `-y, --yes` | Do it without asking |

With `--json` it prints an object:

| JSON | Holds |
| --- | --- |
| `uid` | string |
| `summary` | string |
| `description` | string, left out when empty |
| `list` | string |
| `due` | string or null |
| `all_day` | boolean |
| `priority` | integer |
| `percent` | integer |
| `repeats` | boolean |
| `parent` | string, left out when empty |
| `assigned` | string, left out when empty |
| `original` | string, left out when empty |
| `done` | string or null |
| `undo` | string |

## watch

Print the todos that are not done, now and when they change. It changes nothing.

```sh
lysctl todo watch [OPTION]...
```

With `--json` it prints for each value, on a line of its own, an array of objects:

| JSON | Holds |
| --- | --- |
| `[].uid` | string |
| `[].summary` | string |
| `[].description` | string, left out when empty |
| `[].list` | string |
| `[].due` | string or null |
| `[].all_day` | boolean |
| `[].priority` | integer |
| `[].percent` | integer |
| `[].repeats` | boolean |
| `[].parent` | string, left out when empty |
| `[].assigned` | string, left out when empty |
| `[].original` | string, left out when empty |
| `[].done` | string or null |

</div>
