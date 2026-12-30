# github.com/godbus/dbus/v5

- **Upstream:** github.com/godbus/dbus/v5 v5.2.4, non-test sources
- **Licence:** BSD 2-Clause (`LICENSE`)
- **Packages:** `godbus` (package `dbus`), `godbus/introspect`, `godbus/prop`
- **Used by:** every lys process on D-Bus, directly or through `dbusx`

## Differences from upstream

File descriptors:

- An `h` decodes to its `UnixFD` at any depth of arrays, dicts and structs.
- A descriptor named twice in one body arrives as two descriptors.
- Descriptors that no body, call or signal reader takes are closed.
- A message with another number of descriptors than its header declares is refused.
- Each signal channel owns its descriptors; `Signal.CloseFDs` and `CloseFDs` close them.
- `*os.File` is sent as `h`, and the files a method replies with are closed after the
  reply.

Malformed messages:

- A panic while decoding is that message's error, not the process's.
- An array of empty structs, a variant as a dict key, and an array longer than its message
  are refused; boolean and signature keys are accepted.
- Lengths near 2^32 cannot pass the 128 MiB message limit.
- A `NameLost` or `NameAcquired` without a name is ignored.

Values:

- A variant is encoded by its own signature, so a decoded struct can be sent on.
- A variant stored from a dict or array keeps its signature.
- `Store` converts between integer types only when the value fits, and never between other
  kinds.

Calls and connections:

- `Close` returns once the connection's goroutines have ended.
- `DispatchInOrder` runs an interface's named methods one at a time in arrival order. Its
  `Lane.Run` puts a function between two calls.
- A call without a reply reports whether it was sent.
- `FlagAllowInteractiveAuthorization` reaches the service.
- A call to a path nothing is exported at is answered `UnknownObject`.
- Signals a full channel could not take arrive later, in order.
- Exporting from several goroutines is safe, and so is setting a property during a read.
- The Unix-descriptor negotiation and `BEGIN` go out in one write.

Finding the bus:

- Without `DBUS_SESSION_BUS_ADDRESS` the bus is `$XDG_RUNTIME_DIR/bus`, then
  `/run/user/<uid>/bus`. The environment is not changed.
- `dbus-launch` is never run; without a bus you get `ErrNoSessionBus`.

Cost:

- Messages are encoded once into a reused buffer and read through a 4 KiB one.
- Arrays of numbers decode in one read.
- Importing the package runs no code.

Sources:

- Only the Linux files are carried.
- `reflect.TypeFor`, `strings.SplitSeq` and other newer Go forms are applied.
