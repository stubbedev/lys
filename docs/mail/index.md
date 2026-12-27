# lys-mail

lys-mail is the lys desktop's mail service: one process on the session bus
that owns every mail account, its connections to the server, its sync and its
local store. The shell's mail module, new-mail notifications, Settings and the
mail client talk to it as `dev.stubbe.lys.Mail1`, through the client and
wire types of the `mail/mailapi` package. It is pure Go, links no mail library
in C and runs no other program but its own body parser.

lys-mail-client is the mail client, in the same package: a window of the
accounts and their folders, the messages of the folder picked, and the message
picked, and a window of its own for each message written. It keeps nothing of
its own; everything it shows comes from lys-mail, and everything it sends goes
through it.

## The mail client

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

### Writing mail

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
[launcher guide](/shell/guide/launcher#mail)).

The shell opens messages through `Open`. Clicking a new-mail notification
opens its message, raised with the activation token the notification server
sends for the click, and the notification's **Mark as read** and **Archive**
actions go to lys-mail without opening the client. Clicking a message in the
mail dropdown opens it the same way. A message deleted before the click is
logged, and the dropdown says it no longer exists; a client that is not
installed is logged and, from the dropdown, said in a toast.

### Quick Look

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

## Accounts

Accounts live in `$XDG_CONFIG_HOME/lys-mail/accounts.yaml`
(`~/.config/lys-mail/accounts.yaml`). A missing file is no accounts, and so is
`accounts: []`; a file without an `accounts` list, an empty one included, is
not, since that is what a reader sees while an editor rewrites the file in
place. A file lys-mail cannot read as it starts stops it with the line and the
key at fault.

lys-mail follows the file while it runs and applies each change in place,
account by account. A new account starts syncing; a removed one stops and its
mail goes from the store; a changed one reconnects, and drops its stored mail
first when its IMAP host or username changed, since that is another mailbox.
Every other account keeps its connections and its IDLE. A file that cannot be
read while lys-mail runs is logged with the line and the key at fault, and the
running accounts are kept as they are until the file is fixed.

```yaml
accounts:
  - id: work                      # lower-case letters, digits, dashes
    name: Work                    # shown in the shell; default the id
    identity:
      name: Ada Lovelace
      address: ada@example.org
      signature: |                # put under each message from it
        Ada Lovelace
        Analytical Engines
    imap:
      host: imap.example.org
      port: 993                   # default 993 with tls, 143 with starttls
      security: tls               # tls (default) or starttls
      username: ada@example.org   # default the identity's address
    smtp:
      host: smtp.example.org
      security: starttls          # default port 465 with tls, 587 with starttls
    aliases:                      # other addresses the account sends as
      - name: Ada (Lists)
        address: lists@example.org
        signature: The list
    watch: [Lists]                # folders kept open with IDLE besides INBOX
    hide: [Calendar, Contacts]    # folders left out of the client and the shell
    archive: Archive              # default the server's \Archive folder
    trash: Trash                  # default the server's \Trash folder
    sent: Sent                    # default the server's \Sent folder
    drafts: Drafts                # default the server's \Drafts folder
    initial-fetch: 500            # newest envelopes per folder on first sync
    poll: 15m                     # how often the other folders are synced
```

`hide` leaves folders out of the client's sidebar and the shell's counts and
notifications. A hidden folder is not synced at all unless it is also in
`watch`; then it is synced and kept open with IDLE as any watched folder, and
still not shown. `INBOX` cannot be hidden.

Every connection is TLS: implicit (`tls`) or upgraded (`starttls`). There is
no plain-text mode. `initial-fetch` is 1 to 50000; `poll` at least `1m`. The
identity and each of at most 50 aliases is an address, a name and a signature
of at most 4 KiB of text; no two of an account's addresses are the same.

### Passwords

Passwords are never in the file or in a log. lys-mail reads each one from the
Secret Service (lys-secrets, or any other provider) as the item with these
attributes:

| Attribute | Value |
| --- | --- |
| `xdg:schema` | `dev.stubbe.lys.Mail.Password` |
| `account` | the account's `id` |
| `protocol` | `imap` or `smtp` |

Settings stores them when an account is added or its password changed, under
Mail: the account goes into the accounts file and its password, for `imap` and
`smtp` alike, into the Secret Service. Settings refuses an accounts file that is
a link, as home-manager's `services.lys-mail.accounts` makes it. Settings only
writes the file, which lys-mail follows, and calls `Sync` on an account whose
password alone changed.

A missing password or one the server refuses stops that account's sync, names
the account, and waits for `Sync` (below) instead of retrying.

### Signing in with Google or Microsoft 365

An account with `oauth: google` or `oauth: microsoft` signs in through its
provider instead of a password, over SASL `OAUTHBEARER` (Google) or `XOAUTH2`
(Microsoft 365). Its `imap` and `smtp` default to the provider's servers, so
an address is all it needs:

```yaml
oauth-clients:
  google:
    client-id: 1234-abcd.apps.googleusercontent.com
    client-secret: GOCSPX-…       # Google's desktop clients have one; Microsoft's have none
  microsoft:
    client-id: 00000000-0000-0000-0000-000000000000
accounts:
  - id: gmail
    identity: {address: ada@gmail.com}
    oauth: google
  - id: office
    identity: {address: ada@example.com}
    oauth: microsoft
```

lys has no OAuth client of its own registered with either provider, and ships
none. Each provider an account signs in with needs `oauth-clients.<provider>`
with the `client-id` of a client you, or whoever packages lys for you,
registered: a Google Cloud OAuth client of type *Desktop app* with the Gmail
API's `https://mail.google.com/` scope, or a Microsoft Entra app registration
for *Mobile and desktop applications* with the redirect URI
`http://localhost`, the delegated permissions `IMAP.AccessAsUser.All`,
`SMTP.Send` and `offline_access`, and public client flows allowed. An account
whose provider has no client id stops lys-mail from reading the file, with an
error naming the missing `oauth-clients.<provider>.client-id`. The providers'
endpoints, scopes, mechanisms and servers are a table in `mail/oauth`.

Signing in is the authorization-code flow with PKCE (S256) and a loopback
redirect. Settings' **Sign In** button, on the account's row, calls `SignIn`
(below): lys-mail listens on a free port of `127.0.0.1` and answers with the
provider's authorization page, which Settings opens in the default browser.
When the browser comes back to the loopback address with the code and the
sign-in's own `state`, lys-mail exchanges the code and its verifier for an
access token and a refresh token; a redirect with any other `state` is refused
and the sign-in keeps waiting, for at most ten minutes. The tokens are kept in
the Secret Service as one item:

| Attribute | Value |
| --- | --- |
| `xdg:schema` | `dev.stubbe.lys.Mail.OAuth` |
| `account` | the account's `id` |
| `provider` | `google` or `microsoft` |

Each login uses the access token, refreshed first when it expires within five
minutes; a token the server refuses is refreshed once more. When the provider
refuses the refresh token (revoked, expired, or the password changed), the
item is deleted and the account's state becomes `sign-in`: it stays offline,
asks the provider nothing more, and waits for a new sign-in.

## Sync

On connecting, lys-mail lists the account's folders and syncs those that can
hold messages: a folder the server marks `\Noselect` or `\NonExistent` is left
out, and so, on a server that greets as Microsoft Exchange, are Exchange's
folders of other items, `Calendar`, `Contacts`, `Conversation History`,
`Journal`, `Notes`, `Outbox`, `Sync Issues` and `Tasks` with every folder
under them. On any other server a folder of those names is mail like any
other. A folder in `watch` is synced whatever its name. lys-mail fetches, for
each, the newest `initial-fetch` envelopes first, then every unread message
older than them (up to 5000), so a folder's unread count is the server's. Each message's
envelope, flags, `References` and the first 48 KiB of its text are fetched in
one round trip; the text is read by the body parser for the search index and
a snippet: what the sender wrote, without the characters nobody sees, what they
quote, rules, addresses in brackets and their signature.

`INBOX` and the `watch` folders each keep a connection in IDLE, so new mail,
flag changes and expunges arrive as they happen. The other folders are synced
every `poll` and on `Sync`, which also list the folders again: one made, renamed
or deleted elsewhere shows then. A new folder that `watch` names is synced so
until the next connection, which keeps it in IDLE. A reconnect syncs incrementally: new UIDs since the
last sync, flags changed since then (with CONDSTORE's `CHANGEDSINCE` when the
server offers it, else the flags of every stored message), and the messages
the server expunged. On a CONDSTORE server a folder whose `HIGHESTMODSEQ` has
not moved since the last sync has no flags fetched at all. A QRESYNC server
sends the changed flags and the expunged UIDs with the `SELECT`. On any other,
expunges are found by a `UID SEARCH` over the stored UID range, sent when the
folder's `UIDNEXT` or message count is not what it was after the last
incremental sync since lys-mail started. A folder whose UIDVALIDITY changed is
emptied and fetched again.

A dropped connection is retried after 2 s, doubling up to 5 minutes, for 20
attempts; then the account stays offline until `Sync`. Every error names the
account, the folder and the operation (`account work: folder "INBOX": fetch
the flags: …`).

## Sending

A message is written by lys-mail, never by the client: the client hands it
the identity, the recipients, the subject, the text, the files to attach as
descriptors, and which attachments of stored messages to carry, and lys-mail
builds the MIME message (`mail/compose`): UTF-8 text in lines of up to 78
characters that a reader joins again (`format=flowed`, RFC 3676),
quoted-printable when it is not plain ASCII or has a line past 998 bytes, the
HTML a draft has as the
`multipart/alternative` after it, header fields encoded and
folded, attachments in base64 named by their file names, an attached message
as it is where it needs no encoding and else as a file, a new `Message-ID`
at the sender's domain and the date in UTC. A reply carries `In-Reply-To` and
`References`, read from the header of the message replied to. A message is at
most 64 MiB, what lys-mail itself reads back, its attachments at most what
that leaves beside the longest text and HTML it reads (`compose.MaxAttached`),
and to at most 100 addresses.
Bcc is in the draft saved, never in the message sent.

It is sent over SMTP to the account's `smtp` server, TLS as above, logging in
with the account's `smtp` password over `PLAIN` (or `LOGIN` where the server
offers only that) or with its OAuth token as IMAP does, the token refreshed once
when the server refuses it. A server that names a size smaller than the
message is not sent it. Then lys-mail saves a copy, read, to the account's
sent folder (Gmail keeps its own copy of what it sends, so a Gmail account is
not given one), marks every copy of the message replied to `\Answered`, and
deletes the draft it was written from for good. A draft is saved to the
drafts folder flagged `\Draft` and `\Seen`, replacing the one it was saved
from; a server without UIDPLUS cannot name the draft saved, nor delete the one
replaced.

