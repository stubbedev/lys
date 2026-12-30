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

After a `go.mod` change, or the first import of a package of another module, run
`just vendor-hash` at the repository root.

## Tests define behavior

Every feature and every bug fix lands with tests, in `_test.go` files next to the code:

- **positive:** the behavior holds when it should;
- **negative:** it does not hold when it should not, and the failure is the defined one.

A fix without a test that fails before it is not a fix. Revert the change and watch the test
fail.

| To test | Use |
| --- | --- |
| A contract between processes | The real binary, as `cmd/lys-shell/launcher_session_test.go` |
| A D-Bus service | A private bus of `lib/dbustest` |
| The portal | The real frontend, as `portal/frontend_test.go` |
| Help, errors and completions of the command line | The goldens in `cmd/lys-shell/testdata/cli`, edited in the same commit |

A package whose tests dial a bus, connect to a compositor or a sound server,
or build applications runs them away from the session of whoever runs them,
with both halves of `lib/testhome` (a `testhome_test.go`, or the
package's `main_test.go`):

```go
func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
```

Every test starts the bus, compositor and sound server it needs.
