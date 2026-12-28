# Starting it

The login screen starts `lys-wm` for you: pick the `lys-wm` session. This page is
for the other ways, and lists its options.

## Try it in a window

Inside another Wayland session, `lys-wm` opens as a window of that desktop:

```sh
lys-wm
```

It prints the display it listens on, for programs to open inside:

```
lys-wm: listening on wayland-2 and X display :1 with the nested backend
```

```sh
WAYLAND_DISPLAY=wayland-2 foot
```

## Start it from a console

```sh
lys-wm --systemd --holder
```

`--systemd` starts the user services of the session, such as the portals.
`--holder` lets the session [move to a new version](./upgrade) without logging
out. A login screen that needs a command takes the same one.

## Check a config

```sh
lys-wm --check-config
lys-wm --check-config --config ~/draft.yaml
```

It prints nothing and exits with 0 when the config is good.

## Run it in a virtual machine

Where the graphics card has no Vulkan driver, as on virtio-gpu without venus,
render on the CPU:

```sh
LYS_WM_RENDERER=lavapipe lys-wm --systemd --holder
```

## Options

| Flag | Effect |
| --- | --- |
| `--config <file>` | Config file; must exist. Default `$XDG_CONFIG_HOME/lys-wm/config.yaml`, else the built-in config |
| `--runtime <file>` | [Runtime overrides](/wm/config#runtime-overrides) merged over the config; must exist. Default `runtime.yaml` beside the config, if present |
| `--systemd` | Export the session environment to D-Bus activation and the systemd user manager, and run `lys-wm-session.target`; see [Session](/wm/config#session). Not for nested use |
| `--backend <name>` | `drm`, `nested` or `headless`. Default `nested` when `WAYLAND_DISPLAY` is set, else `drm` |
| `--renderer <name>` | `vulkan`, `lavapipe` or `soft`. Default `$LYS_WM_RENDERER`, else `vulkan` on `drm` and nested, `soft` on headless. `drm` takes `vulkan` or `lavapipe`; nested and headless take `vulkan` or `soft`, and refuse any other name with the list they take. Pass `lavapipe` (or set `LYS_WM_RENDERER=lavapipe`) on `drm` where the GPU has no Vulkan driver, as in VMs on virtio-gpu without venus: Vulkan then renders on the CPU into buffers the card allocates, which needs read and write access to `/dev/udmabuf` |
| `--holder` | Run under a holder process so the session can be [upgraded in place](./upgrade) |
| `--check-config` | Load the config and runtime overrides as a reload would and exit; status 0 and no output when accepted |
| `--effective-config` | Print every key set, with the layer, file and line it comes from, as JSON, and exit |
| `--default-config` | Print the built-in config and exit |
| `--config-schema` | Print the config's JSON schema and exit |
| `--frame-trace <file>` | Record every frame's timing as JSON lines; see [Frame pacing](/wm/frame-pacing) |
| `--frame-trace-allocs` | Also count each frame's allocations in the trace, which stops the world twice per frame |
| `--cpu-profile <file>` | Write a Go CPU profile while running |

`lys-wm` logs to standard error, and `LYS_WM_DEBUG=wire` adds a trace of the
Wayland messages. [Session](/wm/config#session) says what `--systemd` does step
by step.
