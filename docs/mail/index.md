# lys-mail

lys-mail is the lys desktop's mail service: one process on the session bus
that owns every mail account, its connections to the server, its sync and its
local store. The shell's mail module, new-mail notifications, Settings and the
mail client talk to it as `dev.stubbe.lys.Mail1`, through the client and
wire types of the `mail/mailapi` package. It is pure Go, links no mail library
in C and runs no other program but its own body parser.

## Accounts

Accounts live in `$XDG_CONFIG_HOME/lys-mail/accounts.yaml`
(`~/.config/lys-mail/accounts.yaml`). A missing file is no accounts; a file
lys-mail cannot read as it starts stops it with the line and the key at fault.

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
    imap:
      host: imap.example.org
      port: 993                   # default 993 with tls, 143 with starttls
      security: tls               # tls (default) or starttls
      username: ada@example.org   # default the identity's address
    smtp:
      host: smtp.example.org
      security: starttls          # default port 465 with tls, 587 with starttls
    watch: [Lists]                # folders kept open with IDLE besides INBOX
    archive: Archive              # default the server's \Archive folder
    trash: Trash                  # default the server's \Trash folder
    initial-fetch: 500            # newest envelopes per folder on first sync
    poll: 15m                     # how often the other folders are synced
```

Every connection is TLS: implicit (`tls`) or upgraded (`starttls`). There is
no plain-text mode. `initial-fetch` is 1 to 50000; `poll` at least `1m`.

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

## Sync

On connecting, lys-mail lists the account's folders and fetches, for each, the
newest `initial-fetch` envelopes first, then every unread message older than
them (up to 5000), so a folder's unread count is the server's. Each message's
envelope, flags, `References` and the first 48 KiB of its text are fetched in
one round trip; the text is read by the body parser for a snippet and the
search index.

`INBOX` and the `watch` folders each keep a connection in IDLE, so new mail,
flag changes and expunges arrive as they happen. The other folders are synced
every `poll` and on `Sync`. A reconnect syncs incrementally: new UIDs since the
last sync, flags changed since then (with CONDSTORE's `CHANGEDSINCE` when the
server offers it, else the flags of every stored message), and the messages
the server expunged. A folder whose UIDVALIDITY changed is emptied and fetched
again.

A dropped connection is retried after 2 s, doubling up to 5 minutes, for 20
attempts; then the account stays offline until `Sync`. Every error names the
account, the folder and the operation (`account work: folder "INBOX": fetch
the flags: …`).

## Store

The store is one sqlite file, `$XDG_DATA_HOME/lys-mail/mail.db`, holding
accounts, folders, messages (envelope, flags, snippet), threads joined by
`References` and `In-Reply-To`, and an FTS5 index over each message's sender,
subject and text. A folder's unread count is kept by triggers, so reading it
costs no count. Every query is served by a named index, which a test asserts
with `EXPLAIN QUERY PLAN` over 120 000 messages; lists page by `(date, id)`
keyset, never by offset. Message ids are never reused.

## Message bodies

MIME bodies are untrusted, so lys-mail does not parse them. `lys-mail-body`,
installed beside `lys-mail` (or in `libexec/lys-mail`), parses them in a
process of its own: an empty environment, its own process group killed with
its parent, at most 512 MiB of memory past what it maps at start, and 30
seconds. It reads one request on stdin and writes one answer: a message's
plain text, HTML (undecoded markup, for the client to sanitise) and
attachments, or a batch of excerpts for snippets and the index. lys-mail reads
envelopes and the few header fields it needs itself.

## D-Bus API

`dev.stubbe.lys.Mail1` at `/dev/stubbe/lys/Mail1`, interface
`dev.stubbe.lys.Mail1`. A message is named by its id (`x`), a summary is
`(id, thread, date, from name, from address, subject, snippet, flags)` with
the date in Unix seconds and the flags among `seen`, `answered`, `flagged`,
`draft`, `deleted`.

| Method | Returns | |
| --- | --- | --- |
| `Accounts()` | `a(sssss)` | id, name, address, state (`offline`, `syncing`, `online`, `failed`), last error |
| `Folders(s account)` | `a(ssu)` | name, role (`inbox`, `archive`, `trash`, `sent`, `drafts`, `junk` or empty), unread |
| `NewestUnread(s account, s folder, u limit)` | `a(xxxssssas)` | the newest unread summaries, at most 500 |
| `Envelope(x id)` | `(xssxssxs(ss)a(ss)a(ss)a(ss)xas)` | id, account, folder, thread, Message-ID, In-Reply-To, date, subject, from, to, cc, reply-to, size, flags |
| `Body(x id)` | `(ssa(sssx))` | text, HTML, attachments (part, type, name, size), fetched and parsed on demand |
| `MarkRead(ax ids, b read)` | | sets or clears `\Seen` on the server, then in the store |
| `Archive(ax ids)` | | moves to the archive folder |
| `Delete(ax ids)` | | moves to the trash; in the trash, or with none, expunges |
| `Sync(s account)` | | syncs every folder now, and reconnects an account that gave up |

| Signal | Arguments |
| --- | --- |
| `CountsChanged` | `account s, folder s, unread u` |
| `NewMail` | `account s, folder s, messages a(xxxssssas)`: unread messages that arrived after the first sync |
| `AccountChanged` | `account s, state s, error s` |
| `AccountsChanged` | `accounts a(sssss)`: every account, as `Accounts()` lists them, after the accounts file changed them |

Errors: `dev.stubbe.lys.Mail1.Error.NoSuchAccount`, `.NoSuchMessage`,
`.Offline`, and `org.freedesktop.DBus.Error.InvalidArgs` for a bad limit or
folder.

## Running it

The package installs `lys-mail.service`, a systemd user unit started with the
graphical session, and the D-Bus activation file that starts it on first use.
On NixOS, `services.lys-mail.enable = true;`; with home-manager the same
option, plus `services.lys-mail.accounts` to write the accounts file.

```
lys-mail [-config FILE] [-store FILE] [-body-parser PATH]
```
