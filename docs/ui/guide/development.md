# Development

```sh
nix develop .#ui      # Go, golangci-lint, just and sway
just gates ui         # vet, lint, tests, build and race suite, as CI runs them
just ui::demo         # the showcase window
```

Recipes run from anywhere with `just ui::<recipe>`, or in `ui/` as
`just <recipe>`:

| Recipe | Does |
| --- | --- |
| `fmt` | formats the sources |
| `gallery` | opens every widget in one window |
| `goldens` | rewrites the golden pictures after a visual change; review the diff |
| `gpu` | draws the goldens on the GPU renderer, with Mesa's CPU driver |
| `atspi`, `atspi-verify` | the accessibility bridge, on a private bus |
| `headless` | the suite that drives real windows in a private sway |
| `bench` | the benchmarks |
| `demos-package` | the demos as Nix builds them |
| `docshots` | screenshots for the [widgets page](../widgets) |
| `docker <recipe>` | a recipe in a container that cannot reach your desktop |

`just checks shell-hyprland-vms` runs the headless suite on Hyprland, in a
virtual machine (needs KVM).

## Packages

| Directory | Holds |
| --- | --- |
| `app` | session, windows, loop, dialogs, desktop services |
| `component` | the component framework |
| `ui` | typed builders, generated from `widget` with `go generate ./ui` |
| `widget` | the widgets, theme and CSS layer |
| `internal/style` | the CSS parser and cascade |
| `internal/wlsession` | the Wayland session |
| `internal/atspi` | the accessibility bridge |
| `internal/headlesstest` | the compositor suite |

## Writing tests

- A package whose tests build applications calls `testhome.Run` from
  `TestMain`, which hides your session, buses and display.
- Start a bus, compositor or sound server with `dbustest`, `wltest` or
  `pulsetest`.
- In package `app`, build applications with `NewTestApplication`.
- The GPU renderer opens `libvulkan` at run time; without it windows draw on
  the CPU.
