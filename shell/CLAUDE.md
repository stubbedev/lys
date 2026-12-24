# CLAUDE.md

## Build and test

The nix dev shell pins the Go toolchain `go.mod` names and carries the lint
stack, fonts, and the sway, dbus, pipewire and xdg-desktop-portal the tests
start private instances of:

```sh
nix develop .#shell -c just shell::dist   # pure-Go binaries (no cgo) into shell/dist/
just in shell test          # go test ./...
just in shell vet           # go vet ./...
just in shell lint          # golangci-lint fmt --diff + golangci-lint run
just in shell check         # vet + lint + test + race + dist, run before every commit
just shell::docker check    # any recipe in the dev shell inside a container, away from the desktop session
just shell::hyprland-vms    # the shell, then lys-ui's suite, on Hyprland in one NixOS VM boot (KVM)
just shell::lys-wm-vm       # the shell on lys-wm in a NixOS VM (KVM): desktop-vms-session
just shell::clockwatch-vm   # on a real kernel in the shared system VM (KVM): the clock-jump watcher over clock steps and a suspend, and a lib/timerfd deadline that passes in a suspend
```

After a `go.mod` change, or the first import of a module package nothing
imported before (only imported packages are vendored), refresh the one
`vendorHash` with `just vendor-hash` at the repository root.

## Tests define behavior

Every feature and every bug fix lands with tests, and each behavior gets both
assertions:

- **positive** — the behavior holds when it should (the session stays open, the
  flag is parsed, the row is emitted).
- **negative** — it does *not* hold when it should not, and the failure mode is
  the defined one (the socket closes only on exit, a bad value errors instead of
  silently defaulting, the ignored flag is ignored).

A fix without a test that fails before it is not a fix. Prove the test catches
the regression by reverting the change and watching it fail.

Tests live in `_test.go` files next to the code they cover. Contracts across
processes run the real binary or a private bus (see
`cmd/lys-shell/launcher_session_test.go` for the launcher socket lifetime,
`lib/dbustest` for private session buses, and `portal/frontend_test.go`
for the real xdg-desktop-portal frontend in front of the backend). The CLI's
help, errors and completions are pinned byte for byte by the goldens under
`cmd/lys-shell/testdata/cli`; a deliberate CLI change edits them in the same
commit.

A package whose tests dial a bus, connect to a compositor or a sound server,
or build applications runs them away from the session of whoever runs them,
with both halves of `lib/testhome` (a `testhome_test.go`, or the
package's `main_test.go`):

```go
func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
```

A test binary an isolated test starts again keeps the environment its parent
gave it. A recipe that boots a session for the tests names it with
`LYS_TEST_SESSION=<its runtime directory>`; none here does: every test starts
the bus, compositor and sound server it needs.
