# Development

## Gates

`nix develop .#lib` enters the dev shell; `just` lists recipes. Repository-wide recipes, the Nix layout, CI and releases are in [Developing lys](/development/).
`just gates` runs the gates:

| Recipe | Runs |
| --- | --- |
| `just fmt-check` | Formatting check: every float product rounded before it is added (`ci/fusefix`), gofumpt, gci |
| `just check` | `vet`, `lint`, `no-fused`, `test`, `build` |
| `just race` | Tests under the race detector |
| `just gpu` | GPU tests on lavapipe |
| `just headless` | Capture and virtual input tests against a private headless sway |

Other recipes:

| Recipe | Runs |
| --- | --- |
| `just fmt` | Round float products before they are added, then format Go sources |
| `just gpu-host` | Every GPU path on the host's GPU under the validation layer, including the encoder and dmabuf capture |
| `just docker [recipe] [memory]` | A recipe (default `gates`, memory `10g`) in a container with the dev shell's store paths, the checkout, GPU render nodes and host drivers, but no display, session bus or runtime dir |
| `just generate` | Rebuild shaders, Wayland bindings and keysym tables |
| `just goldens` | Rewrite render goldens (`UPDATE_GOLDEN=1`) |
| `just svg-refs` | Rasterize SVG references with rsvg-convert |
| `just bench` | Benchmarks |
| `just test-env`, `just test-env-stop` | Start or stop the headless sway test session |

On Intel GPUs Mesa's ANV driver exposes Vulkan Video decoding only with
`ANV_DEBUG=video-decode` (Mesa 26.2.5): run `ANV_DEBUG=video-decode just
gpu-host` there, or the decode tests skip for want of a decoding device.

`nix fmt` formats Nix files with alejandra.

## Determinism

Rendering, typesetting, animation and styling produce identical bits on every
architecture, so one golden serves all. Two rules enforce this:

- Go may fuse `x*y + z` into an FMA (arm64 does, amd64 does not). Write
  `float64(x*y) + z` wherever a product, or a division by a constant power of
  two, feeds an addition or subtraction, including across statements.
  `just fmt` writes these conversions (`ci/fusefix`) and `just fmt-check`
  fails where one is missing, on any architecture. `just no-fused` compiles
  for arm64 and fails on any FMA instruction; it stays a gate for the fusions
  the fixer does not follow, such as a product passed to an inlined call or
  kept in a struct field.
- Use [gomath](/lib/third-party/gomath) for trigonometry, exponentials, logarithms,
  `Pow`, `Cbrt`, `Hypot`, `Erf` and `Erfc`. The linter rejects `math`'s versions
  outside tests.

## No work at import

Importing a package runs no code: a program pays for what it uses, not for what
it links. A package that lys-ui links, vendored copies included, carries

```go
func TestImportingCostsNothing(t *testing.T) { testbuild.RequireNoInit(t) }
```

which fails when the package, or a test file in it, has an init function or a
package-level variable the compiler cannot lay out statically: a map, a call
(`regexp.MustCompile`, `fmt.Errorf`, `reflect.TypeFor`, `maphash.MakeSeed`), a
computed table, a slice of another variable. Write a switch or a static array
in place of a small map, a constant in place of a computed one (with a test
holding it to its formula), and build the rest on first use behind a
`sync.Once` in a struct beside its value.

## Test support

Importable by the tests of every lys component.

