# Development

How to build and test the agent. [Developing lys](/development/) covers what every
component shares.

```sh
nix develop .#polkit
go build ./polkit/cmd/lys-polkit
just in polkit test              # needs no polkitd, logind or Shell: the tests bring fakes
just gates polkit                # what CI runs
just packages lys-polkit         # the package, with its user unit
just checks polkit-hm-module     # the home-manager module
just checks desktop-vms-system   # pkexec against a real polkitd in a VM, x86_64 only
```

| Under `polkit/` | Holds |
| --- | --- |
| `cmd/lys-polkit` | The program and its options |
| `internal/agent` | Requests: one at a time, from polkitd to the dialog and back |
| `internal/helper` | polkit's setuid helper, over its socket or started directly |
| `internal/polkit`, `internal/tracker` | The calls to polkitd; what is still allowed |
| `retained` | The client for the [D-Bus interface](/polkit/guide/configuration#d-bus), for other Go programs |

Tested against polkit 127.
