---
title: The mail client
---

# The mail client

How `lys-mail-client` reads, files and writes mail.

<Shot name="mail" alt="The inbox beside a message with a picture, a table and a button" />

The window first opens on **All Inboxes**, every account's inbox in one list,
with the sidebar of folders hidden. **F9**, or the sidebar button at the left of
the toolbar, shows it, and hides it again. The window reopens as it was left:
the sidebar shown or hidden, the folder open, the accounts folded, conversations
or messages one by one, the filters and where each divider was dragged, kept in
`$XDG_STATE_HOME/lys-mail-client/window.json`. A file it cannot read, or none,
opens it as the first time, and the log says why.

The window lays its panes out by its width. Wide enough for the list and a
reading pane at a readable measure (and the sidebar, when it shows), the reading
pane stands beside the list; narrower, it goes under the list; narrower still,
where the sidebar and the list no longer fit side by side, the sidebar opens
over the list, and **Escape**, a click beside it, or choosing a folder with a
click or **Enter** closes it. The widths it switches at follow the panes' least readable widths
and the desktop scale, and a window just past one keeps its layout until it
is clearly wider, so retiling never makes it flicker between two. Each layout
keeps its own dividers.

The sidebar starts with **All Inboxes**, then each account, which shows its
inbox, with its other folders under it: drafts, sent, archive, junk and trash
first, the rest by name. Each shows its unread count, and an account that is not online says so (offline, syncing,
failed, or that it needs signing in); the counts follow lys-mail as they
change.

The message list shows the newest first and loads more as it is scrolled to
its end, a page at a time. It groups the messages of a conversation in one row,
under its newest message with the number of messages; **Ctrl+T**, or the button
over the list, shows them one by one instead. New mail in the folder shown
appears at the top as it arrives. Opening the client or a folder picks the
newest message and shows it in the reading pane.

A message picked shows in the reading pane, laid out there as wide as the pane.
lys-mail-body first makes the message safe to show: of its HTML only the markup that lays out
text, pictures and drawings (SVG) is kept (no scripts, frames, embedded
objects, event handlers or `javascript:` links; the buttons and fields of a
form show and do nothing), and every picture or style it would fetch
from the internet is taken out. The message shows at once, with room for the
pictures it would fetch where it says how large they are; the client has
lys-mail fetch them and shows them as they come. lys-mail fetches only pictures (PNG, JPEG, GIF, WebP
or BMP, told by their content), at most 64 of at most 2 MiB each and 16 MiB in
all, over HTTP or HTTPS, from addresses on the public internet, never the local
network or the machine itself, and sends no cookies. The pictures a message carries itself show without asking:
those its HTML names by `cid:` or by their location, whatever type they
declare, and those its sender set between two texts. A message of nothing but
attached pictures shows them. Every other part is listed under the message as a
file, and so is a picture its sender attached, shown or not. A picture appears
in its place shortly after the text around it. One that does not decode shows
as its alternative text, as do those past the 200 megapixels the pictures of one message may have together. An
animated GIF or PNG plays while it is in view, as many times as it says,
and shows its first frame alone where animations are reduced or once the moving
pictures of one message would hold more than 128 MiB. In a plain text
message web and mail addresses are links, each quote has a bar beside it, the
signature is dimmed, and diffs, tables and drawings in characters are set in
the monospace font; lines its sender's program broke (`format=flowed`) are
joined. A message forwarded within one shows below it, under its subject,
people and date, and a `winmail.dat` lists the files in it. An invitation shows
its events in cards above the message: what, when in this machine's time zone,
where, how often and by whom, and whether it is canceled; one that comes without
a text says what the event does too. Its calendar file stays listed, to be opened
in a calendar app. A line over the
message says when it is encrypted, signed (the signature is not checked), longer
than what is shown, or empty.

A message is drawn on the theme's paper. One that colours its text but has no
backgrounds of its own is too: a colour that would not read there is made
lighter or darker until it does, keeping its hue. A message with coloured
panels or background pictures is drawn on white, as it was written for, unless
it says it is written for dark themes and the theme is dark. Text that sets no
size of its own has the desktop's. **Original Colors** in the menu of a right
click on the message draws it on white in every color it is written in, and
back; it holds for that message until the window closes. Quick Look has it too.