## Store

The store is one sqlite file, `$XDG_DATA_HOME/lys-mail/mail.db`, holding
accounts, folders, messages (envelope, flags, snippet), threads joined by
`References` and `In-Reply-To`, and an FTS5 index over each message's sender,
subject and text. A folder's unread count is kept by triggers, so reading it
costs no count. Every query is served by a named index, which a test asserts
with `EXPLAIN QUERY PLAN` over 120 000 messages; lists page by `(date, id)`
keyset, never by offset. Message ids are never reused.

Whole messages are kept in a cache beside it, `$XDG_CACHE_HOME/lys-mail/messages`,
one file per message under its account, folder, UIDVALIDITY and UID, written to
a temporary file and renamed into place. Its name carries its size, so a file a
power loss cut short is dropped and the message fetched again. The cache holds at most 256 MiB and drops the
least recently used message past that. A message expunged or moved away leaves
it, a folder whose UIDVALIDITY changes or that the server no longer has is
emptied, and an account removed or moved to another server is dropped. A
message read once is read from the cache after, offline too. After each sync of
the inbox the newest 20 unread messages not yet cached are fetched into it, at
most 16 MiB of them, so the first open of new mail is local as well.

## Message bodies

MIME bodies are untrusted, so lys-mail does not parse them. `lys-mail-body`,
installed beside `lys-mail` (or in `libexec/lys-mail`), parses them in a
process of its own: an empty environment, its own process group killed with
its parent, at most 512 MiB of memory past what it maps at start, and 30
seconds a request. It reads requests on stdin and writes an answer to each,
every one a JSON header behind its length as four big-endian bytes, then the
bytes of the messages, pictures, excerpts or attachment, whose sizes the header
gives; a frame cut short or with a size below zero is malformed, one past the
limits is refused before it is read. A
failure is its exit status and stderr, so a worker that fails is gone. One
worker is kept warm between calls and is replaced after 64 requests, and a
call that finds it busy starts another. An answer is a message's
plain text, HTML (undecoded markup) and attachments; a batch of excerpts for
snippets and the index; one attachment's bytes; or the message to show, which
it builds afresh: the header's From, To, Cc, Date and Subject, and either the
text or the HTML sanitised, with the pictures the message carries and the
remote ones named by their place in the list of them, as the mail client
describes. lys-mail reads
envelopes and the few header fields it needs itself.

