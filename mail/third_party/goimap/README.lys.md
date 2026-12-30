# github.com/emersion/go-imap/v2

- **Upstream:** github.com/emersion/go-imap/v2 v2.0.0-beta.10, non-test sources without
  `cmd`
- **Licence:** MIT (`LICENSE`)
- **Packages:** `goimap` (package `imap`), `imapclient`, `imapserver`,
  `imapserver/imapmemserver`
- **Used by:** the mail service's sync engine and its test server

## Differences from upstream

- `Enable` takes CONDSTORE and QRESYNC (RFC 7162).
- `SelectOptions.QResync` asks for what changed. `SelectData.Vanished` and
  `SelectData.Changed` hold the answer.
- An untagged `VANISHED` goes to `UnilateralDataHandler.Vanished` and lowers the mailbox's
  message count. It does not close the client.
- A literal in a FETCH is read into a buffer of its announced size, up to 64 MiB. One the
  connection cuts short is `io.ErrUnexpectedEOF`.
- `Options.DecodeText` replaces the `mime.WordDecoder` option, so one unreadable word does
  not spoil a field.
- The go-message header literals name their fields.