The earlier messages quoted at the end of an answer start folded, behind three
dots under it; a click on them, or Tab and Enter, opens and closes the quote.
A quote of fewer than six lines, one with an answer below it and a forwarded
message show whole. **Fixed Width** in the same menu sets the plain text of a
message in the monospace font. Both are in Quick Look too.

A picture wider than the pane is fitted to it. A message laid out wider than
the pane, as some newsletters are, is drawn smaller to fit, down to 70% of its
size; what reaches past the pane even so is scrolled to sideways: with two
fingers, **Shift** and the wheel, or **Left** and **Right** once the message
has the keyboard.

A message shown is marked read. The buttons over the list, and their keys
below, act on the message picked, or on every message of the conversation
picked: archive, move to the trash or another folder, mark read or unread,
flag. Each says what it did in a toast with **Undo**, and Ctrl+Z undoes the
last; an archived or moved message goes back to the folder it came from.
Deleting for good, from the trash or with Shift+Delete, asks first and cannot
be undone. The search field finds mail in every account by sender, subject and
text, newest first; clearing it goes back to the folder.

Under the search field a row of icon toggles filters the list: unread or
read, flagged, with attachments, and today, the last 7 days or older; each
names itself in its tooltip, and Ctrl+Shift+F moves the keyboard to them. They
combine, one of each kind, and hold for every folder and for a search; while
any is on, the clear button beside them turns them all off. A message read
while the list is filtered to unread stays in it until the list loads again.

A right click on a message, or the Menu key or Shift+F10 on the list, picks it
and opens a menu of the same actions: open, reply, reply all, forward, mark
read or unread, flag, move, archive, move to the trash and delete for good,
each greyed out where it does not apply. A folder's or an account's menu checks
it for new mail, starts a new message, and shows or hides an account's folders.
The sender's and the recipients' addresses over a message copy an address or
start a message to it, and a recipient of a message being written copies its
address or removes it.

Its attachments are listed over it, each with its size: a click opens one in
its default app, and the eye beside it shows it in Quick Look; its menu also
copies it to the clipboard. An attachment
and the message shown are copied, while they are needed, into a folder of the
client's own under `$XDG_RUNTIME_DIR/lys-mail-client`, removed when the client
closes.

| Key | |
| --- | --- |
| Up, Down, Page Up, Page Down, Home, End | move through the list with the keyboard |
| Enter | show the message picked at once |
| Right, Left | open and fold the conversation picked |
| Space, Shift+Space | page the message shown down and up |
| Ctrl+T | conversations, or messages one by one |
| Ctrl+F | search every account's mail |
| Ctrl+Shift+F | move the keyboard to the filters |
| Ctrl+E | archive the message or conversation picked |
| Delete | move it to the trash; in the trash, delete it for good, once asked |
| Shift+Delete | delete it for good, once asked |
| Ctrl+U | mark it read, or unread when it is read |
| Ctrl+K | flag it, or unflag it when it is flagged |
| Ctrl+M | move it to another folder of its account |
| Ctrl+Z | undo the last action |
| F5 | check the accounts shown for new mail |
| F6 | move between the folders and the messages |
| F9 | show or hide the sidebar of folders |
| Escape | close the sidebar opened over the list |
| Ctrl+N | write a new message |
| Ctrl+R | reply to the sender of the message shown |
| Ctrl+Shift+R | reply to everyone the message shown went to |
| Ctrl+L | forward the message shown |
| Enter, on a draft | go on writing it |

## Writing mail

**New Message** over the list, **Reply**, **Reply All** and **Forward** over
the message shown, and their keys, open a window to write in: From, To, Cc,
Bcc, Subject, the attachments and the text. Recipients are addresses separated
by commas, each bare or with a name (`Grace Hopper <grace@navy.example>`).

From lists every identity of every account (below); the message is sent by the
account the identity belongs to. A new message starts from the first identity,
a reply or a forward from the identity the message was addressed to, To before
Cc, else the first of its account. Each identity's signature follows the text
after a `-- ` line, and choosing another identity swaps it.

