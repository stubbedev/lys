---
title: How it works
---

# How it works

How `lys-mail` syncs, sends and stores mail, and what it serves on D-Bus.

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