| Package | Purpose |
| --- | --- |
| `golden` | Compares pixels against committed PNG goldens, exact by default. A missing golden fails. `Reference` compares against another renderer's output within a `Tolerance`. `UPDATE_GOLDEN=1` rewrites goldens |
| `gputest` | Selects the GPU tests' Vulkan driver from `LYS_TEST_GPU`: `lavapipe` for Mesa's CPU driver, `host` for the host's GPU (failing, with the devices it found, when the loader offers only CPU devices); any other value is an error; unset runs where a device exists and skips elsewhere. `Compare` holds a GPU frame to the CPU's within a `Bound`: a base and one level per over-blend `render.Blends` counts at each pixel ([parity](/lib/rendering#parity-with-the-cpu)) |
| `wltest` | Private runtime dir, loopback display for wire-level tests, fake linux-dmabuf feedback, and a client that shows solid-colour surfaces on the headless compositor. `Headless` and `Compositor` skip a test that starts a compositor unless `LYS_TEST_HEADLESS` is set, `Require` one that joins a booted session unless `LYS_TEST_SESSION` names it |
| `pipewire/pwtest` | Private PipeWire daemon and libpipewire reference consumers |
| `eis/eistest` | libei reference client for EIS servers |
| `dbustest` | Private `dbus-daemon`s configured from a generated file; needs only `dbus-daemon` on `PATH`. `NewPipe` is a descriptor to send whose `RequireEveryCopyClosed` fails the test while any copy the bus handed out is still open |
| `pulse/pulsetest` | A fake PulseAudio server speaking the native protocol, with scriptable devices, streams and failures; a client's own streams go with its connection |
| `logind/logindtest` | A fake systemd-logind on a `dbustest` bus that records every call and emits logind's signals; its helpers report with `t.Errorf`, so hooks on other goroutines may call them |
| `fdnotify/fdnotifytest` | A fake notification daemon on a `dbustest` bus: it plays the signals a user's presses would cause, also ones about another notification, from another peer or malformed, and records what it was asked |
| `polkit/polkittest` | A fake polkitd Authority on a `dbustest` bus: scripted or held authorization checks, agent registrations, actions and temporary authorizations, every check and cancel recorded |
| `dav/davtest` | A CalDAV and CardDAV server in memory, which loses answers, forgets its sync tokens, rewrites or refuses what it is sent, and changes items under its client |
| `gtasks/gtaskstest` | A Google Tasks service in memory, which fails as `davtest` does and forgets what was deleted |
| `itemsync/itemsynctest` | A store and a server in memory for `itemsync`, `ConformStore` for a store, and `Orders`, which plays two changes and a crash at every point of a sync |
| `peercred/peercredtest` | A socket peer that is another process, with its own pid and lifetime: the test binary run again through `Run` in the package's `TestMain`, or `Main` inside `testhome.Main` |
| `timerfd/timerfdtest` | `Sleep` takes the kernel through a suspend and resume of its core, for a test of a clock in a VM |
| `wallclock/wallclocktest` | `SetZone` replaces a zone file the way timedated does, with a fixed zone of a given name and offset, for a `wallclock.SystemClock` watching it |
| `sockdir` | A directory short enough for Unix socket paths (`sun_path` is 108 bytes) |
| `testhome` | Runs a test binary against a scratch home and no session but its own: `Run` (or `Main`) in `TestMain` moves `HOME` and the XDG per-user directories, unsets the variables that advertise a compositor, display or media server, and pins the session bus, the system bus and the sound server to sockets only a test's own fake serves, keeping the go command's caches and a recipe's session (`LYS_TEST_SESSION`). `RequireNoHostSession`, called from one test per package, fails where a host endpoint is still within reach |

A package whose tests build applications, dial a bus or connect to a display
isolates itself with both halves:

```go
func TestMain(m *testing.M) { testhome.Run(m) }

func TestTheTestsReachNoHostSession(t *testing.T) { testhome.RequireNoHostSession(t) }
```

A test that needs a bus starts its own (`dbustest`) and points the process at it
(`UseAsSessionBus`, `UseAsSystemBus`). A test binary an isolated test starts
again, as a helper or as the program under test, keeps the environment its
parent gave it.

A recipe that boots a session for the tests, a headless compositor or a VM's
login, exports `LYS_TEST_SESSION` with that session's runtime directory.
`Main` then leaves the session in place, and the guard holds the runtime
directory, the buses, the sound server and the display to exactly that
directory or the test home, wherever it lies; a session bus the recipe did not
name is pinned to an absent socket. Without the variable a session in
`/run/user/<uid>` is the host's and fails the guard.
