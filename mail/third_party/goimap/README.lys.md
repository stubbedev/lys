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
- `imapclient/enable.go`: `Enable` takes CONDSTORE and QRESYNC, whose
  responses the client parses.
- `select.go`, `imapclient/select.go`: `SelectOptions.QResync` sends
  `(QRESYNC (uidvalidity modseq [known-uids]))` (RFC 7162 section 3.2.5).
  The `VANISHED (EARLIER)` that answers it lands in `SelectData.Vanished`,
  and the FETCH of each message changed since the modseq (routed there
  by `imapclient/fetch.go`) in `SelectData.Changed`.
- `imapclient/client.go`, `handleVanished` in `imapclient/select.go`: an
  untagged `VANISHED` is parsed, not an unsupported response that closes
  the client. Outside a QRESYNC selection it goes to the new
  `UnilateralDataHandler.Vanished`, and the selected mailbox's message
  count drops by the UIDs it names.
- `readLiteral` in `imapclient/fetch.go`: a FETCH literal is read into a
  buffer of the size it announces, up to 64 MiB on the server's word, and
  one the connection ends inside is `io.ErrUnexpectedEOF`, not a shorter
  literal. `fetchLiteralReader` keeps returning its first error, since the
  read goroutine has the connection's buffer from then on. Pinned by
  `imapclient/lys_literal_test.go`, the second under the race detector.
- `Options.DecodeText` in `imapclient/client.go`, in place of a
  `mime.WordDecoder`: that one gives a field up at the first word it cannot
  read, and lys-mail reads the others.

QRESYNC is pinned by `imapclient/lys_qresync_test.go` and, end to end against the
test server, by lys-mail's
`TestAQResyncResyncTakesExpungesAndFlagsFromTheSelectAlone`.
