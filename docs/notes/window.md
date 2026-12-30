# Write and find notes

Open **Notes** from the launcher, or run `lys-notes-client`. It reopens on the folder
you left. There is nothing to save: what you type is in the file half a second later,
and at once when you leave the window.

<Shot name="notes" alt="The notes in a list beside one with a callout, todos and a table" themed />

Press **F1** in the window for its list of keys.

## Write

**Ctrl+N** begins a note in the folder that is listed. The first line is its title.
Type `/` for headings, lists, tables and the rest, or write Markdown and it takes shape
as you go. Select text for the bar to make it bold or a link.

- **Pictures:** paste or drop one, and its file is kept beside the note.
- **Files:** drop one to link to it. A link opens only files in the notes folder, and
  no programs; for any other you are offered to see it in Files.
- **Links:** **Ctrl+K** on a word. After you paste one, **Tab** puts the title of the
  page in place of the address; the page is not asked for it before.
  A message dropped from Mail, a todo from Calendar, or a link from a browser, is linked
  by its title. A link pasted on a line of its own becomes a card with the page's title
  and site instead. **Show as Card**, in the menu of such a link, does that without
  asking the page.
- **Mentions:** `@` and a word finds people, events, todos and notes. `@tomorrow` is a
  link to that day, and `@tomorrow 9:00` can be a reminder in Calendar too.
  Rest the pointer on somebody, or press **Ctrl+Shift+I** in the name, to see their card.
- **Tags:** write `#tag` anywhere.
- **Todos:** an item to do that says when, such as `- [ ] Buy tickets on Friday`, is
  offered to Calendar; **Tab** or **Ctrl+Shift+T** adds it. The todo links to the note
  and the item to the todo. Nothing is added by itself.
- **Templates:** **Ctrl+Shift+N** begins a note as a meeting note or as one of your
  templates. **More → Save as Template** makes one, in the folder `Templates`. `{date}`
  and `{time}` in it become those of the new note.

When the same line was changed by another program meanwhile, both are kept: the
window goes on with a note of its own.

## Rearrange a note

Beside the block under the pointer are a plus, which adds a block below it, and a grip.
Drag the grip to move the block, into and out of lists and folded sections too, or press
it for **Turn Into**, **Duplicate**, **Copy Link to Block** and the rest.

| Key | |
| --- | --- |
| **Escape** | selects the block of the caret |
| **Up**, **Down** | the block above or below; with **Shift** more of them |
| **Ctrl+Shift+Up**, **Ctrl+Shift+Down** | moves it |
| **Space** or **Enter** | opens its menu |
| **Ctrl+Enter** | opens or closes a folded section |

The rows and columns of a table have handles on its edges that do the same.

These are kept as Markdown that other programs read:

| In the menu | In the file |
| --- | --- |
| Folding Section | `<details>` |
| Callout | `> [!NOTE]`, as on GitHub |
| Table of Contents | `[TOC]` |

**Add Icon**, over the title, gives a note an emoji or a symbol, which shows wherever the
note is named. It is `icon:` in the front matter.

## Link notes

Type `[[` and a word of the other note, and choose it. **Ctrl** and a press on the link
opens the note. Under a note are those that link to it.

- **Written by hand:** `[[Groceries]]` is a link to the note of that title or file
  name. If there is none, opening it begins one.
- **From anywhere else:** **Copy Link**, **Ctrl+Shift+L**, copies the address of a note,
  such as `lys:note/work/plan.md`. Programs of the desktop open it in Notes.
- **Moved notes:** a link still finds a note that went to another folder, by the name of
  its file.

## Take a note elsewhere

**More → Copy** puts the note on the clipboard as formatted text, for a mail or a
document, or as Markdown. **More → Export** writes it to a file:

- **PDF**, on the paper of your country.
- **Web Page**, one file with the pictures in it.
- **Markdown**, the note as it is, with its pictures in a folder of the same name beside
  it. Other files there are replaced only after you say so.

The text of a PDF can be searched and selected, and its links work. Pictures from outside
of the notes folder are left out, and the message at the end names them.

## What a note once said

**More → History**, **Ctrl+Shift+H**, lists what the note held before, by the day
it was written, beside the note as it was then. What a version added and took away is
marked in its text; **Show Changes** turns that off. **Restore** puts an older version
back; what the note holds now is kept as a version too, and **Undo** takes it back. In
a narrow window the versions are in a menu at the top. **Escape** closes the history.

## A quick note over anything

`lysctl note new --small` opens a small window that floats over the others, for a key
of your own. **Escape** closes it, and what you wrote is an ordinary note. **Open in a
Small Window**, **Ctrl+Shift+O**, does the same with one you have.

```yaml
binds:
  - {chord: $mod + N, action: exec lysctl note new --small}
```

## Find

- **In all notes:** **Ctrl+Shift+F**. **Down** goes from the words to what was found.
  The beginning of a word finds it, `"words in quotes"` stand together and `-word` leaves
  out the notes with it. From four letters on, a part of a word finds it too, after the
  others, and a mistyped word finds the one closest to it, which a line then says.
- **In this note:** **Ctrl+F** marks every match, the one you are at with a frame.
  **Enter** goes to the next and **Shift+Enter** back.
- **Replace:** **Ctrl+H** replaces one match or all of them. **Ctrl+Z** takes it back.

## Keep order

- **Folders:** **Ctrl+Shift+D** makes one in the folder that is listed. **F2** renames
  it and **Delete** puts it in the trash with its notes.
- **Move a note:** drag it onto a folder, or press **Ctrl+M**. The pictures beside
  it go along, and stay as well where another note shows them.
- **Pin a note:** **Ctrl+D** has it in **Pinned**, in the sidebar.
- **Delete a note:** **Delete** in the list. It goes to the trash.

**Ctrl+Z** outside of a text takes back any of these.

**F9** hides the sidebar and **Shift+F9** all but the note.
