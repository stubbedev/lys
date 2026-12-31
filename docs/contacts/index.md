# Contacts

The people you write to and call, with their addresses, numbers and birthdays.
Mail, Calendar and the launcher name and complete people by them.

<Shot name="contacts" alt="The people in a list beside the card of one of them" themed />

- [Find and change contacts](/contacts/window): the Contacts window
- [`lysctl contact`](/ctl/reference/contact): every command

```sh
lysctl contact list
lysctl contact search ada
lysctl contact create "Ana Smith" --email ana@example.org --birthday 1990-03-31
lysctl contact edit "Ana Smith" --organization Noma --clear birthday
lysctl contact birthdays
lysctl contact books
```

## Address books

| Where | How to add it |
| --- | --- |
| On this computer | **Personal** is there from the start |
| On the server of an account | Turn on **Contacts** of the account in Settings, or `contacts` under its [`services`](/accounts/file#calendars-contacts-and-todos) |
| A folder of `.vcf` files | **Add a Folder of .vcf Files…** in the Contacts window |

Contacts work without the network, and those of an account sync every 15 minutes. Passwords
are in your [keyring](/accounts/#passwords); the contacts are in
`~/.local/share/lys-contacts/contacts.db`.

Microsoft 365 has no groups, but categories. A birthday without a year, the picture, and
numbers and addresses it has no place for stay on this computer. When a contact was changed
here and elsewhere in the same field, both are kept, as two cards.

## The same person twice

Cards in two address books that agree in the name and in an address or a number show
as one person. The cards themselves stay as they are, each in its address book. A pair
that only might be the same person is never joined by itself.

## Where they show

- **Mail** completes recipients from the contacts and from whom you wrote to before,
  the most written to first. A group is completed too, and stands for its members.
- **Calendar** names guests by them, and shows birthdays and anniversaries as a
  calendar of its own, which can be hidden.
- **The launcher** finds people by [any word of their card](/shell/guide/launcher-files#contacts).

## Move contacts in and out

```sh
lysctl contact import friends.vcf
lysctl contact export everyone.vcf
```

Importing a file twice changes nothing the second time.

## Take a change back

`lysctl contact create`, `edit`, `delete` and `import` print the command that takes the change
back, such as `lysctl contact undo 8217`. It works once, until lys-contacts stops or
the contact is changed again.

## Running it

lys-contacts comes with the shell, with Mail and with [the whole desktop](/install/), and
starts by itself. On its own:

::: code-group

```nix [NixOS]
{
  imports = [inputs.lys.nixosModules.lys-contacts];
  services.lys-contacts.enable = true;
}
```

```nix [home-manager]
{
  imports = [inputs.lys.homeModules.lys-contacts];
  services.lys-contacts.enable = true;
}
```

:::

`journalctl --user -u lys-contacts` shows its log, and `-u lys-contacts-client` that of the
window.
