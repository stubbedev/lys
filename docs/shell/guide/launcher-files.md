---
title: Files, mail and calendar
---

# Files, mail and calendar

How the search panel finds your files, messages, people, events, notes and what you copied. [Launcher](/shell/guide/launcher) has the panel itself.

## File index

lys-shell keeps one index of file names for the search panel's files and projects and combi's file search, opened the first time either asks for files and kept for the shell's lifetime. It is walked once, breadth first from each root (default: home), at most 50,000 entries and 8 levels, on one filesystem, skipping hidden names, the names a folder's `.hidden` file lists and `node_modules`, `vendor`, `target`, `build`, `dist`, `venv`, `__pycache__` and `result`; after that it follows every indexed folder through inotify, so a file created, renamed or deleted shows in the next search without a walk. Recent files from `recently-used.xbel` rank higher. Set `launcher.search.file-roots` when the home directory is too large to index fully, and `launcher.search.file-exclude` for more folder names to skip.

## Content search

The File contents source finds the files under the folders `launcher.search.content-roots` names by their text: text files (Markdown and source among them), PDFs, and the office documents and e-books [Quick Look](/shell/guide/launcher#preview-pane) reads. Nothing is read until a folder is named there (the [Launcher modes](/settings/) page's **Folders Searched by Their Text**), because indexing reads every file; each of `file-roots` is off by default, and naming it or a folder inside it opts that folder in. Each must be one of `file-roots`, or inside one, so the [file index](#file-index)'s inotify watches follow it: a file created, rewritten or deleted is read again or forgotten. Hidden folders, the names a `.hidden` file lists and `file-exclude` are never read. Documents are read by the same confined `lys-docthumb` process Quick Look reads them through, never by the shell itself and never by another program.

The Screenshot text source finds the screenshots in the [screenshot](/shell/config/modules/screenshot) folder by the text OCR reads in them, each read once and again only once it changes; it reads Latin script in the fonts the desktop has. OCR runs while `screenshot-text` is among the sources in [`launcher.search.providers`](/shell/config/types#launcher-search-provider).

Both read in the background, on a thread at the lowest CPU and I/O priority, at most 1 MiB of text of a file and 256 MiB in all, into `$XDG_CACHE_HOME/lys-shell/content-index.db`, an SQLite FTS5 index; a file over 64 MiB, encrypted or damaged is skipped until it changes. A search asks the index from three typed letters, every word typed matched as the start of a word; the pane shows up to twelve lines that matched, the matches marked. A row acts as a file row does, and a file gone since it was found says so.

## Files in combi

`-show combi` finds files by name beside the other modes' rows, from the [file index](#file-index). With an empty query it lists your recently used files; as you type, recent files come first, then the best name matches: the whole name, then its start, then the start of a word in it, then anywhere inside it; then the shorter name, then the shallower file. A query of one character looks only at recent files, and until it is four characters long file rows follow the other modes' rows instead of competing with them. Each row shows the file's name and, dimmed, its folder (`~` for your home), with a thumbnail where one can be made.

Type `!files` before a query to list files alone. `Enter` opens the file in its default app; `Shift+Enter` (the `accept-alt` action in `launcher.keybindings`) shows it selected in its folder in the file manager, lys-files on a lys desktop.

File rows are on by default. Set `launcher.combi.files: false` to leave them out, even when `launcher.combi.modes` names `files`:

```yaml
launcher:
  combi:
    files: false
```

## Drives, trash and projects

The Drives source lists the filesystems on removable drives that UDisks2 sees and the phones and cameras plugged in over USB (MTP), mounted or not, with their size and where they are mounted. `Enter` opens one in Files, mounting it first; the actions panel offers **Mount** or **Unmount**, and **Eject**, which unmounts it and powers the drive off so it can be unplugged. A drive that cannot be unmounted because a program holds files on it says which programs, by the command names of the processes whose working directory or open files are on it. A phone's MTP session is held by the shell, shared with lys-files; a locked phone says to unlock it and allow access. A locked encrypted drive is unlocked from Files.

The Trash source offers **Open in Files** to show the trash in lys-files, and **Empty Trash** while the trash, in the home folder and on every mounted drive, holds anything, with how many items; it asks for a second Enter, and says so when the trash was emptied meanwhile.

The Projects source lists the folders of the [file index](#file-index) that hold a git repository (a `.git` folder, or the `.git` file of a worktree or submodule), each under the folder it is in. `Enter` opens a terminal in the project; the actions panel offers **Open in Editor**, which runs `$VISUAL`, else `$EDITOR`, on the project in the terminal and says so when neither is set, **Open in Files** and **Copy Path**. The projects are found again only once the index changes.

On a file row, **Reveal in Files** shows the file selected in its folder in the file manager, through `org.freedesktop.FileManager1`'s `ShowItems`, and **Open With…** lists the apps that open the file's type, its default first, to open it in one.

Each source reads its service once as the panel opens, never as you type; a service that is not running offers no rows and no error. A drive, project or file gone since it was listed says so instead of acting.

## Recent captures

The Recent Captures source lists the twenty newest screenshots and recordings, newest first: the screenshots are the files of the [screenshot](/shell/config/modules/screenshot) directory that end as its `filename-format` does, the recordings those the [recorder](/shell/config/modules/recorder) saved (`lys-shell-*.mkv` or `.mp4`, instant replays included) in its output directory. No other folder is read. Each shows its thumbnail, and its preview in the pane and in Quick Look. Its actions: **Open**, **Copy** (a screenshot as a picture and as a file, a recording as a file), **Reveal in Files**, **Send by Mail** when lys-mail runs, and **Move to Trash** (`Ctrl+Backspace`), which asks for a second Enter. The list is read again only once a directory changes; a capture gone since it was listed says so.

## Clipboard history

The shell keeps what you copy in memory, up to [`clipboard.history-mib`](/shell/config/clipboard). A selection marked secret by a password manager is never kept.

An app usually offers a copy in several types; the history keeps one of them, the files before an image before the text, and that is the type an entry is put back in. Formatted text comes back as plain text, which every app that takes text can paste.

Scripts reach the history with `lysctl clipboard`: `list` shows the entries, each with a one-line preview, `get` prints one whole, `restore` puts one back.

The clipboard outlives the app you copied from: when that app quits, the shell takes the clipboard over with the copy it kept, so it still pastes. A secret selection, and anything else the history did not keep, is gone with its app.

`Enter` on an entry puts it back on the clipboard and pastes it into the window that was focused before the launcher opened, text, images and files alike. The paste is `Shift+Insert`, which toolkits and terminals both take, so the entry goes on the primary selection as well. `Ctrl+Enter` (`Shift+Enter` in `-show clipboard`) only puts it back. Dismissing the launcher pastes nothing.

- **Pin** an entry from the actions panel (`Ctrl+K`). Pinned entries are listed first and stored, byte for byte, in `$XDG_DATA_HOME/lys-shell/clipboard-pinned/` (readable only by you), within `clipboard.pinned-mib`. A pin over that budget is refused.
- **Forget** a row with `Ctrl+Backspace`; `Clear Unpinned` forgets the rest.
- `clipboard.persist: true` stores the whole history in `$XDG_DATA_HOME/lys-shell/clipboard-history/`; turning it off empties that folder. Stored entries load when first listed.

In `lysctl launcher -show clipboard`, `kb-custom-1` forgets the entry, `kb-custom-2` every unpinned one, `kb-custom-3` pins or unpins it.

## Wallpaper picker

`-show wallpaper`, or the Choose Wallpaper row, opens a grid of the images in `wallpaper.picker-directories` (default: the cycling directory and the `Wallpapers` folder in your pictures directory), filtered as you type. The selected image is previewed on the picker's monitor, and with `styling.theme-provider: wallpaper` re-themes the shell. `Enter` keeps it for that monitor, `Ctrl+Enter` for every monitor, `Esc` restores the previous one. The choice is saved to the config. Thumbnails are shared freedesktop thumbnails in `$XDG_CACHE_HOME/thumbnails/large`.

## Notes

`note call the bank about the card` saves a note; **New Note** (from two typed letters) takes one typed in its own level and saves it on Enter. Each note is a Markdown file in `$XDG_DATA_HOME/lys-shell/notes/`, named by when it was made and written atomically, so the folder can be synced or edited elsewhere. From two typed letters the notes are listed, the one changed last first, titled by their first line and found by their text; the preview lays a note out as Markdown. The actions panel offers **Open Note Window**, **Open** (in the default app for Markdown), **Copy Text** and **Delete Note** (`Ctrl+Backspace`). A note deleted or moved since it was listed says so.

**Open Note Window** edits the note in place in a small window of its own, which lys-wm floats and pins to every workspace of its output and opens where the last note window closed (a `rules` entry for the app ID `dev.stubbe.lys.Note` overrides either; see the [lys-wm rules](/wm/config)). Each note has one window: opening a note that is open brings its window to the front. The text saves atomically half a second after the last edit and as the window closes; a save that fails, or a note deleted meanwhile, says so under the text, and a deleted note is not made again. Escape closes the window. The Markdown shortcuts:

| Key | Does |
| --- | --- |
| `Ctrl+B` | Bold: `**` around the selection, or off it |
| `Ctrl+I` | Italic: `_` around the selection, or off it |
| `Ctrl+Shift+X` | Strikethrough: `~~` around the selection, or off it |
| `Ctrl+E` | Inline code: `` ` `` around the selection, or off it |
| `Ctrl+K` | A link: the selection its text, the caret where the target goes |
| `Enter` in a list item | The next item: the same bullet, the number one on, a task unticked; on an empty item, the list's end |

## Mail

The Mail source reaches [lys-mail](/mail/) and lys-mail-client without opening the client first. While lys-mail is not running, or holds no account, it shows no rows and says nothing.

A message row shows its subject over its sender, date and account, and `Unread` at its end while it is unread; the pane lists the account too. lys-mail is asked once the query has stood still for a moment, so typing a word searches once; a query shorter than three letters asks nothing.

`Enter` opens the message in lys-mail-client, raised with the launcher's activation token. The preview pane shows the message as lys-mail makes it safe to show: its text, or its HTML sanitised by lys-mail-body and drawn by lys-docthumb, with remote pictures blocked. Previewing marks nothing read. Quick Look (`Shift+Space`, or `Space` in an empty field) shows the selected message as it shows one from a notification or the mail dropdown, with its actions and attachments, and the arrows step through the rows.

The actions panel (`Ctrl+K`) on a message offers **Open in Mail**, **Reply**, **Reply All**, **Forward**, **Archive**, **Move to Trash**, **Mark as Read** or **Mark as Unread**, **Flag** or **Remove Flag**, and **Attachments**, which lists the message's attachments with their sizes: `Enter` opens one in its default app, `Space` shows it in Quick Look. Archiving, moving, marking and flagging keep the panel open and show a toast whose **Undo** takes it back. A message deleted after it was listed says that it no longer exists instead of opening nothing; a mail client that cannot start says so in a toast.

**Compose Mail** asks whom to write to. **New Message** writes to no one yet; typing completes the recipient from the addresses lys-mail holds, those you write to most first, matched on the start of a name, an address, its domain or a word of them, once the field has stood still for a moment. `Enter` on a row, or on the typed text when no row is selected, opens the new message. Anywhere in the launcher a typed address, as `ada@example.org` or `Ada <ada@example.org>`, or a `mailto:` link offers **Write to** it.

lys-mail-client's **To**, **Cc** and **Bcc** fields complete the same way: the address being typed after the last comma lists the matching addresses under the field.

A file row, and a copied file in the clipboard history, offer **Send by Mail** in the actions panel: a new message in lys-mail-client with the file attached, and **Send File with Bitwarden** when the Bitwarden Send source is on. A copied set of files goes as one message with every file. Several files go in one message too: `Shift+Enter` marks a file row with a ballot (☑, or the session's `-ballot-selected-str`), across as many searches as it takes, and the footer offers it as **Mark** or **Unmark** on every row it marks. The actions panel (`Ctrl+K`) then offers **Send by Mail** with every marked file attached, in the order they were marked. The launcher opens each file and hands lys-mail-client the descriptor, never the path.

## Contacts

The Contacts source lists the people of an address book, read-only: the vCard files of a folder and the folders under it, as vdirsyncer keeps one, and a CardDAV address book, set under [`launcher.search.contacts`](/shell/config/launcher). The address book on the network is asked over HTTPS (plain HTTP only to a server on this machine) and read again at most every fifteen minutes, a failed reading too, which is logged once. With a user name, its password is the one the Secret Service keeps for that address book and user name (schema `dev.stubbe.lys.Contacts.CardDAV`, attributes `url` and `username`), set from the Launcher Modes page of Settings; a missing password and one the server refuses each say so in the log. A row shows the person's name over their first address, phone number or organisation, is found by any of them, and the pane lists them all.

While [lys-mail](/mail/) runs, the people it holds addresses of join the list once the query has stood still for a moment, after the cards it finds, unless a card already lists their address.

The actions panel (`Ctrl+K`) offers **Compose Mail**, a new message to the person in lys-mail-client, and **Show Mail From…**, the messages lys-mail holds from their addresses, newest first, each with a message's actions; then **Copy Address** and **Copy Phone**. A person with several addresses or numbers has one action for each, naming it. A card deleted from its file after it was listed says so instead of acting.

New-mail notifications name a sender the address book holds as the card names them.

## Calendar

The Calendar source reads the vdir calendars of [`modules.clock.calendars`](/shell/config/modules/clock), as the clock's dropdown does: the same recurrences, exceptions and time zones, compared as instants and shown in the local zone. It lists the events from today through the next week that have not ended, each with its time, title, calendar (the vdir's `displayname`, else the folder's name) and location, found from two typed letters by title, location, calendar or attendee. **Agenda** lists them all in a level of their own, and its pane shows them one after another.

An event's pane shows when it is, its calendar, location, call and attendees, and its description. Its actions:

- **Join on Google Meet** (or Microsoft Teams, Zoom, Jitsi Meet) opens the first call link found in the location, the event's URL or the description: `meet.google.com/…`, `teams.microsoft.com/l/meetup-join/…`, `teams.microsoft.com/meet/…`, `teams.live.com/meet/…`, `*.zoom.us/j/…` (`/my/`, `/w/`, and `zoomgov.com`) and `meet.jit.si/…`.
- **Copy Link** copies that link.
- **Open in Calendar App** opens the event's `.ics` file in the default app for calendars.
- **Email Attendees** opens a new message to the attendees reached by mail in lys-mail-client, when [lys-mail](/mail/) runs.

From 15 minutes before a call starts until 5 minutes after, it is suggested above what you use most while the field is empty. An event deleted from its calendar since it was listed says so instead of acting.
