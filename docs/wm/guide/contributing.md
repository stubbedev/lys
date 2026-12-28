# Development

How to build and test the window manager. [How the repository is
built](/development/) covers what every part shares.

[`AGENTS.md`](https://github.com/stubbedev/lys/blob/main/wm/AGENTS.md)
describes how work is picked and landed; [Architecture](/wm/architecture) the
design every change builds on. Work is tracked in the
[issues](https://github.com/stubbedev/lys/issues), grouped by
[milestone](https://github.com/stubbedev/lys/milestones).

## Development environment

```sh
nix develop    # or direnv: use flake
```

The dev shell (`nix/shell.nix`) provides the Go toolchain, gopls,
golangci-lint, govulncheck and just, with `CGO_ENABLED=0` and
`GOTOOLCHAIN=local`.

## Gates

From the repository root:

```sh
just wm::docker gates    # format, vet, lint, tests, build, govulncheck, race detector, pacing gate
just packages lys-wm     # the package, with its tests
```

Tests run in a container (`just wm::docker <recipe>`) or a NixOS VM, never
against the host's desktop session. `just --list wm` shows every recipe.

## Flake checks

```sh
just checks wm-module        # evaluate the NixOS module
just checks wm-vms-desktop   # the module in a VM on the drm backend (needs KVM)
```

The other `wm-vms-*` checks cover several GPUs, vkms, everyday clients, screen
sharing and the tests that need a seat. The XEmbed tray is driven beside `lys-shell`
in `desktop-vms-session`: a GtkStatusIcon shown, clicked and removed through its
tray. [`ci.yml`](https://github.com/stubbedev/lys/blob/main/.github/workflows/ci.yml)
runs them. [Frame pacing](/wm/frame-pacing) covers `lys-wm-pace` and its gate.

## This site

The window manager's pages are the `docs/wm/` section of the
[lys manual](/), built from the repository's `docs/` directory.
[Actions](/wm/actions) is generated from `wm.Actions`: edit the action
summaries in `wm/internal/wm/actionparse.go` and run
`go test ./wm/internal/wm -update` from the repository root.

```sh
cd docs
npm ci
npm run dev
```
