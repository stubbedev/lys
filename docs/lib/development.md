# Development

Enter the dev shell and run the gates:

```sh
nix develop .#lib
just gates
```

| Recipe | Runs |
| --- | --- |
| `just gates` | Every gate: `fmt-check`, `check`, `race`, `gpu`, `headless` |
| `just fmt` | Rounds float products, then formats Go sources |
| `just gpu` | GPU tests on lavapipe |
| `just gpu-host` | GPU tests on this computer's GPU |
| `just headless` | Capture and virtual input tests in a private headless sway |
| `just docker [recipe]` | A recipe in a container without your display or session bus |
| `just generate` | Rebuilds shaders, Wayland bindings and keysym tables |
| `just goldens` | Rewrites render goldens; review the diff |

On Intel GPUs, run `ANV_DEBUG=video-decode just gpu-host`, or the decode tests skip.
Repository-wide recipes, CI and releases are in [Developing lys](/development/).

## Determinism

Rendering gives the same bits on every architecture, so one golden serves all.

```go
y := float64(a*b) + c
s := gomath.Sin(x)
```

- Convert a product before adding to it. `just fmt` writes the conversions.
- Use [gomath](/lib/third-party/gomath) in place of `math` for trigonometry, exponentials,
  logarithms and powers.

## No work at import

Importing a package runs no code: build tables on first use, not in `init` or a
package-level variable. A test holds a package to it:

```go
func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }
```

## Test support

Isolate a package whose tests build applications, dial a bus or open a display:

```go
func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
```

| Package | Purpose |
| --- | --- |
| `golden` | Compares pixels with committed PNGs; `UPDATE_GOLDEN=1` rewrites them |
| `gputest` | Picks the Vulkan driver from `LYS_TEST_GPU`: `lavapipe` or `host` |
| `wltest` | Wayland clients on a private compositor; those tests need `LYS_TEST_HEADLESS` |
| `testhome` | A scratch home and no session but the test's own |
| `dbustest` | Private `dbus-daemon`s |
| `pipewire/pwtest`, `eis/eistest` | A private PipeWire daemon; a libei client |
| `pulse/pulsetest`, `logind/logindtest`, `polkit/polkittest`, `fdnotify/fdnotifytest` | Fake services |
| `dav/davtest`, `gtasks/gtaskstest`, `msgraph/graphtest`, `itemsync/itemsynctest` | Servers in memory |
| `peercred/peercredtest`, `sockdir` | A socket peer in another process; a short directory for sockets |
| `timerfd/timerfdtest`, `wallclock/wallclocktest` | A suspend; a zone change |
