# Development

How to build and test the window manager. [Developing lys](/development/) covers
what every component shares, and
[`wm/AGENTS.md`](https://github.com/stubbedev/lys/blob/main/wm/AGENTS.md) the
rules for changes.

```sh
nix develop .#wm
go run ./wm/cmd/lys-wm         # a window of your Wayland session
just wm::docker gates          # vet, lint, tests, race suite, pacing gate
just wm::docker hardware       # the GPU tests, on the GPU of this machine
just checks wm-vms-desktop     # the NixOS module in a VM, which needs KVM
```

## Packages

| Under `wm/` | Holds |
| --- | --- |
| `cmd/lys-wm`, `cmd/lys-wm-pace` | The compositor; the frame pacing measurement |
| `internal/compositor` | Outputs, input and drawing, joined to the layout |
| `internal/wm`, `anim`, `binds`, `config` | Layout, animation, keys and config, without I/O |
| `internal/server`, `wire`, `protocol` | Wayland connections and the generated bindings |
| `internal/backend`, `render`, `gpu` | DRM, nested and headless outputs; Vulkan and software drawing |
| `internal/session`, `xwayland`, `ipc` | logind and libinput; X11 programs; the socket |
| `internal/harness` | Tests against a running headless compositor |

[Actions](/wm/actions) is generated: edit `wm/internal/wm/actionparse.go`, then
run `go test ./wm/internal/wm -update`.

## Measure frame pacing {#frame-pacing}

`lys-wm-pace` plays every animation and reports how each frame reached the screen:

```sh
just wm::docker pace                                   # headless, on the GPU
just wm::pace drm vulkan 30 "-scenarios move,genie"    # from a text console
```

Times are p50, p95, p99 and worst, in milliseconds. `late` frames missed the
vblank they aimed at, `skipped` counts the vblanks lost, `dropped` frames never
showed.

`just wm::pace-gate` compares counts of work, never times, with
`cmd/lys-wm-pace/baseline.json`. After a change that is meant to cost more, run
`just wm::pace-baseline-software` and `just wm::docker pace-baseline`.

`lys-wm --frame-trace <file>` records the same data from a session: a JSON header,
then one line per frame.