A reply goes to the message's Reply-To, else its sender, and to the people it
went to when that sender was you; Reply All adds everyone in its To and Cc but
your own addresses. Its subject takes `Re: ` once, and its text quotes the
message under a line naming its sender and date. A forward takes `Fwd: `,
carries the message under its From, To, Cc, Date and Subject, and its
attachments. A reply keeps the headings, lists, quotes, links and bold, italic
and underlined text of a formatted message, and the pictures it carries, not
those it would fetch.

A forward carries a formatted message as its sender laid it out, tables, styles
and pictures with it, without its scripts and the pictures no reader would see
that are there to tell the sender it was read. The message shows below the text,
where it is not to be edited: the paperclip over it attaches it as a file
(`.eml`) instead, and the x takes it out, which **Undo** in the toast takes
back. A forward saved as a draft opens as it was.

**Attach**, or Ctrl+Shift+A, adds files through the desktop's
file chooser, and files dragged onto the window beside its text are added too,
each shown with its size and an x that takes it off. The attachments of one
message, the pictures in its text with them, come to at most what a message
carries beside its text (about 35 MiB); files past that are not added, and the
window says how much they may come to.

Pictures go in the text itself: the picture button of the toolbar puts the PNG,
JPEG, GIF or WebP pictures chosen at the cursor, and pictures dragged onto the
text go where they are dropped; any other file is attached. A picture stands
on a line of its own, scaled to the width of the text and at most sixteen times
the text's size high. A click selects it, Backspace after it selects it first, and Delete or
Backspace then takes it out, which Ctrl+Z undoes. With a picture selected the
toolbar's paperclip attaches it as a file instead, and an attached picture's
picture button puts it back in the text at the cursor. A picture taken out of
the text is not sent, unless it was attached before it went in, when it is
attached again. A message with pictures sends them as parts of its HTML
(`multipart/related`, each named by a Content-ID of its own), which mail
readers draw in the text and do not list among the attachments; its plain
text names each `[picture: name]`. A draft keeps its pictures in its text.

The toolbar over the text formats it: bold, italic and underlined text, a link,
a heading, a bulleted or numbered list and a quote, each button showing whether
the text at the cursor is set so. A link is typed in the row the link button,
or Ctrl+K, opens: a web or mail address, `https://` added to an address without
a scheme; one that is neither says so and links nothing, and **Remove link**
unlinks the text at the cursor. Enter in a list item starts the next, and Enter
or Backspace on an empty one ends the list; on an empty quoted line they end
the quote, to answer in the middle of it. Pasted HTML keeps that formatting,
Ctrl+Z undoes and Ctrl+Shift+Z or Ctrl+Y redoes. A message with formatting is
sent as HTML beside its plain text, links written out after their text and
list items with their markers; a message without is plain text alone.

**Send**, or Ctrl+Enter, sends the message; **Save Draft**, or Ctrl+S, saves it
to the account's drafts and keeps the window open, and each later save replaces
the draft saved before. A draft picked in the drafts folder with Enter opens to
go on writing it, with its attachments, and sending it removes it from the
drafts. Escape or Ctrl+W closes the window, and closing it with anything
unsaved asks before discarding it.

| Key, while writing | |
| --- | --- |
| Ctrl+Enter | send |
| Ctrl+S | save the draft |
| Ctrl+Shift+A | attach files |
| Ctrl+B, Ctrl+I, Ctrl+U | bold, italic, underline |
| Ctrl+K | link the text |
| Escape, Ctrl+W | close, asking first when anything is unsaved |

Every message is in the desktop's language: English, German, Spanish, French,
Italian, Dutch or European Portuguese.

The client is reached on the session bus as `dev.stubbe.lys.MailClient1`, at
`/dev/stubbe/lys/MailClient`, started by D-Bus activation when it is not
running:

