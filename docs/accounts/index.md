# Accounts

One account serves Mail, the calendars, the contacts and the todos. Add it once,
by its address.

[The accounts file](/accounts/file) has examples to copy, signatures, folders and every key.

## Add an account

Press **Add Account** on the **Accounts** page of [Settings](/settings/):

1. Choose who the account is with. **Another Mail Address** is for every other provider and
   for a domain of your own, **Calendar and Contacts Server** for a CalDAV and CardDAV server
   without mail.
2. Type your address and the password. The servers are looked for.
3. Switch on what you use it for: mail, calendar, contacts, todos.

From a terminal, `-` asks for the password:

```sh
lysctl account add sam@example.org --service mail --service calendar --password -
lysctl account list
```

When a server is not found, name it:

```sh
lysctl account add sam@example.org --service mail --password - \
  --imap imap.example.org --smtp smtp.example.org
```

`--caldav` and `--carddav` take an `https` address.

::: tip App passwords
iCloud, Fastmail and Yahoo want an app password instead of your own. Make one in the settings
of your account there: [iCloud](https://support.apple.com/102654),
[Fastmail](https://www.fastmail.help/hc/en-us/articles/360058752854),
[Yahoo](https://help.yahoo.com/kb/SLN15241.html).
:::

Servers are found through your provider's domain, its DNS records and Mozilla's directory,
which is told only the domain. Only encrypted servers are used.

## See how it does

<Shot name="settings-accounts" alt="The Accounts page of Settings: two accounts, when each was synced, and Add Account" themed />

Click an account to see when each service was last synced, or why it could not be. The arrows
beside the address sync right away.

```sh
lysctl account sync home
lysctl account show home
```

## Turn a service on or off

Use its switch under the account in Settings, or:

```sh
lysctl account use sam-example-org contacts on
lysctl account use sam-example-org mail off
```

An account that you sign in to has to allow the new service: sign in once more
when `lysctl account list` says `sign-in`.

## Remove an account

**Remove** takes the account off this computer: its password or sign-in, what was synced of
it, and changes that were not sent yet. Everything on the server stays.

```sh
lysctl account remove home
```

## Passwords

Passwords are in the desktop's keyring ([Secrets](/secrets/), or any other Secret Service),
never in a file or a log. An account has one password, and a service can have its own:

```sh
lysctl account password home -
lysctl account password home - --service calendar
```

When a password or a sign-in stops working, one notification says so.

## Signing in with Google or Microsoft 365

These accounts sign in in your browser instead of with a password. Each provider wants an
OAuth client that you register yourself: lys ships none.

1. Register a client and note its id:

   | | Google | Microsoft 365 |
   | --- | --- | --- |
   | Register | A Google Cloud OAuth client of type *Desktop app* | A Microsoft Entra app for *Mobile and desktop applications* |
   | Redirect URI | none to enter | `http://localhost` |
   | Client secret | yes | none; allow public client flows |
   | Always | | `offline_access` |
   | Mail | `https://mail.google.com/` | `IMAP.AccessAsUser.All`, `SMTP.Send` |
   | Calendar | `https://www.googleapis.com/auth/calendar` | `Calendars.ReadWrite` |
   | Contacts | `https://www.googleapis.com/auth/carddav` | `Contacts.ReadWrite` |
   | Todos | `https://www.googleapis.com/auth/tasks` | `Tasks.ReadWrite` |

   Add the scopes (Google) or delegated permissions (Microsoft) of the services you use. For
   Google todos, also enable the Google Tasks API in the project.

2. Tell lys the client. The secret is asked for:

   ::: code-group

   ```sh [Google]
   lysctl account set-client google 1234-abcd.apps.googleusercontent.com --secret -
   ```

   ```sh [Microsoft 365]
   lysctl account set-client microsoft 00000000-0000-0000-0000-000000000000
   ```

   ```nix [home-manager]
   services.lys-accounts = {
     oauthClients.google = {
       client-id = "1234-abcd.apps.googleusercontent.com";
       client-secret = "GOCSPX-example";
     };
     accounts = [
       {
         id = "gmail";
         provider = "google";
         identity = {
           name = "Sam Rivers";
           address = "sam@example.com";
         };
       }
     ];
   };
   ```

   :::

3. Add the account in Settings, which opens the page to sign in on, or open the
   address the last of these prints:

   ```sh
   lysctl account add sam@example.com --name Gmail
   lysctl account sign-in gmail
   ```

   You have ten minutes to finish in the browser.

lys asks only for what the account is used for. When the provider ends the
sign-in (you revoked it, it expired, or the password changed), the account says
that it needs signing in and stays offline until you do.

## Which programs get them

| Program | May |
| --- | --- |
| Mail, Calendar, Contacts | Get the password or sign-in of the services they use |
| Settings, `lysctl`, `lys-mcp` | Add, change and remove accounts, but not read a password |
| Any other | List the accounts and see how they do |

::: warning
This does not stop a malicious program that runs as you. It can start or alter one of these
programs, or run `lysctl` to point an account at another server.
:::

`lys-accounts` knows a program by its path. When it refuses one after an update, start that
program again:

```sh
systemctl --user restart lys-mail
```

## Running it

lys-accounts comes with [the whole desktop](/install/) and with Mail, and starts by itself.
On its own:

::: code-group

```nix [NixOS]
{
  imports = [inputs.lys.nixosModules.lys-accounts];
  services.lys-accounts.enable = true;
}
```

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-accounts];
  services.lys-accounts.enable = true;
}
```

:::

`services.lys-accounts.accounts` and `services.lys-accounts.oauthClients` are
home-manager's alone and write [the accounts file](/accounts/file).
