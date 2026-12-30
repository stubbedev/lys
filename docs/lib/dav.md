# Calendars and address books on a server

| Package | Purpose |
| --- | --- |
| [`dav`](#dav) | Speaks WebDAV, CalDAV and CardDAV to a server |
| [`itemsync`](#itemsync) | Keeps a local collection the same as one on a server, offline too |
| [`gtasks`, `msgraph`](#servers-that-keep-items-as-json) | Google Tasks and Microsoft Graph as servers for `itemsync` |

These packages carry items as bytes. Read and write iCalendar with `ical` and vCards
with `vcard`.

## dav

`dav` talks to WebDAV, CalDAV (RFC 4791) and CardDAV (RFC 6352) servers.

```go
password := func(context.Context) ([]byte, error) { return []byte("secret"), nil }
found, err := dav.Discovery{
	HTTP: http.DefaultClient, Resolver: net.DefaultResolver, Limits: dav.DefaultLimits,
	Auth: dav.NewPassword("ada", password, rand.Reader),
}.Find(ctx, dav.Calendars, "ada@example.org")
if err != nil {
	return err
}
calendars, err := found.Collections(ctx)
```

`Find` takes a mail address, a domain, or the address of a server or collection.

Read what changed since the last sync token:

```go
delta, err := client.Changes(ctx, calendar, token)
if errors.Is(err, dav.ErrSyncToken) {
	stamps, err := client.List(ctx, calendar)
	return compare(stamps, err)
}
```

| Call | Does |
| --- | --- |
| `Client.Collections` | Lists calendars or address books with their name, color, order and access |
| `MakeCalendar`, `MakeAddressBook`, `Restyle`, `Remove` | Change collections |
| `Changes` | What changed since a sync token |
| `CTag`, `List` | The same for a server without sync tokens |
| `Fetch` | Reads items in batches |
| `Create`, `Replace`, `Delete` | Write the version you name, else `ErrChanged` |
| `FreeBusy`, `Schedule` | When an owner is busy; posts to the user's outbox |

Sign in with `Basic`, `Digest`, `Bearer` or `Password`, which picks Basic or Digest as the
server asks.

- Credentials go only to the client's server and, over HTTPS, to hosts of the same
  registered domain. Another domain is an `*OriginError`, for the user to agree to.
- `New` refuses plain HTTP except to this machine. `NewCleartext` is for a server whose
  user chose it.

`dav/davtest` is a server in memory for tests.

## itemsync

`itemsync` makes each change in a local store at once, queues it, and sends it when the
server can be reached.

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

| You give | For |
| --- | --- |
| `Remote` | The collection on the server; `davsync` is the one for CalDAV and CardDAV |
| `Store` | The records. `itemsync/sqlstore` keeps them in your `sqlitedb`; put its `Schema` in your migrations |
| `Rules` | How two versions merge: `ical.Rules` or `vcard.Rules` |

Edit an item with what the user saw and what they made of it:

```go
id, err = engine.Edit(ctx, id, before, after)
```

- Changes on both sides are merged. When both changed the same thing, the server's version
  stays and yours becomes a new item, reported as `Copied`.
- An edit beats a deletion: `Revived` when it was changed here, `Restored` when it was
  changed there.
- A change that fails is retried. One the server refuses stays as `Refused` until you edit
  it, call `Retry` or give it up with `Discard`.
- A crash or a lost answer neither loses a change nor makes it twice.

`itemsync/itemsynctest` has a store and a server in memory, and `ConformStore` to test your
own store.

## Servers that keep items as JSON

`gtasks` and `msgraph` give a `Remote` for `itemsync`. What the server has no place for
stays in the local item. To add another such server, start from `itemsync/restsync`.

### Google Tasks

```go
lists, err := client.Lists(ctx)
if err != nil {
	return err
}
remote := client.Remote(lists[0].ID)
```

- Google keeps the title, notes, due day and whether a task is done. Time of day,
  reminders, priority and repetition stay local.
- `Entry.Assigned` marks a task that a document or chat assigned. Deleting it deletes the
  original, so ask first.
- Google does not promise to heed `If-Match`: a change another client makes at the same
  moment can be lost.

### Microsoft Graph

`msgraph` has the calendars, To Do lists and contacts of a Microsoft account:

```go
calendars, err := client.Calendars().List(ctx)
if err != nil {
	return err
}
remote := client.Calendar(calendars[0])
```

- A series in a time zone that Windows has no name for is refused, as is a repetition
  Microsoft has no pattern for.
- A date taken out of a series cannot be put back.

`gtasks/gtaskstest` and `msgraph/graphtest` are the services in memory.
