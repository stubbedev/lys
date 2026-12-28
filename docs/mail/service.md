# How it works

How Mail syncs, sends, stores and shows mail, and what its two programs serve on
D-Bus. To use it, start with [Read and write mail](/mail/client).

## Programs and units

`lys-mail` is a service on the session bus that owns the accounts, their
connections, the sync and the local store. The client `lys-mail-client`, the
shell and Settings all talk to it as `dev.stubbe.lys.Mail1`, through the
`mail/mailapi` package. It is pure Go, links no mail library in C and runs no
other program but its own body parser.

The package installs:

| File | What it does |
| --- | --- |
| `lys-mail.service` | Systemd user unit of the service, started with the graphical session |
| `dev.stubbe.lys.Mail1.service` | D-Bus activation file that starts it on first use |
| `lys-mail-client.service` | User unit D-Bus activation starts the client in, so its log is in the journal under its own name |
| `dev.stubbe.lys.MailClient1.service` | The client's activation file |
| `dev.stubbe.lys.mail.desktop` | The client's desktop entry, which claims `x-scheme-handler/mailto` |
| `lys-mail-body` | The body parser, beside `lys-mail` or in `libexec/lys-mail` |
| `lys-docthumb` | Reads the documents attached to messages for the preview, beside `lys-mail-client` or in `libexec/lys-mail-client` |

## The accounts file

`lys-mail` follows `accounts.yaml` while it runs and applies each change in
place, account by account. A new account starts syncing; a removed one stops and
its mail goes from the store; a changed one reconnects, and drops its stored mail
first when its IMAP host or username changed, since that is another mailbox.
Every other account keeps its connections and its IDLE.

A file without an `accounts` list, an empty one included, is a mistake and not
"no accounts", since that is what a reader sees while an editor rewrites the file
in place.

Settings writes only this file and the passwords, and calls `Sync` on an account
whose password alone changed. An account whose password is missing or refused
waits for `Sync` instead of retrying.

## Signing in

An account with `oauth` logs in over SASL `OAUTHBEARER` (Google) or `XOAUTH2`
(Microsoft 365). The providers' endpoints, scopes, mechanisms and servers are a
table in `mail/oauth`. An account whose provider has no client id stops the file
from being read, with an error naming the missing
`oauth-clients.<provider>.client-id`.

Signing in is the authorization-code flow with PKCE (S256) and a loopback
redirect. `SignIn` listens on a free port of `127.0.0.1` and answers with the
provider's authorization page, which Settings opens in the default browser. When
the browser comes back to the loopback address with the code and the sign-in's
own `state`, `lys-mail` exchanges the code and its verifier for an access token
and a refresh token. A redirect with any other `state` is refused and the sign-in
keeps waiting, for at most ten minutes. The tokens are kept in the Secret Service
as one item:

| Attribute | Value |
| --- | --- |
| `xdg:schema` | `dev.stubbe.lys.Mail.OAuth` |
| `account` | the account's `id` |
| `provider` | `google` or `microsoft` |

