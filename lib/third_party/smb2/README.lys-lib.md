# github.com/cloudsoda/go-smb2 v0.0.0-20261105190815-95be04a983b8, patched for lys

A copy of github.com/cloudsoda/go-smb2 at 95be04a983b8 (BSD 2-Clause,
LICENSE), its non-test sources only, imported as
`github.com/stubbedev/lys/lib/third_party/smb2`. `desktop/vfs/smbfs` reaches
Windows shares through it.

## Patches

These are lys integration choices, not bug fixes: every program that opens
files links this package, and paid for its initialisation at each start,
whether or not it ever met a Windows share.

### No Kerberos

`krb5.go` is left out. `smbfs` logs in through NTLM, and gokrb5 brought in
`encoding/gob`, which allocates 200 KB before main.

### Nothing is built at init

- `internal/erref/ntstatus.go`: the messages of the NTSTATUS codes are a
  switch instead of a map of 1,791 entries (110 KB).
- `errors.go`: `ErrRequestNotAccepted` holds its message instead of looking it
  up.
- `path.go`, `filepath.go`: the two patterns are compiled on first use, through
  `lib/lazy`.
- `smb2.go`: what upstream logs to stderr when `DEBUG` is set, a variable
  other programs share, is dropped.

Pinned by `init_test.go` here, and by `init_test.go` and `ntstatus_test.go` in
`internal/erref`.

### Only what is used

Left out: security descriptors (`SecurityInfo`, `SetSecurityInfo`,
`ReadDirPlus` and the compound queries behind it), and with them
github.com/cloudsoda/sddl; the NTLM server; `deprecated.go`; the generator of
`ntstatus.go`. `conn.go` keeps upstream's `sendCompound`, which nothing here
calls now, to stay easy to compare.

## Upstream status

Not offered upstream: Kerberos and security descriptors are features of it.