## D-Bus API

`dev.stubbe.lys.Mail1` at `/dev/stubbe/lys/Mail`, interface
`dev.stubbe.lys.Mail1`. A message is named by its id (`x`), a summary is
`(id, thread, date, account, folder, from name, from address, subject, snippet, flags, attachments)` with
the date in Unix seconds, the flags among `seen`, `answered`, `flagged`,
`draft`, `deleted`, and attachments true when the message carries a file.

| Method | Returns | |
| --- | --- | --- |
| `Accounts()` | `a(sssss)` | id, name, address, state (`offline`, `syncing`, `online`, `failed`, `sign-in`), last error |
| `Folders(s account)` | `a(sssu)` | name, role (`inbox`, `archive`, `trash`, `sent`, `drafts`, `junk` or empty), the server's hierarchy delimiter (empty for none), unread; hidden folders are left out |
| `NewestUnread(s account, s folder, u limit)` | `a(xxxssssssasb)` | the newest unread summaries, at most 500 |
| `Envelope(x id)` | `(xssxssxs(ss)a(ss)a(ss)a(ss)xas)` | id, account, folder, thread, Message-ID, In-Reply-To, date, subject, from, to, cc, reply-to, size, flags |
| `Body(x id)` | `(ssa(sssxs))` | text, HTML, attachments (part, type, name, size, Content-ID), fetched and parsed on demand |
| `Page(s account, s folder, (xx) after, u limit)` | `a(xxxssssssasb)` | a page of the folder, newest first, at most 500, after the cursor `(date, id)` of the last summary of the page before; `(0, 0)` starts at the newest |
| `Inboxes((xx) after, u limit)` | `a(xxxssssssasb)` | a page of every account's inbox together, as `Page` |
| `Thread(x thread, u limit)` | `a(xxxssssssasb)` | a conversation's messages, oldest first, in whatever folder |
| `Display(x id)` | `(has a(sssxs))` | the message made safe to show, as a sealed memfd, the remote pictures it blocks, and its attachments |
| `DisplayWithRemote(x id)` | `(has a(sssxs))` | as `Display`, with the remote pictures fetched and shown; those it could not fetch it still lists as blocked |
| `RemotePictures(x id, as addresses)` | `h` | the pictures at the addresses, the blocked ones of message `id` as `Display` lists them, fetched, by themselves in a sealed memfd, for a message that is shown already; those it could not fetch are left out, and an address that is no web address or more than 64 of them are `org.freedesktop.DBus.Error.InvalidArgs` |
| `Source(x id)` | `h` | the message as the server has it, unparsed, as a sealed memfd, for a reader to show as text when it cannot be shown |
| `Attachment(x id, s part)` | `h` | an attachment's bytes, as a sealed memfd, by its part as `Display` and `Body` list it |
| `Flag(ax ids, b flagged)` | | sets or clears `\Flagged` on the server, then in the store |
| `Move(ax ids, s folder)` | `a(xs)` | moves each message to the folder of that name in its own account, and names each where it landed and the folder it came from, for an undo; a message the server cannot name after the move (no UIDPLUS) is left out |
| `MoveTo(ax ids, s role)` | `a(xs)` | as `Move`, to each account's folder of the role (`inbox`, `archive`, `trash`, `sent`, `drafts`, `junk`) |
| `Search(s terms, x before, u limit)` | `a(xxxssssssasb)` | the messages of every account whose sender, subject or text hold every term, newest first, at most 500, with ids below `before` (0 for the newest) |
| `From(s address, (xx) after, u limit)` | `a(xxxssssssasb)` | the messages of every account the address sent, ignoring the case of its ASCII letters, newest first, at most 500, after the cursor as `Page`; an address only named in a message's recipients, subject or text finds nothing, and no address is `org.freedesktop.DBus.Error.InvalidArgs` |
| `Addresses(s terms, u limit)` | `a(ss)` | the addresses the store holds, as (name, address), at most 50: those whose address, domain, name or a word of them begins with the terms, ignoring case; those the user wrote to most (recipients of messages in Sent) first, then those who wrote most. Empty terms list the most written to. Drafts and junk count for nothing, and a message held in two folders counts once |
| `ByMessageID(s message_id)` | `x` | the id of the message of that Message-ID, with or without its angle brackets, the first stored where several folders hold it; `dev.stubbe.lys.Mail1.Error.NoSuchMessage` when none does, `org.freedesktop.DBus.Error.InvalidArgs` for no Message-ID |
| `MarkRead(ax ids, b read)` | | sets or clears `\Seen` on the server, then in the store |
| `Archive(ax ids)` | | moves to the archive folder |
| `Delete(ax ids)` | | moves to the trash; in the trash, or with none, expunges |
| `Sync(s account)` | | syncs every folder now, and reconnects an account that gave up |
| `SignIn(s account)` | `s` | starts signing in an `oauth` account and answers with the provider's page to open; the account reconnects once it is signed in |
| `Identities()` | `a(ssss)` | every identity of every account: account, name, address, signature |
| `Send(draft)` | `as` | sends a message, then saves it to Sent, marks the message replied to answered and deletes the draft it replaces; answers what of those after sending failed, and fails only when nothing was sent |
| `SaveDraft(draft)` | `xa(xss)as` | saves a draft, deletes the one it replaces, and answers its id (0 when the server cannot name it), what it carries as parts `(id, part, content id)` in the order the draft named them, parts before files, and what failed after saving |
| `Draft(x id)` | `(draft)a(sssxs)` | a draft saved before, to go on writing: the draft, replacing itself, with its attachments as parts, each with the Content-ID its HTML may show it by, and the attachments (part, type, name, size, Content-ID) |

