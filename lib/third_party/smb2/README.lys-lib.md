# github.com/cloudsoda/go-smb2

- **Upstream:** github.com/cloudsoda/go-smb2 v0.0.0-20261105190815-95be04a983b8, non-test
  sources
- **Licence:** BSD 2-Clause (`LICENSE`)
- **Used by:** `desktop/vfs/smbfs`, for Windows shares

## Differences from upstream

- No Kerberos: `krb5.go` is left out, and logins use NTLM.
- No security descriptors (`SecurityInfo`, `SetSecurityInfo`, `ReadDirPlus`), NTLM server,
  `deprecated.go` or generator of `ntstatus.go`.
- Importing the package runs no code: NTSTATUS messages are a switch, and patterns compile
  on first use.
- The `DEBUG` variable does not turn on logging to stderr.
