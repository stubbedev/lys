# Development

The flake provides every dev tool and the `lys-wm` the tests run against:

```sh
nix develop .#settings
```

## Recipes

| Recipe | What it does |
| --- | --- |
| `just docker [recipe]` | Run a recipe (default `check`) in a container away from the desktop session |
| `just check` | `vet`, `lint`, `no-fused`, `test`, `race`, `build`, in order |
| `just vet` | `go vet` |
| `just lint` | `just fmt-check` and `golangci-lint`'s lints |
| `just fmt-check` | Fail on a float product added unrounded (`ci/fusefix -check`) and on unformatted sources |
| `just fmt` | Round every float product before it is added (`ci/fusefix`), then format every Go source |
| `just no-fused` | Fail on float products fused into an FMA on arm64; `just fmt` rounds them |
| `just test` | The tests, including the end-to-end test against a headless lys-wm |
| `just race` | The tests under the race detector |
| `just build` | Compile-check every package |
| `just dist` | The release binary, into `dist/` |
| `just run [args]` | Run the app |

Run `just test`, `just race` and `just check` through `just docker`: the tests that
start a headless lys-wm run only there and in CI. A plain `go test ./...` is safe:
the end-to-end test skips without `LYS_TEST_HEADLESS`, which only the container
and CI set.

## Tests

- `internal/wmconfig` tests byte-level edits, with a fuzz target, and the override
  file's failure paths against a fake `lys-wm`: refused, read-only, a Home Manager
  config, a dangling link, changed during the check, reload failed.
- `internal/settings` tests the pages and rows offscreen, including that every
  control writes only what lys-shell or lys-wm accepts, and that no row falls back
  to a plain text editor unless it is on the free-form list.
- `e2e` starts a headless lys-wm in a private runtime directory, changes its
  config, reads the result back over IPC, and opens the real window on it.

## Nix

`just packages lys-settings` builds the package. `just checks settings-hm-module
settings-wrapper-vulkan` adds the Home Manager module check and the wrapper and
desktop-file check. The `lys-users` service changing accounts over D-Bus with
no AccountsService (`nix/users-vm.nix`) is a scenario of the shared NixOS VM
`just checks desktop-vms-system`. Repository-wide recipes, the Nix layout, CI and releases are in [Developing lys](/development/).
`nix fmt` formats Nix files with alejandra.

## Releases

lys-settings is released with every other lys app, under one version
([Releases](/install/#releases)).
