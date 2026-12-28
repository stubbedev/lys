# Calendars and address books on a server

These packages carry items: bytes with an address, a version and a media type.
What an event or a card says is for the packages that read iCalendar and vCard.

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
  user's outbox.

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
