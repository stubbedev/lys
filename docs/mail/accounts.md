---
title: Accounts
---

# Accounts

The accounts file, passwords, and signing in with Google or Microsoft 365. The Mail page of [lys-settings](/settings/) edits the same file.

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

## Passwords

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

## Signing in with Google or Microsoft 365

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
