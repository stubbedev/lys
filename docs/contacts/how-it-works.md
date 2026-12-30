# How it works

`lys-contacts` owns the contacts of a session. The shell, `lysctl`, Mail and Calendar
ask it over D-Bus, through the `contacts/contactsapi` package, and read no address book
themselves.

The package installs:

| File | What it does |
| --- | --- |
| `lys-contacts` | The service |
| `lys-contacts.service` | The systemd user unit D-Bus activation starts it in |
| `dev.stubbe.lys.Contacts1.service` | D-Bus activation file that starts it on first use |

## The store

Everything is in `$XDG_DATA_HOME/lys-contacts/contacts.db`, an SQLite database;
`--store` names another. Each card is kept as the vCard its address book has, version
2.1, 3.0 or 4.0. An edit writes only the lines it is about: properties that lys does not
know, groups, photos and Apple's labels stay byte for byte as they were.

## Sync

A change is stored and shown at once, and sent when its address book can be reached, by
the same queue as that of [Calendar](/calendar/how-it-works#sync). When the other side
changed the same card meanwhile, the two are merged property by property. Where both
changed the same one, both are kept, as two cards.

| Kind | When it is looked at |
| --- | --- |
| Folder | when a file in it changes |
| Address books of an account | every 15 minutes |

The passwords and tokens of an account come from
[lys-accounts](/accounts/how-it-works#who-may-ask).

Address books are read over CardDAV, those of a Microsoft 365 account from Microsoft
Graph. Each of its folders is an address book, and the contacts in no folder are one
called as the account is. It has no groups, but categories. A birthday without a year,
the picture, and numbers and addresses that Microsoft has no place for stay on this
computer.

## One person, many cards

Two cards are joined when they are in two address books and agree in the name and in an
address or a number. Pairs that agree in less are offered by `Duplicates`, and nothing is
done about them. What the user says goes first: `Join` joins cards, `Part` takes a card
out, and `KeepApart` never offers a pair again. None of these change a card.

## Whom mail was with

Mail tells the service how often it was with an address. Search and completion put those
written to most first. An address that is no contact is completed too, until
`ForgetAddress`.

## Pictures

A picture is kept in the sizes it was asked for. One that a card only links to is fetched
once.

## D-Bus API

`dev.stubbe.lys.Contacts1` at `/dev/stubbe/lys/Contacts`, interface
`dev.stubbe.lys.Contacts1`. `contacts/contactsapi` holds its types and a client.

| Methods | |
| --- | --- |
| `Books`, `AddBook`, `RenameBook`, `RemoveBook`, `SetUsual`, `Sync` | the address books |
| `People`, `Search`, `Find`, `Persons`, `ByAddress`, `Picture`, `Days` | reading people |
| `AddContact`, `ChangeContact`, `SetPicture`, `MoveCard`, `DeletePeople`, `DeleteCard` | changing them |
| `Duplicates`, `Join`, `Part`, `KeepApart` | which cards are one person |
| `Groups`, `AddGroup`, `RenameGroup`, `DeleteGroup`, `SetMembers` | groups, each of one address book |
| `Recipients`, `Meet`, `ForgetAddress` | completing whom to write to |
| `Import`, `Export`, `ExportBook`, `Read` | `.vcf` files |
| `Problems`, `Settle` | changes that did not go through |
| `Undo` | takes a change back by the token it answered with |

`PeopleChanged` and `BooksChanged` are its signals. Its errors are under
`dev.stubbe.lys.Contacts1.Error`.
