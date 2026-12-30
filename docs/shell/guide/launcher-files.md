---
title: Files, mail and calendar
---

# Files, mail and calendar

Find your files, messages, people, events and notes in the [launcher](/shell/guide/launcher), and what you copied an hour ago.

## Find a file by name

Type part of the name. The files you used recently come first. A path from `/` or `~` lists that folder.

`Ctrl+K` on a file has **Reveal in Files**, **Open With…**, **Send by Mail**, **Copy SHA-256** and more.

By default your home folder is searched. Name folders to search those instead, and folder names to skip:

```yaml
launcher:
  search:
    file-roots: [~/Documents, ~/src]
    file-exclude: [archive]
```

### File index

The names are kept in an index that follows your folders, so a new file is found right away. It holds at most 50,000 entries, eight folders deep; if your home is larger, set `file-roots`. Hidden files and folders such as `node_modules` and `build` are left out. [How it works](/shell/guide/launcher-internals#file-index) has the details.

## Content search

Nothing is searched by its text until you name the folders, because that reads every file in them:

```yaml
launcher:
  search:
    content-roots: [~/Documents]
```

Each folder must be one of `file-roots` or inside one. In Settings it is **Folders Searched by Their Text** on the **Launcher Modes** page.

Then type three letters or more of a word in the file: text and Markdown, source code, PDFs, office documents and e-books are found, and the pane shows the lines that match. From four letters on a part of a word finds them too, and a mistyped word finds the one closest to it, which the pane then says.

Screenshots are found by the text in them without any setup: type `/shots invoice`. Text in Latin script is read, once for each screenshot. Leave `screenshot-text` out of [`launcher.search.providers`](/shell/guide/launcher-sources) to turn that off.

## Send files by mail

1. Find a file and press `Shift+Enter` to mark it. Go on to the next, also with another search.
2. Press `Ctrl+K` and pick **Send by Mail**.

A new message opens with the files attached, in the order you marked them. For one file, `Ctrl+K` alone is enough. A copied file in the clipboard history offers it too.

## Clipboard history

Type `Clipboard History`, or bind `lysctl launcher -show clipboard`. `Enter` pastes the entry into the window you came from: text, pictures and files alike.

<Shot name="launcher-clipboard" alt="The clipboard history with the selected text in the pane" />

| Key | Does |
| --- | --- |
| `Enter` | Copy it again and paste it |
| `Ctrl+Enter` (`Shift+Enter` in `-show clipboard`) | Copy it again without pasting |
| `Ctrl+K` | **Pin** and the other actions. Pinned entries come first and stay |
| `Ctrl+Backspace` | Forget it |

**Clear Unpinned** forgets everything that is not pinned.

The history is gone after a restart, except what you pinned. To keep all of it:

```yaml
clipboard:
  persist: true
  history-mib: 64    # how much to remember
```

What a password manager marks as secret is never remembered. In a script use `lysctl clipboard list`, `get` and `restore`.

::: details Details
- What you copied still pastes after the app you copied it from has closed, because the shell takes the clipboard over. A secret, and what the history did not keep, goes with its app.
- An app usually offers a copy in several types. The history keeps one: files before an image before text. Formatted text comes back as plain text.
- The paste is `Shift+Insert`, which toolkits and terminals both take, so the entry goes on the primary selection as well.
- Pinned entries are in `$XDG_DATA_HOME/lys-shell/clipboard-pinned/`, readable only by you, up to `clipboard.pinned-mib`. A pin over that is refused. With `persist`, the history is in `clipboard-history/` beside it; turning it off empties that folder.
- In `-show clipboard`, `kb-custom-1` forgets the entry, `kb-custom-2` every unpinned one, and `kb-custom-3` pins or unpins it.
:::

## Recent captures

Type `screenshot` or `recording` for the twenty newest, with thumbnails. `Ctrl+K` has **Open**, **Copy**, **Reveal in Files**, **Send by Mail** and **Move to Trash** (`Ctrl+Backspace`), which asks for a second `Enter`.

They come from the folders of the [screenshot](/shell/config/modules/screenshot) and [recorder](/shell/config/modules/recorder) modules, and only files named the way those name them.

## Wallpaper picker

`-show wallpaper`, or the **Choose Wallpaper** row, opens a grid of pictures to try on. [Change the wallpaper](/shell/guide/everyday#change-the-wallpaper) has the keys and the folders.

::: details Details
Type to filter. With `styling.theme-provider: wallpaper` the shell takes the colors of the selected picture while you look. Your choice is saved to the config. Thumbnails are the shared ones in `$XDG_CACHE_HOME/thumbnails/large`.
:::

## Drives, trash and projects

### Open or eject a drive

Type the name of a USB drive, phone or camera. `Enter` opens it in Files, mounting it first. `Ctrl+K` has **Mount** or **Unmount**, and **Eject**, after which you can pull it out.

If a drive is busy, the launcher names the programs that use it. A locked phone asks to be unlocked and to allow access. An encrypted drive is unlocked from Files.

### Empty the trash

Type `trash` for **Empty Trash**, which says how many items it holds, on every mounted drive too, and asks for a second `Enter`. **Open in Files** shows them first.

### Open a project

Type the name of a git repository in your `file-roots`. `Enter` opens a terminal in it. `Ctrl+K` has **Open in Editor**, which runs `$VISUAL` or else `$EDITOR` in the terminal, **Open in Files** and **Copy Path**.

## Notes

Type `note call the bank about the card` to save a note, or **New Note** to write one. Later, type any word in it to find it.

**Open Note Window** opens it in a [small window](/notes/window#a-quick-note-over-anything) of Notes that stays on top on every workspace and saves as you type. `Ctrl+K` also has **Open** in your Markdown app, **Copy Text**, **Copy Link**, [**Show on Wallpaper**](/shell/guide/everyday#change-the-wallpaper) and **Delete Note** (`Ctrl+Backspace`).

| Key in the note window | Does |
| --- | --- |
| `Ctrl+B` | Bold |
| `Ctrl+I` | Italic |
| `Ctrl+Shift+X` | Strikethrough |
| `Ctrl+E` | Code |
| `Ctrl+V` on a selection, with a link copied | Links it |
| `/` | Headings, lists, quotes, tables and code |
| `Esc` | Close the window |

[Notes](/notes/) are Markdown files in `$XDG_DATA_HOME/lys-shell/notes/`, so you can sync the folder or edit them elsewhere. An edit made elsewhere shows in the window at once.

::: details Details
- Each note has one window; opening it again brings that window to the front. It opens where the last one closed. A `rules` entry for the app ID `dev.stubbe.lys.Note` changes that, see the [lys-wm rules](/wm/config).
- The text is saved half a second after the last edit, and at once when the keyboard leaves the window, the window closes or the session ends. A save that fails says so under the text and is tried again. A note deleted meanwhile says so too, and an edit brings it back.
- When the same line was changed elsewhere meanwhile, both are kept: the window goes on with a note of its own.
- **Delete Note** puts it in the trash.
- Files are named by when the note was made, and titled by their first line.
:::

## Mail

[Mail](/mail/) must run and have an account.

| Type | Does |
| --- | --- |
| Three letters of a subject, sender or text | Finds messages, newest first |
| `Unread Mail` | The newest unread messages of every account |
| `Compose Mail` | Asks whom to write to, completing the people you write to |
| `ada@example.org` | **Write to** that address; so does a `mailto:` link |

`Enter` opens the message, and the pane shows it without marking it read. `Shift+Space` shows it large, with its attachments.

`Ctrl+K` has **Reply**, **Reply All**, **Forward**, **Archive**, **Move to Trash**, **Mark as Read** or **Mark as Unread**, **Flag** or **Remove Flag**, and **Attachments**. The launcher stays open after archiving, moving or marking, and [**Undo**](#todos) takes it back.

Remote pictures in a message are never loaded in the launcher.

## Contacts

Type a name, an address or a phone number. `Ctrl+K` has **Compose Mail**, **Show Mail From…**, **Open in Contacts**, **Copy Address**, **Copy Phone** and **Copy Link**.

Rest the pointer on a person, or press `Shift+Space`, for their card, with buttons to write to them and to open them in Contacts.

The people are those of Lys Contacts and those [Mail](/mail/) was with; a group of contacts is found by its name too. New-mail notifications name senders as your contacts do.

::: details Details
- `launcher.search.contacts` of an earlier version is gone. Lys Contacts takes its `folder` over as an address book when it first starts, and the files stay where they are.
- An address book on a CardDAV server comes with its account: add the server on the **Accounts** page of Settings.
:::

## Todos

Type `todo call the bank tomorrow 9:00` to add a todo. What it understood shows under the row, in the words of [Calendar's own field](/calendar/#todos): a day, a time, how it repeats, `!!!` to `!` for how urgent it is, and `#work` for a list or a tag. **Add Todo** asks for the words by themselves.

Words of an open todo, its place or its tags find it:

| Action | Does |
| --- | --- |
| **Check Off** | Marks it as done |
| **Show in Calendar** | Shows it in its list |
| **Copy Link** | Copies a `lys:` link to it |
| **Delete Todo** (`Ctrl+Backspace`) | Deletes it. One that was assigned to you elsewhere is deleted in Calendar |

What you add, check off or delete here can be taken back: **Undo** stays at the bottom of the screen for a few seconds, and for as long as the pointer is on it. Notes, reminders and mail have it too.

## Agents

Type `agent fix the failing test` and pick a project to begin a session of your [agents](/agents/) there. **Ask an Agent…** asks for the words by themselves.

Two letters of its title or its project find a session, those that wait for you first. `Enter` opens it. `Ctrl+K` has **Stop** for one that works; the words of prompts that waited there are copied, as they are not sent any more. Sessions are listed while the agents' service runs, which the launcher does not start only to look; both are offered once you have used Agents.

## Calendar

Type words of an event, a place or a person to find it in the coming week, or **Agenda** to see the whole week. A call about to start is suggested before you type.

The events are those of [Calendar](/calendar/), which the clock's dropdown shows too.

Type `event lunch with Ana friday 12:30` for a new one. The row shows what it understood and the calendar it goes to. `Enter` opens it in Calendar to look over and add, and **Add to Calendar** (`Ctrl+K`) adds it at once, with [**Undo**](#todos). **New Event** asks for the words by themselves.

On an event:

| Action | Does |
| --- | --- |
| **Join on Google Meet** (or Microsoft Teams, Zoom, Jitsi Meet) | Opens the call |
| **Show in Calendar** | Shows it on its day |
| **Copy Call Link** | Copies the call's link |
| **Copy Link** | Copies a `lys:` link to the event, for a note, a mail or a chat: opened on this machine, it shows the event |
| **Email Attendees** | Writes to them, when [Mail](/mail/) runs |

`lysctl calendar join` opens the call that is on or comes next, which makes a good key.

::: details Details
- A call is suggested from 15 minutes before it starts until 5 minutes after.
- Repeated events, exceptions and time zones are followed, and times are shown in yours.
- The link is the first one found in the location, the event's URL or the description: `meet.google.com/…`, `teams.microsoft.com/l/meetup-join/…`, `teams.microsoft.com/meet/…`, `teams.live.com/meet/…`, `*.zoom.us/j/…` (`/my/`, `/w/`, and `zoomgov.com`) and `meet.jit.si/…`.
:::
