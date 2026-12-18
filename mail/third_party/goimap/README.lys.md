# github.com/emersion/go-imap/v2 v2.0.0-beta.10, patched for lys-mail

A copy of github.com/emersion/go-imap/v2 v2.0.0-beta.10 (MIT, LICENSE):
its non-test sources, without `cmd`, carried as packages of the lys
module and imported as `github.com/stubbedev/lys/mail/third_party/goimap`
(package `imap`), `.../goimap/imapclient`, `.../goimap/imapserver` and
`.../goimap/imapserver/imapmemserver`. lys-mail's sync engine, its test
server and the D-Bus service use it through this copy.

## Why a copy

lys-mail needs QRESYNC (RFC 7162) to learn a folder's expunges from the
server, and beta.10 cannot speak it: `Enable` refuses the extension,
`SelectOptions` has no way to name it, and an untagged `VANISHED` closes
the client. None of it can be added from outside the package (#958).

## Patches

Drop the copy once upstream carries every change below.

- `imapserver/message.go`, `imapserver/imapmemserver/message.go`: the
  go-message header literals name their field, as go vet asks.
