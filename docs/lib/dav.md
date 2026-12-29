# Calendars and address books on a server

These packages carry items: bytes with an address, a version and a media type.
What an event or a card says is for the packages that read iCalendar and vCard.
`dav` speaks to the server, `itemsync` keeps a collection here the same as the one
there, and `dav/davsync` joins the two.

## dav

`dav` talks to WebDAV, CalDAV (RFC 4791) and CardDAV (RFC 6352) servers. The
file manager's `dav://` locations go through the same client.

```go
found, err := dav.Discovery{
	HTTP: http.DefaultClient, Resolver: net.DefaultResolver, Limits: dav.DefaultLimits,
	Auth: dav.NewPassword("ada", password, rand.Reader),
}.Find(ctx, dav.Calendars, "ada@example.org")
if err != nil {
	return err
}
calendars, err := found.Collections(ctx)
```

- `Discovery.Find` takes a mail address, a domain, or the address of a server, a
  principal or a collection. A domain is asked for its server in DNS (SRV and
  TXT), then for its well-known address.
- `Client.Collections` lists calendars or address books with their name, color,
  order, components and whether they are read-only. `MakeCalendar`,
  `MakeAddressBook`, `Restyle` and `Remove` change them.
- `Client.Changes` tells what changed since a sync token; one the server forgot
  is `ErrSyncToken`. `CTag` and `List` serve a server without the report.
- `Fetch` reads items in batches. `Create`, `Replace` and `Delete` only act on
  the version the caller names, else the error is `ErrChanged`.
- `FreeBusy` asks a calendar when its owner is busy, and `Schedule` posts to the
  user's outbox. `Account.Heeds` is whether the server says it schedules as RFC
  6638 has it, and so leaves alone who has a `SCHEDULE-AGENT` other than `SERVER`.

`Basic`, `Digest`, `Bearer` and `Password` (Basic or Digest, as the server asks)
sign in. `Bearer` takes any source of access tokens that can refresh them.

Credentials go to the server the client was made for and, over HTTPS, to others
of the same registered domain, since iCloud and others keep an account's
collections on a second host. A redirect to another origin is followed without
them, and never with a request that changes something. When a sign-in would have
to move to another domain the error is an `*OriginError` that names it, for the
user to agree to. `New` refuses plain HTTP except to this machine;
`NewCleartext` is for a server whose user chose it.

`dav/davtest` is a server in memory for tests. It asks for any kind of sign-in,
answers in pages, rewrites what it is sent, forgets its sync tokens, refuses
writes, changes items under its client, and drops a connection before or after
it has done what was asked.

## itemsync

`itemsync` syncs a collection of items without waiting for the server. A change
is made in the local store at once, queued, and sent when the server can be
reached.

```go
engine, err := itemsync.New(itemsync.Config{
	Remote: davsync.New(client, dav.Calendars, calendar), Store: store, Rules: ical.Rules{}, Events: events,
	NewID: rand.Text, Now: time.Now, After: time.After,
	Retry: backoff.Exponential{Initial: 5 * time.Second, Max: 15 * time.Minute},
})
if err != nil {
	return err
}
go func() { ended <- engine.Run(ctx, 15*time.Minute) }()
id, err := engine.Create(ctx, content)
```

| The application gives | For |
| --- | --- |
| `Remote` | The collection on the server: what changed since a token, fetch, find, create, replace, delete. `davsync` is the one for CalDAV and CardDAV |
| `Store` | The records, in transactions. `itemsync/sqlstore` keeps them in the application's own `sqlitedb`: `Schema` is a step of its migrations, and its `Index` is written in the same transaction as the items |
| `Rules` | What items mean: whether two say the same, how two changes merge, and how a copy gets an identity of its own. `ical.Rules` and `vcard.Rules` merge by property, and by person, address, category or alarm where there are several |

- `Edit` takes what the user saw besides what they made of it. What the server
  changed meanwhile is merged with it. When both changed the same thing the
  server's version keeps the item and the change here becomes a new one, reported
  as `Copied`.
- A change to an item the other side deleted brings it back: `Revived` when it was
  changed here, `Restored` when it was changed there.
- A server may have no place for all that an item says. Its `Remote` is then also
  `Partial`: the engine asks it to fill in, from the item as it was kept, what the
  server left out, so a change made there never takes the rest away. A `Remote`
  made around a `Partial` one has to be `Partial` too. `Whole` also tells when the
  server is owed the result, such as the next time of a todo that was checked off
  there; the engine then sends it.
- An item has one queued change at most, and later ones take its place. One that
  fails waits longer each time, or as long as the server asks. One the server
  refuses stays as `Refused`, with the reason, until the user edits it, calls
  `Retry` or gives it up with `Discard`.
- What is sent is noted first. After a crash or a lost answer the engine
  recognises its own change on the server, so none is lost or made twice. If
  another client overwrote or deleted that change before the engine heard of it,
  the change is kept, since nobody here can tell that the other client saw it.

`itemsync/itemsynctest` has the store and the server in memory, `ConformStore` for
a new store, `Orders`, which runs two changes and a crash at every point between
the steps of a sync, and `LostAnswers`, which breaks the connection at every
change. `Translated` runs them on a server whose items are of another format.

## Servers that keep items as JSON

`itemsync/restsync` is the part of a `Remote` that is alike for such servers, and
`Home` the collections of an account on one. A
`Codec` lists the `Fields` that both sides can say; a change is sent as the fields
that differ, and everything else of the item stays here. `restsync/resttodo` does
this for todos: the server has the first time of a repeating one that is not done.

`gtasks` is the task lists of a Google account:

```go
lists, err := client.Lists(ctx)
if err != nil {
	return err
}
remote := client.Remote(lists[0].ID)
```

- Google has the title, the notes, the day a task is due on and whether it is
  done. The time of the day, reminders, the priority, how it repeats and the rest
  are kept here.
- Google has no sync token. Changes are read by the time they were made at, and
  everything is looked through once a day, for deletions Google forgot.
- Google has no place for the name a task was made under, by which it is found
  after a lost answer. The notes end in characters that show nothing and tell it,
  until the task is recorded here: the next change takes them away, or else a
  request of its own in the same sync, 50 tasks at a time.
- Google deletes the original of a task that a document or a chat assigned. Such
  a todo says so in `Entry.Assigned`, and callers ask before they delete it.
- Google does not promise to heed `If-Match`. The version is compared before each
  change, so one made by another client in that moment is lost.

`gtasks/gtaskstest` is a Google Tasks service in memory, with the failures of
`davtest`.

`msgraph` is the calendars, the To Do lists and the contacts of a Microsoft
account, through Microsoft Graph:

```go
calendars, err := client.Calendars().List(ctx)
if err != nil {
	return err
}
remote := client.Calendar(calendars[0])
```

- A series and what it is at single times are one item. Microsoft has them as
  several resources, so a series is written in several requests; one that was not
  finished is taken away and made again.
- Microsoft tells the changes of the default calendar alone, between two days. It
  is looked through once a day, and when the server forgot the delta link; other
  calendars are read whole. Task lists and folders of contacts have delta links.
- A time is told with the Windows name of its zone. One that Windows has no name
  for is told in UTC, and refused for a series.
- A rule that has no pattern at Microsoft is refused, and a time that was taken out
  of a series cannot be put back.
- The answer to an invitation is sent with `accept`, `tentativelyAccept` or
  `decline`.
- The name an item was made under is a property that no program shows.
- `If-Match` is sent, and the version compared before each change as well.

`msgraph/graphtest` is a Microsoft Graph in memory, with the failures of `davtest`.
