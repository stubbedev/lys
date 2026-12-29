# Accounts

One account serves Mail, the calendars, the contacts and the todos. Add it once,
by its address.

- [The accounts file](/accounts/file): examples to copy, signatures, folders, every key
- [How it works](/accounts/how-it-works): the search for servers, the sign-ins and the D-Bus API

## Add an account

Press **Add Account** on the **Accounts** page of [Settings](/settings/):

1. Choose who the account is with. **Another Mail Address** is for every other
   provider and for a domain of your own, **Calendar and Contacts Server** for a
   CalDAV and CardDAV server without mail.
2. Type your address and the password. The servers are looked for.
3. Switch on what you use it for: mail, calendar, contacts, todos. Only a server
   that was not found is asked for, with what was tried.

**Accounts…** in Mail and in Calendar opens the same page, as does **Ctrl+,**.

From a terminal, `-` asks for the password:

```sh
lysctl account add sam@example.org --service mail --service calendar --password -
lysctl account list
```

`--imap`, `--smtp`, `--caldav` and `--carddav` name a server yourself.

::: tip
iCloud, Fastmail and Yahoo want an app password instead of your own. Make one in
the settings of your account there.
:::

## See how it does

Click an account to open it. Each service says when it was last synced, or why
it could not be. The arrows beside the address look for news right away. A service
that the server lets in no more says so, with the button for it.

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

**Remove** takes the account off this computer: its password or sign-in, what was
synced of it, and changes that were not sent yet. Everything on the server stays.

## Passwords

Passwords are never in the file or in a log. They live in the desktop's keyring
([Secrets](/secrets/), or any other Secret Service). An account has one
password, and a service can have its own:

```sh
lysctl account password home -
lysctl account password home - --service calendar
```

What uses the account connects again as soon as the password is there. When a
password or a sign-in stops working, one notification says so, whatever number
of services use the account.

## Signing in with Google or Microsoft 365

These accounts sign in in your browser instead of with a password. An address
is all the account needs, but each provider wants an OAuth client that you
registered: lys ships none.

1. Register a client and note its id:

   | Provider | What to register |
   | --- | --- |
   | Google | A Google Cloud OAuth client of type *Desktop app*, with the scopes of what you use: `https://mail.google.com/`, and for calendars, contacts and todos `https://www.googleapis.com/auth/calendar`, `…/auth/carddav` and `…/auth/tasks`. For todos, enable the Google Tasks API in its project. It has a client secret too |
   | Microsoft 365 | A Microsoft Entra app registration for *Mobile and desktop applications*, with the redirect URI `http://localhost`, the delegated permissions `offline_access`, for mail `IMAP.AccessAsUser.All` and `SMTP.Send`, and for calendars, contacts and todos `Calendars.ReadWrite`, `Contacts.ReadWrite` and `Tasks.ReadWrite`, and public client flows allowed. It has no secret |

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

Passwords and sign-ins are given to the programs of lys that use the account, and
to no other. [Who may ask](/accounts/how-it-works#who-may-ask) says what that
stops and what it does not.

## Running it

lys-accounts comes with [the whole desktop](/install/) and with Mail. The session
bus starts it when something first asks for an account; there is nothing to
enable.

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