A draft is `(s account, s from, a(ss) to, a(ss) cc, a(ss) bcc, s subject, s
text, s html, x reply, x replaces, a(xss) parts, a((ssh)s) files)`: the account
and the address of one of its identities to send from, the recipients as
(name, address), the plain text and the HTML sent as its alternative (empty
for none), the message replied to and the draft replaced (0 for none; only a
draft can be replaced), the attachments of stored messages to carry as
(message, part, content id), and the files to carry as ((name, type,
descriptor), content id), read to their end and closed by lys-mail. A part or
file with a content id is a picture the HTML shows by that `cid:` URL, sent in
a `multipart/related` with the HTML; it must be a PNG, JPEG, GIF or WebP, of a
content id of its own, in a draft with HTML. One without is attached.

| Signal | Arguments |
| --- | --- |
| `CountsChanged` | `account s, folder s, unread u` |
| `NewMail` | `account s, folder s, messages a(xxxssssssasb)`: unread messages that arrived after the first sync |
| `AccountChanged` | `account s, state s, error s` |
| `AccountsChanged` | `accounts a(sssss)`: every account, as `Accounts()` lists them, after the accounts file changed them |

Errors: `dev.stubbe.lys.Mail1.Error.NoSuchAccount`, `.NoSuchMessage`,
`.Offline`, `.NoFolder` for an account without the folder named (`Page`,
`NewestUnread`) or of the role asked for (archive, sent, drafts),
`.NotSynced` for a folder of an account that has not listed its folders yet,
before its first sync, `.TooLarge` for a draft whose attachments and pictures
come to more than a message carries, and `org.freedesktop.DBus.Error.InvalidArgs` for a bad limit,
cursor, part, `SignIn` on an account with a password, or a draft
that cannot be sent as it is (an identity not the account's, an address, no
recipient, a replaced message that is no draft, a picture the HTML cannot show). A sign-in that fails after
`SignIn` answered is announced as `AccountChanged` with its error.

