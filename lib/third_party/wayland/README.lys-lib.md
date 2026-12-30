# github.com/neurlang/wayland

- **Upstream:** github.com/neurlang/wayland at ee95389, with its tests: `wl`, `os`, `xdg`,
  `wlclient`, `unstable/text-input-v3`, `unstable/xdg-decoration-v1` and
  `cmd/wayland-scanner`
- **Licence:** MIT (`LICENSE`)
- **Used by:** `capture`, `vinput`, `wlr` and the other Wayland code

## Regenerating

The protocol XML is in `lib/protocols`. After a change to it or to the scanner, run:

```sh
just in lib generate
```

`wl/wayland.xml.go` has hand edits for `wl_callback`; merge them into a newly generated
file.

## Differences from upstream

Objects:

- A destructor request unregisters its proxy, as `wl_proxy_destroy` does.
- `delete_id` forgets objects the server destroyed.
- An event in flight for a destroyed object is ignored.
- Proxies made every frame are reused: `Reusable`, and the scanner's `-reuse`. Do not use a
  proxy once it is destroyed.

Requests:

- Requests that only set state wait in a buffer until one that depends on them
  (`CommitDeferred`). `SetBuffered` makes every request wait for `Flush`.
- Writing never blocks. `Backlog` and `WaitWritable` tell of a slow compositor, and past
  `maxBacklog` the connection ends with `ErrContextBacklogFull`.
- The first request that fails ends the connection, and `Err` returns its error. Request
  methods return no error.
- `CheckStrings` and `ClipString` bound strings to what a request can carry.
- A `[]int32` argument states its length in bytes.
- `Request`, `BytePool` and `sockFD` are removed.

Events:

- `SetReadDeadline` wakes a loop parked in `Run`, which reports `ErrContextRunTimeout`.
- `WaitReadable` waits for data without holding a lock.
- Reading, dispatching and frame callbacks allocate nothing.

Other:

- Importing `wl` runs no code.
- `wlclient` exports the names of the globals it binds.
- Only the Linux files are carried.
- `os.Mmap` and `os.Munmap` are removed; use `github.com/stubbedev/memory-go`.
- Import paths are this module's.
