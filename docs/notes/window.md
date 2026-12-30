# Write and find notes

Open **Notes** from the launcher, or run `lys-notes-client`. What you type is saved half a
second later. **F1** lists the keys.

<Shot name="notes" alt="The notes in a list beside one with a callout, todos and a table" themed />

## Write

**Ctrl+N** begins a note. The first line is its title. Type `/` for headings, lists, tables
and the rest, or write Markdown. Select text to format it.

| To add | Do this |
| --- | --- |
| A picture | Paste or drop it; its file is kept beside the note |
| A link to a file | Drop the file |
| A link to a web page | **Ctrl+K** on a word, or paste the address; **Tab** then puts the page's title in its place |
| A link to a mail, a todo or a person | Drop it from its app |
| A person, event, todo or note | `@` and a word |
| A day | `@tomorrow`, or `@tomorrow 9:00` for a reminder |
| A tag | `#tag` |
| A todo in Calendar | Write `- [ ] Buy tickets on Friday`, then **Tab** or **Ctrl+Shift+T** |
| A note from a template | **Ctrl+Shift+N** |

**More → Save as Template** puts a note in the folder `Templates`. `{date}` and `{time}` in it
become those of the new note:

```markdown
# Standup {date}
- [ ] Yesterday
- [ ] Today
```

::: tip What a link may open
A link opens only files in the notes folder, and no programs. A web page is asked for only
when you put its title in, or paste its address on a line of its own, which makes a card.
:::

## Rearrange a note

Drag the grip beside a block to move it, or press it for **Turn Into**, **Duplicate** and
**Copy Link to Block**. The edges of a table have the same handles.

| Key | |
| --- | --- |
| **Escape** | selects the block of the caret |
| **Up**, **Down** | the block above or below; with **Shift** more of them |
| **Ctrl+Shift+Up**, **Ctrl+Shift+Down** | moves it |
| **Space** or **Enter** | opens its menu |
| **Ctrl+Enter** | opens or closes a folded section |

These are kept as Markdown that other programs read:

| In the menu | In the file |
| --- | --- |
| Folding Section | `<details>` |
| Callout | `> [!NOTE]`, as on GitHub |
| Table of Contents | `[TOC]` |
| Add Icon, over the title | `icon:` in the front matter |

## Link notes

Type `[[` and a word of the other note, and choose it. **Ctrl** and a click opens a link.
Under a note are those that link to it.

```markdown
[[Groceries]]             the note with that title or file name
[Plan](../work/plan.md)   the note at that path
```

**Ctrl+Shift+L** copies a link for other programs, and `lysctl` opens it:

```sh
lysctl file open lys:note/work/plan.md
```

A link still finds a note that moved, by the name of its file.

## Take a note elsewhere

**More → Copy** puts the note on the clipboard as formatted text or as Markdown.
**More → Export** writes it to a file:

| Format | What you get |
| --- | --- |
| **PDF** | Pages with text that can be searched, and links that work |
| **Web Page** | One file with the pictures in it |
| **Markdown** | The note as it is, with its pictures in a folder beside it |

Pictures from outside of the notes folder are left out, and a message names them.

## What a note once said

**Ctrl+Shift+H** lists what the note held before, with what each version added and took away
marked. **Restore** puts a version back, and **Undo** takes that back.

## A quick note over anything

`lysctl note compose --small` opens a small window that floats over the others, for a key
of your own. **Escape** closes it, and what you wrote is an ordinary note. **Open in a
Small Window**, **Ctrl+Shift+O**, does the same with one you have.

```yaml
binds:
  - {chord: $mod + N, action: exec lysctl note compose --small}
```

## Find

| To | Press |
| --- | --- |
| Search all notes | **Ctrl+Shift+F**; `"words in quotes"` stand together and `-word` leaves out |
| Search this note | **Ctrl+F**; **Enter** and **Shift+Enter** go to the next and the one before |
| Replace in this note | **Ctrl+H** |

## Keep order

| To | Do this |
| --- | --- |
| Make a folder | **Ctrl+Shift+D** |
| Rename a folder | **F2** |
| Move a note | Drag it onto a folder, or **Ctrl+M** |
| Pin a note | **Ctrl+D** |
| Put a note or folder in the trash | **Delete** in the list |
| Take back any of these | **Ctrl+Z** outside of a text |
| Hide the sidebar, or all but the note | **F9**, **Shift+F9** |