| Method | |
| --- | --- |
| `Open(x id, s activation_token)` | shows the message: its folder in the sidebar, the message picked and shown, a draft opened to write on, the window raised with the token. A message that is no longer there answers `dev.stubbe.lys.Mail1.Error.NoSuchMessage`, and the window, raised with the token all the same, says in place of the message that it no longer exists |
| `Compose(as to, s body, a(ssh) files, s activation_token)` | opens a new message to the addresses, each one address bare or with its name, with the body as its text (empty: none) and the files attached, raised with the token. Each file is its name, its media type (empty: the client reads it from the bytes) and a descriptor the client reads it from once, as `Send` takes a draft's files: the client never opens a path it is handed. An address that is not one, or a file without a descriptor, answers `org.freedesktop.DBus.Error.InvalidArgs`; files past the largest message lys-mail sends, or that cannot be read, answer `org.freedesktop.DBus.Error.Failed` |
| `Reply(x id, s activation_token)`, `ReplyAll(x id, s activation_token)`, `Forward(x id, s activation_token)` | opens a reply to the message's sender, a reply to everyone on it, or a forward of it with its attachments, as the reading pane's buttons do, raised with the token. A message that is no longer there answers `dev.stubbe.lys.Mail1.Error.NoSuchMessage`, and the window says it no longer exists |

The shell's launcher reaches mail through these methods and lys-mail's: its
Mail source searches with `Search`, its `Unread Mail` row lists `NewestUnread`
of every account's inbox, its `Compose Mail` completes recipients with `Addresses`, its preview shows `Display`, and its actions answer
through `Reply`, `ReplyAll` and `Forward`, send files with `Compose`, and
archive, trash, mark and flag through lys-mail with an Undo (see the
[launcher guide](/shell/guide/launcher-files#mail)).

The shell opens messages through `Open`. Clicking a new-mail notification
opens its message, raised with the activation token the notification server
sends for the click, and the notification's **Mark as read** and **Archive**
actions go to lys-mail without opening the client. Clicking a message in the
mail dropdown opens it the same way. A message deleted before the click is
logged, and the dropdown says it no longer exists; a client that is not
installed is logged and, from the dropdown, said in a toast.

## Quick Look

The shell's Quick Look shows a message lys-mail holds without opening the
client: from a new-mail notification's **Quick Look** action, in the popup or
the notification centre, where Space on the notification does the same and
Up and Down step through the notifications as listed, and from the eye
beside a message in the mail dropdown. The arrows step through the dropdown's messages of that account, or
through the messages of one burst of new-mail notifications, newest first as
their notifications came. The message is what lys-mail's `Display` makes of
it, kept as a file under the shell's runtime directory and drawn by
lys-docthumb, as the reading pane draws it: no message HTML is read in the
shell's process. Remote pictures stay blocked behind **Show Pictures**, which
shows the message again through `DisplayWithRemote`. Its attachments are
listed with their sizes: picking one shows it in Quick Look in place of the
message, as a file that cannot be decoded shows its icon, name and size, and
Escape goes back to the message; the arrow beside it opens it in its default
app, and the download button saves it to a folder picked in the shell's file
chooser, saying so in a toast. A message deleted before Quick Look shows it
says that it no longer exists.

Above the message are **Reply**, **Reply All** and **Forward**, which open in
lys-mail-client through `MailClient1`, raised with the press's activation
token; **Archive** and **Move to Trash**, which step on to the next message
and say so in a toast whose **Undo** moves the message back; **Mark as
Read** or **Mark as Unread**; and **Open in Mail**. Over a file Quick Look
shows, from the launcher, the file browser or the screenshot thumbnail, it
offers **Send by Mail**, a new message with the file attached, handed to the
client as a descriptor. While lys-mail is not on the bus none of these is
offered. Showing a message leaves it unread unless `quick-look-marks-read` is
set in the mail module, since peeking is not reading it in the client.

A `.eml` file offers **Reply** and **Forward** beside **Send by Mail** when
lys-mail holds its message: Quick Look reads the file's `Message-ID` header
field and looks it up with `ByMessageID`, and the answer goes to the stored
message in lys-mail-client. A file whose message lys-mail does not hold, or
that names no Message-ID, is shown read-only as before.

lys-mail-client is the desktop's handler for `mailto:` links: its desktop
entry claims `x-scheme-handler/mailto`, and the NixOS and home-manager modules
make it the default handler unless another is set. `lys-mail-client
mailto:…` opens a new message from the link, without the main window when none
is open: its addresses, and its `to`, `cc`, `bcc`, `subject` and `body` fields;
any other field is left out. A link that does not read is refused with why.