## Running it

The package installs `lys-mail.service`, a systemd user unit started with the
graphical session, and the D-Bus activation file that starts it on first use;
and lys-mail-client, its desktop entry, its own activation file and
`lys-mail-client.service`, the user unit that activation starts it in, so its
log is in the journal under its own name (`journalctl --user -t
lys-mail-client`), with lys-docthumb beside it (or in `libexec/lys-mail-client`). On NixOS,
`services.lys-mail.enable = true;`, which also makes the client the default
`mailto:` handler; with home-manager the same option, plus
`services.lys-mail.accounts` and `services.lys-mail.oauthClients` to write the
accounts file.

```
lys-mail [-config FILE] [-store FILE] [-cache DIR] [-body-parser PATH]
lys-mail-client [--service] [MAILTO]
```

`lys-mail-client --service` is how D-Bus activation starts the client: it
serves `dev.stubbe.lys.MailClient1` and opens its window once asked to show a
message. A second `lys-mail-client` raises the one running.

`lysctl mail` reads, files and sends mail from a terminal or a script, over the
same two services: `lysctl mail list --unread`, `lysctl mail show 4711`,
`lysctl mail send-reply 4711 --text "Thanks."`, `lysctl mail watch`. A draft
that `lysctl mail save-draft` keeps opens in the client, to go on with, on
`lysctl mail open`. `lysctl mail --help` lists every command.
