# Accounts

Add an account on the **Mail** page of [Settings](/settings/), or copy one of
the examples below into the accounts file. Changes apply as soon as the file is
saved.

<Shot name="settings-mail" alt="The Mail page of Settings with one account and the Add Account button" />

## Add an account

In Settings, press **Add Account** and fill in your name, your address, the
password and the servers. In a file, an address and two servers are all it
takes:

::: code-group

```yaml [accounts.yaml]
# ~/.config/lys-mail/accounts.yaml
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
services.lys-mail.accounts = [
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
[store the password](#passwords).

::: tip
Settings refuses to edit an accounts file that is a link, as home-manager makes
it. With home-manager, change the accounts there and only the passwords in
Settings or with `lysctl`.
:::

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

## Passwords

Passwords are never in the file or in a log. They live in the desktop's keyring
([Secrets](/secrets/), or any other Secret Service), where Settings puts them
when you add an account or change its password.

From a terminal, keep one for reading (`imap`) and one for sending (`smtp`),
with the account's `id` as `account`. Each command asks for the password:

```sh
lysctl secret set "Mail home, reading" - \
  -a xdg:schema=dev.stubbe.lys.Mail.Password -a account=home -a protocol=imap
lysctl secret set "Mail home, sending" - \
  -a xdg:schema=dev.stubbe.lys.Mail.Password -a account=home -a protocol=smtp
lysctl mail sync home
```

An account whose password is missing or refused stops and says so. It does not
try again until you store the right one and sync it, as the last line does.

::: details The attributes a password is found by

| Attribute | Value |
| --- | --- |
| `xdg:schema` | `dev.stubbe.lys.Mail.Password` |
| `account` | the account's `id` |
| `protocol` | `imap` or `smtp` |

:::

## Signing in with Google or Microsoft 365

These accounts sign in in your browser instead of with a password. An address
is all the account needs, the servers are known, but each provider wants an
OAuth client that you registered: lys ships none.

1. Register a client and note its id:

   | Provider | What to register |
   | --- | --- |
   | Google | A Google Cloud OAuth client of type *Desktop app*, with the Gmail API's `https://mail.google.com/` scope. It has a client secret too |
   | Microsoft 365 | A Microsoft Entra app registration for *Mobile and desktop applications*, with the redirect URI `http://localhost`, the delegated permissions `IMAP.AccessAsUser.All`, `SMTP.Send` and `offline_access`, and public client flows allowed. It has no secret |

2. Add the client and the account:

   ::: code-group

   ```yaml [Google]
   oauth-clients:
     google:
       client-id: 1234-abcd.apps.googleusercontent.com
       client-secret: GOCSPX-example
   accounts:
     - id: gmail
       identity:
         name: Sam Rivers
         address: sam@example.com
       oauth: google
   ```

   ```yaml [Microsoft 365]
   oauth-clients:
     microsoft:
       client-id: 00000000-0000-0000-0000-000000000000
   accounts:
     - id: office
       identity:
         name: Sam Rivers
         address: sam.rivers@example.com
       oauth: microsoft
   ```

   ```nix [home-manager]
   services.lys-mail = {
     oauthClients.google = {
       client-id = "1234-abcd.apps.googleusercontent.com";
       client-secret = "GOCSPX-example";
     };
     accounts = [
       {
         id = "gmail";
         identity = {
           name = "Sam Rivers";
           address = "sam@example.com";
         };
         oauth = "google";
       }
     ];
   };
   ```

   :::

3. Press **Sign In** on the account's row in Settings, or run
   `lysctl mail sign-in gmail` and open the address it prints. You have ten
   minutes to finish in the browser.

When the provider ends the sign-in (you revoked it, it expired, or the password
changed), the account says that it needs signing in and stays offline until you
do. [How signing in works](/mail/service#signing-in) has the details.

## Every key

| Key | Default | What it sets |
| --- | --- | --- |
| `id` | required | Lower-case letters, digits and dashes, starting with a letter or digit, at most 63 |
| `name` | the `id` | The name shown |
| `identity.address` | required | Your address |
| `identity.name` | none | Your name |
| `identity.signature` | none | Text under each message, at most 4 KiB |
| `aliases` | none | At most 50 more identities, each `address`, `name` and `signature`; no address twice |
| `oauth` | none | `google` or `microsoft`; `imap` and `smtp` then default to the provider's servers |
| `imap.host`, `smtp.host` | required | The servers |
| `imap.port` | 993, or 143 with `starttls` | |
| `smtp.port` | 465, or 587 with `starttls` | |
| `imap.security`, `smtp.security` | `tls` | `tls` or `starttls`; there is no plain-text mode |
| `imap.username`, `smtp.username` | the identity's address | |
| `watch` | none | Folders kept in sync at once besides `INBOX` |
| `hide` | none | Folders left out of the client and the shell; `INBOX` cannot be hidden |
| `archive`, `trash`, `sent`, `drafts` | the server's folder of that role | The folder to use |
| `initial-fetch` | `500` | Newest messages fetched per folder on the first sync, 1 to 50000 |
| `poll` | `15m` | How often the other folders are synced, at least `1m` |

`oauth-clients.<provider>` beside `accounts` takes `client-id` and
`client-secret`. A hidden folder is not synced unless it is also in `watch`;
then it is synced and still not shown.

## When the file has a mistake

A mistake is logged with the line and the key at fault. While `lys-mail` runs it
keeps the accounts it has until the file is fixed; as it starts, it stops.

```sh
journalctl --user -u lys-mail.service -e
```

No file at all means no accounts, and so does `accounts: []`. A file without an
`accounts` list is a mistake.
[How a change is applied](/mail/service#the-accounts-file) says what each change
does to the mail stored.
