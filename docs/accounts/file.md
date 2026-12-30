# The accounts file

An account can be written in `~/.config/lys/accounts.yaml` instead of
[added in Settings](/accounts/). Changes apply as soon as the file is saved.

An address and two servers are all a mail account takes:

::: code-group

```yaml [accounts.yaml]
# ~/.config/lys/accounts.yaml
accounts:
  - id: home
    identity:
      name: Sam Rivers
      address: sam@example.org
    imap:
      host: imap.example.org
    smtp:
      host: smtp.example.org
```

```nix [home-manager]
services.lys-accounts.accounts = [
  {
    id = "home";
    identity = {
      name = "Sam Rivers";
      address = "sam@example.org";
    };
    imap.host = "imap.example.org";
    smtp.host = "smtp.example.org";
  }
];
```

:::

This uses TLS on ports 993 and 465 and logs in with the address. Then
[store the password](/accounts/#passwords).

::: tip
A file that is a link, as home-manager makes it, is read but never written:
change the accounts where the link is made. Passwords and sign-ins are not in
the file and can always be changed in Settings or with `lysctl`.
:::

## A provider lys knows

With a `provider`, the servers need not be named:

```yaml
accounts:
  - id: fast
    provider: fastmail
    identity:
      name: Sam Rivers
      address: sam@example.org
    services: [mail, calendar, contacts]
```

The providers are `google`, `microsoft`, `icloud`, `fastmail`, `yahoo`, `gmx`,
`webde`, `mailbox`, `posteo`, and `nextcloud`, whose server you name yourself.

## Calendars, contacts and todos

`services` says what the account is used for, `mail` alone when it is left out.
Calendars and todos are on the `caldav` server, contacts on the `carddav` one:

```yaml
accounts:
  - id: cloud
    provider: nextcloud
    identity:
      address: sam@example.org
    services: [calendar, contacts, todos]
    caldav:
      url: https://cloud.example.org/remote.php/dav/
      username: sam
    carddav:
      url: https://cloud.example.org/remote.php/dav/
      username: sam
```

## A provider that uses STARTTLS

Many providers name port 587 for sending. That is `security: starttls`:

```yaml
accounts:
  - id: home
    identity:
      name: Sam Rivers
      address: sam@example.org
    imap:
      host: imap.example.org
    smtp:
      host: smtp.example.org
      security: starttls
```

## A user name that is not the address

```yaml
accounts:
  - id: work
    name: Work
    identity:
      name: Sam Rivers
      address: sam.rivers@example.com
    imap:
      host: mail.example.com
      username: srivers
    smtp:
      host: mail.example.com
      username: srivers
```

## Several accounts

Each account has an `id` of its own. The first identity of the first account is
the one new messages start from.

```yaml
accounts:
  - id: home
    name: Home
    identity:
      name: Sam Rivers
      address: sam@example.org
    imap:
      host: imap.example.org
    smtp:
      host: smtp.example.org
  - id: work
    name: Work
    identity:
      name: Sam Rivers
      address: sam.rivers@example.com
    imap:
      host: imap.example.com
    smtp:
      host: smtp.example.com
```

## Signatures and other addresses

`signature` goes under each message you write. `aliases` are other addresses
the account sends as, at most 50, each with its own name and signature.

```yaml
accounts:
  - id: home
    identity:
      name: Sam Rivers
      address: sam@example.org
      signature: |
        Sam Rivers
        Birch Street 4
    aliases:
      - name: Sam (Hiking Club)
        address: hiking@example.org
        signature: See you on the trail
    imap:
      host: imap.example.org
    smtp:
      host: smtp.example.org
```

## Choose which folders show and sync at once

```yaml
accounts:
  - id: home
    identity:
      address: sam@example.org
    imap:
      host: imap.example.org
    smtp:
      host: smtp.example.org
    watch: [Lists]             # new mail here arrives at once, as in the inbox
    hide: [Calendar, Contacts] # not shown, not counted and not synced
    archive: Archive/2026      # where Archive moves a message
    poll: 5m                   # how often the other folders are checked
```

The archive, trash, sent and drafts folders are found on the server; name one
only when the server marks none, or to use another.

## Every key

| Key | Default | What it sets |
| --- | --- | --- |
| `id` | required | Lower-case letters, digits and dashes, starting with a letter or digit, at most 63 |
| `name` | the `id` | The name shown |
| `provider` | none | One of [the providers](#a-provider-lys-knows), whose servers are then the default |
| `services` | `[mail]` | What the account is used for: `mail`, `calendar`, `contacts`, `todos` |
| `identity.address` | required | Your address |
| `identity.name` | none | Your name |
| `identity.signature` | none | Text under each message, at most 4 KiB |
| `aliases` | none | At most 50 more identities, each `address`, `name` and `signature`; no address twice |
| `imap.host`, `smtp.host` | the provider's | The servers, for `mail` |
| `imap.port` | 993, or 143 with `starttls` | |
| `smtp.port` | 465, or 587 with `starttls` | |
| `imap.security`, `smtp.security` | `tls` | `tls` or `starttls`; there is no plain-text mode |
| `caldav.url` | the provider's | An `https` address, for `calendar` and `todos` |
| `carddav.url` | the provider's | An `https` address, for `contacts` |
| `username` under each server | the identity's address | |
| `watch` | none | Folders kept in sync at once besides `INBOX` |
| `hide` | none | Folders left out of the client and the shell; `INBOX` cannot be hidden |
| `archive`, `trash`, `sent`, `drafts` | the server's folder of that role | The folder to use |
| `initial-fetch` | `500` | Newest messages fetched per folder on the first sync, 1 to 50000 |
| `poll` | `15m` | How often the other folders are synced, at least `1m` |

`oauth-clients.<provider>` beside `accounts` takes the `client-id` and
`client-secret` of [your own OAuth client](/accounts/#signing-in-with-google-or-microsoft-365).
A hidden folder is not synced unless it is also in `watch`; then it is synced
and still not shown.

## When the file has a mistake

A mistake is logged with the line and the key at fault, and `lysctl account
list` says it too. The accounts from before it stay in use until the file is
fixed.

```sh
journalctl --user -u lys-accounts.service -e
```

`accounts: []` means no accounts. A file without an `accounts` list is a
mistake. Only a file that is read removes an account: while the file is gone or
cannot be read, its accounts go on until `lys-accounts` ends, their mail,
calendars and contacts stay on this computer, and the log says why.

## A file from before

Mail kept its accounts in `~/.config/lys-mail/accounts.yaml`. That file moves to
`~/.config/lys/accounts.yaml` by itself, unchanged, the first time an account is
used, and every password and sign-in goes on working. A link stays in its
former place, for a Mail from before the update that still runs. `oauth: google`
still means `provider: google`.

A file that is a link stays where it is and is read there, and the log says so.
home-manager's module writes the new place once `services.lys-accounts` or
`services.lys-mail` is updated: `services.lys-mail.accounts` and
`.oauthClients` are now `services.lys-accounts.accounts` and `.oauthClients`,
and the former names still work. The module writes the former place as well, for
the same reason as the link above.