Each login uses the access token, refreshed first when it expires within five
minutes; a token the server refuses is refreshed once more. When the provider
refuses the refresh token (revoked, expired, or the password changed), the item
is deleted and the account's state becomes `sign-in`: it stays offline, asks the
provider nothing more, and waits for a new sign-in.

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
remote ones named by their place in the list of them, as
[below](#how-a-message-is-shown). lys-mail reads
envelopes and the few header fields it needs itself.

## How a message is shown

`lys-mail-body` first makes the message safe to show. Of its HTML only the markup
that lays out text, pictures and drawings (SVG) is kept: no scripts, frames,
embedded objects, event handlers or `javascript:` links; the buttons and fields
of a form show and do nothing. Every picture or style it would fetch from the
internet is taken out.

**Pictures from the internet.** In the client the message shows at once, with
room for the pictures it would fetch where it says how large they are; the client
has `lys-mail` fetch them and shows them as they come. `lys-mail` fetches only
pictures (PNG, JPEG, GIF, WebP or BMP, told by their content), at most 64 of at
most 2 MiB each and 16 MiB in all, over HTTP or HTTPS, from addresses on the
public internet, never the local network or the machine itself, and sends no
cookies.

**Pictures in the message** show without asking: those its HTML names by `cid:`
or by their location, whatever type they declare, and those its sender set
between two texts. A message of nothing but attached pictures shows them. Every
other part is listed as a file, and so is a picture its sender attached, shown or
not. A picture appears in its place shortly after the text around it. One that
does not decode shows as its alternative text, as do those past the 200
megapixels the pictures of one message may have together. An animated GIF or PNG
plays while it is in view, as many times as it says, and shows its first frame
alone where animations are reduced or once the moving pictures of one message
would hold more than 128 MiB.

**Plain text.** Web and mail addresses are links, each quote has a bar beside it,
the signature is dimmed, and diffs, tables and drawings in characters are set in
the monospace font. Lines its sender's program broke (`format=flowed`) are
joined.

**Parts of other kinds.** A message forwarded within one shows below it, under
its subject, people and date, and a `winmail.dat` lists the files in it. An
invitation shows its events in cards above the message: what, when in this
machine's time zone, where, how often and by whom, and whether it is canceled;
one that comes without a text says what the event does too. Its calendar file
stays listed, to be opened in a calendar app. A line over the message says when it
is encrypted, signed (the signature is not checked), longer than what is shown, or
empty.

**Colours.** A message is drawn on the theme's paper. One that colours its text
but has no backgrounds of its own is too: a colour that would not read there is
made lighter or darker until it does, keeping its hue. A message with coloured
panels or background pictures is drawn on white, as it was written for, unless it
says it is written for dark themes and the theme is dark. Text that sets no size
of its own has the desktop's. **Original Colors** holds for that message until the
window closes.

**Quotes.** A quote of fewer than six lines, one with an answer below it and a
forwarded message show whole; other quotes at the end of an answer are folded.

A picture wider than the pane is fitted to it.

## The client

The window lays its panes out by its width. Wide enough for the list and a
reading pane at a readable measure (and the sidebar, when it shows), the reading
pane stands beside the list; narrower, it goes under the list; narrower still,
where the sidebar and the list no longer fit side by side, the sidebar opens over
the list, and Escape, a click beside it, or choosing a folder closes it. The
widths it switches at follow the panes' least readable widths and the desktop
scale, and a window just past one keeps its layout until it is clearly wider, so
retiling never makes it flicker between two. Each layout keeps its own dividers.

What the window reopens with is in
`$XDG_STATE_HOME/lys-mail-client/window.json`: the sidebar shown or hidden, the
folder open, the accounts folded, conversations or messages one by one, the
filters and where each divider was dragged. A file it cannot read, or none, opens
it as the first time, and the log says why.

The sidebar lists drafts, sent, archive, junk and trash first, the rest by name.
An account that is not online says so (offline, syncing, failed, or that it needs
signing in). The message list loads a page at a time as it is scrolled.

An attachment opened and the message shown are copied, while they are needed, into
a folder of the client's own under `$XDG_RUNTIME_DIR/lys-mail-client`, removed
when the client closes.

A picture in a message being written stands on a line of its own, scaled to the
width of the text and at most sixteen times the text's size high. It is sent as a
part of the HTML (`multipart/related`, each named by a Content-ID of its own),
which mail readers draw in the text and do not list among the attachments; the
plain text names each `[picture: name]`. Links are written out after their text in
the plain text version and list items with their markers. A link's address without
a scheme gets `https://`.

A `mailto:` link opens a new message with its addresses and its `to`, `cc`,
`bcc`, `subject` and `body` fields; any other field is left out. A link that does
not read is refused with why.

The client is in the desktop's language: English, German, Spanish, French,
Italian, Dutch or European Portuguese.

## Quick Look

The shell shows a message without the client. The message is what `lys-mail`'s
`Display` makes of it, kept as a file under the shell's runtime directory and laid
out in the shell's process by `mail/bodyview`, as the reading pane is. It shows at
once without its pictures from the internet, then again with them through
`DisplayWithRemote`.

The arrows step through the dropdown's messages of that account, or through the
messages of one burst of new-mail notifications, newest first as their
notifications came; in the notification centre Up and Down step through the
notifications as listed. An attachment picked shows in place of the message, one
that cannot be decoded as its icon, name and size, and Escape goes back to the
message. A message deleted before Quick Look shows it says that it no longer
exists.

Its buttons **Reply**, **Reply All** and **Forward** open in the client through
`MailClient1`, raised with the press's activation token. **Archive** and **Move
to Trash** step on to the next message and say so in a toast whose **Undo** moves
the message back. **Send by Mail** hands the file to the client as a descriptor.
While `lys-mail` is not on the bus none of these is offered.

A `.eml` file offers **Reply** and **Forward** beside **Send by Mail** when
`lys-mail` holds its message: Quick Look reads the file's `Message-ID` header
field and looks it up with `ByMessageID`, and the answer goes to the stored
message in the client. A file whose message `lys-mail` does not hold, or that
names no Message-ID, is shown read-only. The file itself is made safe to show as
`lys-mail` makes its messages, within its size limits and a five-second deadline.

## D-Bus API

The service and the client each have an interface on the session bus.

### The service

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

### The client

`dev.stubbe.lys.MailClient1` at `/dev/stubbe/lys/MailClient`, started by D-Bus
activation when it is not running. `lys-mail-client --service` is how activation
starts it: it serves the interface and opens its window once asked to show a
message.

| Method | |
| --- | --- |
| `Open(x id, s activation_token)` | shows the message: its folder in the sidebar, the message picked and shown, a draft opened to write on, the window raised with the token. A message that is no longer there answers `dev.stubbe.lys.Mail1.Error.NoSuchMessage`, and the window, raised with the token all the same, says in place of the message that it no longer exists |
| `Compose(as to, s body, a(ssh) files, s activation_token)` | opens a new message to the addresses, each one address bare or with its name, with the body as its text (empty: none) and the files attached, raised with the token. Each file is its name, its media type (empty: the client reads it from the bytes) and a descriptor the client reads it from once, as `Send` takes a draft's files: the client never opens a path it is handed. An address that is not one, or a file without a descriptor, answers `org.freedesktop.DBus.Error.InvalidArgs`; files past the largest message `lys-mail` sends, or that cannot be read, answer `org.freedesktop.DBus.Error.Failed` |
| `Reply(x id, s activation_token)`, `ReplyAll(x id, s activation_token)`, `Forward(x id, s activation_token)` | opens a reply to the message's sender, a reply to everyone on it, or a forward of it with its attachments, as the reading pane's buttons do, raised with the token. A message that is no longer there answers `dev.stubbe.lys.Mail1.Error.NoSuchMessage`, and the window says it no longer exists |

### Who calls them

The launcher's Mail source searches with `Search`, its `Unread Mail` row lists
`NewestUnread` of every account's inbox, its `Compose Mail` completes recipients
with `Addresses` and its preview shows `Display`. Its actions answer through
`Reply`, `ReplyAll` and `Forward`, send files with `Compose`, and archive, trash,
mark and flag through `lys-mail` with an Undo (see the
[launcher guide](/shell/guide/launcher-files#mail)).

Clicking a new-mail notification or a message in the bar's dropdown opens it
through `Open`, the notification with the activation token the notification
server sends for the click. The notification's **Mark as read** and **Archive**
actions go to `lys-mail` without opening the client. A message deleted before the
click is logged, and the dropdown says it no longer exists; a client that is not
installed is logged and, from the dropdown, said in a toast.

`lysctl mail` uses the same two interfaces.
