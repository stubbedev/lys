# How it works

`lys-notes` serves the notes of a session. The shell, `lysctl` and the MCP server ask
it over D-Bus, through the `notes/notesapi` package, and read no note file themselves.

| File | What it is |
| --- | --- |
| `$XDG_DATA_HOME/lys-shell/notes` | The notes, unless another folder is chosen in Settings or named by `--folder` |
| `$XDG_CACHE_HOME/lys-notes/index.db` | Titles, words, tags, links and folders. Delete it at any time: it is made again from the files |
| `$XDG_DATA_HOME/lys-notes/versions.db` | What the notes held before they were changed |

## The files are the truth

The folder is watched, so a change by another program shows at once. A file is written
only by an edit, and the lines an edit did not touch stay byte for byte as they were:
unusual Markdown, front matter, line ends, and bytes that are not UTF-8.

| Not a note | |
| --- | --- |
| Hidden files and folders | left alone |
| Files over 16 MiB, or with a name that is not UTF-8 | left out, and said so in the log |
| Links to folders | not followed; a link to a file is a note, and written where it leads |

## Names of folders

A folder is made in one that is there. Refused, each with its own error, are a name that
is taken, one that starts with a dot, one that is too long for the disk, and one that no
folder can have (empty, `..`, or not UTF-8). A folder cannot be moved into itself.

## Links

A link between notes is plain Markdown, the path from the one to the other:
`[Plan](../work/plan.md)`. `[[Plan]]` and `[Plan](lys:note/work/plan.md)` work too. Where
no note is at that path, a link means the notes whose file name or title it has, in
capitals or not. Moving a note changes no other file.

`lys:note/` and the path is the address for other programs. Its media type is
`x-scheme-handler/lys+note`, which the window's desktop file declares: other apps
of lys can so open links to things of their own. A program outside of lys asks for
whatever opens `lys:` links; `dev.stubbe.lys.link.desktop` of lys-shell answers with
`lysctl file open`, which hands the link on to the app of its kind.

## Two edits at once

An edit names the text it started from. When the file holds something else by then, the
two are merged line by line. Where both changed the same lines, the file keeps the other
edit and ours becomes a new note beside it. An edit of a note that was moved meanwhile
goes to where the note is now. A file is put in place whole, or not at all,
and the text it replaces is looked at once more as it is.

## Versions

What a note held before an edit is kept, at most once in ten minutes while it is being
written here, and always when another program wrote it last. All versions of the last day
stay, then one an hour for a week, one a day for 90 days and one a week.

## D-Bus API

`dev.stubbe.lys.Notes1` at `/dev/stubbe/lys/Notes`, interface `dev.stubbe.lys.Notes1`.
`notes/notesapi` holds its types and a client. A note is named by the path of its file
in the folder, such as `work/plan.md`.

| Methods | |
| --- | --- |
| `Home`, `List`, `Search`, `Find`, `Folders`, `Tags`, `Entry`, `Read`, `Linked`, `LinksTo` | reading |
| `MoveHome` | takes the notes to another folder that has no file of the same names, or leaves all of them |
| `Create`, `Write`, `Pin`, `Move`, `Delete` | changing them |
| `CreateFolder`, `RenameFolder`, `DeleteFolder` | changing the folders; a folder is named by its path, such as `work/2026` |
| `Versions`, `VersionText`, `Restore` | what a note once held |
| `Undo` | takes a change back by the token it answered with |

`NotesChanged` names the notes that changed and those that were renamed. The errors are
under `dev.stubbe.lys.Notes1.Error`.

The [window](/notes/window) is `lys-notes-client`, with `dev.stubbe.lys.NotesClient1` at
`/dev/stubbe/lys/NotesClient`:

| Methods | |
| --- | --- |
| `Open`, `OpenSmall` | show a note in the window, or in a small one of its own |
| `Write`, `WriteSmall` | begin a note there |
| `Search` | looks for words in the window |
