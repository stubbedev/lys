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
plain text, HTML (undecoded markup) and attachments; a batch of excerpts for
snippets and the index; one attachment's bytes; or the message to show, which
it builds afresh: the header's From, To, Cc, Date and Subject, and either the
text or the HTML sanitised, with the pictures the message carries and the
remote ones it was handed. lys-mail reads
envelopes and the few header fields it needs itself.

## D-Bus API

`dev.stubbe.lys.Mail1` at `/dev/stubbe/lys/Mail1`, interface
`dev.stubbe.lys.Mail1`. A message is named by its id (`x`), a summary is
`(id, thread, date, from name, from address, subject, snippet, flags)` with
the date in Unix seconds and the flags among `seen`, `answered`, `flagged`,
`draft`, `deleted`.

| Method | Returns | |
| --- | --- | --- |
| `Accounts()` | `a(sssss)` | id, name, address, state (`offline`, `syncing`, `online`, `failed`, `sign-in`), last error |
| `Folders(s account)` | `a(ssu)` | name, role (`inbox`, `archive`, `trash`, `sent`, `drafts`, `junk` or empty), unread |
| `NewestUnread(s account, s folder, u limit)` | `a(xxxssssas)` | the newest unread summaries, at most 500 |
| `Envelope(x id)` | `(xssxssxs(ss)a(ss)a(ss)a(ss)xas)` | id, account, folder, thread, Message-ID, In-Reply-To, date, subject, from, to, cc, reply-to, size, flags |
| `Body(x id)` | `(ssa(sssx))` | text, HTML, attachments (part, type, name, size), fetched and parsed on demand |
| `Page(s account, s folder, (xx) after, u limit)` | `a(xxxssssas)` | a page of the folder, newest first, at most 500, after the cursor `(date, id)` of the last summary of the page before; `(0, 0)` starts at the newest |
| `Inboxes((xx) after, u limit)` | `a(xxxssssas)` | a page of every account's inbox together, as `Page` |
| `Thread(x thread, u limit)` | `a(xxxssssas)` | a conversation's messages, oldest first, in whatever folder |
| `Display(x id, b remote)` | `(has a(sssx))` | the message made safe to show, as a sealed memfd, the remote pictures it still blocks, and its attachments; `remote` fetches and shows its pictures |
| `Attachment(x id, s part)` | `h` | an attachment's bytes, as a sealed memfd, by its part as `Display` and `Body` list it |
| `MarkRead(ax ids, b read)` | | sets or clears `\Seen` on the server, then in the store |
| `Archive(ax ids)` | | moves to the archive folder |
| `Delete(ax ids)` | | moves to the trash; in the trash, or with none, expunges |
| `Sync(s account)` | | syncs every folder now, and reconnects an account that gave up |
| `SignIn(s account)` | `s` | starts signing in an `oauth` account and answers with the provider's page to open; the account reconnects once it is signed in |

| Signal | Arguments |
| --- | --- |
| `CountsChanged` | `account s, folder s, unread u` |
| `NewMail` | `account s, folder s, messages a(xxxssssas)`: unread messages that arrived after the first sync |
| `AccountChanged` | `account s, state s, error s` |
| `AccountsChanged` | `accounts a(sssss)`: every account, as `Accounts()` lists them, after the accounts file changed them |

Errors: `dev.stubbe.lys.Mail1.Error.NoSuchAccount`, `.NoSuchMessage`,
`.Offline`, and `org.freedesktop.DBus.Error.InvalidArgs` for a bad limit,
cursor, folder or part, or `SignIn` on an account with a password. A sign-in that fails after
`SignIn` answered is announced as `AccountChanged` with its error.

## Running it

The package installs `lys-mail.service`, a systemd user unit started with the
graphical session, and the D-Bus activation file that starts it on first use.
On NixOS, `services.lys-mail.enable = true;`; with home-manager the same
option, plus `services.lys-mail.accounts` and `services.lys-mail.oauthClients`
to write the accounts file.

```
lys-mail [-config FILE] [-store FILE] [-body-parser PATH]
```
