# Development

The flake's dev shell (`nix develop .#splash`) provides Go, gopls,
golangci-lint, delve, just, git, gh and the tools of `ci/tools`, with
`CGO_ENABLED=0` and `GOTOOLCHAIN=local`.

## Layout

Paths are under `splash/` in the repository.

| Path | Contents |
| --- | --- |
| `cmd/lys-splash` | Role selection; starts the daemon or the client |
| `internal/protocol` | plymouthd's socket protocol: request and response codec |
| `internal/server` | Daemon side of the socket: peer credentials, deferred answers |
| `internal/client` | The plymouth command line |
| `internal/daemon` | Splash lifecycle from boot to quit, modes, boot duration |
| `internal/theme` | `theme.yaml` validation (defaults from `desktop/tokens`), frame rendering with damage, fades |
| `internal/kms` | Outputs on two dumb buffers per card: mode and scale, rotation, paced damage-limited flips, uevents |
| `internal/console` | Virtual terminal, captured console output, text fallback |
| `internal/key` | Terminal bytes decoded into keys |
| `internal/keymap` | Console keymap from `vconsole.conf` or `default/keyboard` |
| `internal/ask` | Prompt queue, typed text, cached passwords, keystroke watches |
| `internal/kmsg` | Log handler writing to `/dev/kmsg` for the detached daemon |
| `internal/asynclog` | Log handler that never blocks the caller |
| `units/` | systemd units with `@placeholders@` filled in by the package |
| `initramfs-tools/` | Hook and scripts for Ubuntu and Debian |
| `nix/` | Package, NixOS module, dev shell, checks |

## Recipes

| Recipe | Effect |
| --- | --- |
| `just check` | All gates in order: vet, lint, no-fused, test, build |
| `just vet` | `go vet ./...` |
| `just lint` | `just fmt-check`, then `golangci-lint run` with `.golangci.yml` |
| `just fmt-check` | Fails on a float product added unrounded (`ci/fusefix -check`), on formatters that differ from the other components' (`ci/formatters`) and on unformatted sources (`golangci-lint fmt --diff`) |
| `just no-fused` | Fails on float products fused into FMA, which round differently from amd64; `just fmt` rounds them |
| `just test` | `go test -shuffle=on ./...` |
| `just build` | Compile-checks every package |
| `just fmt` | Rounds every float product before it is added (`ci/fusefix`), then `golangci-lint fmt` (gofumpt and gci, `.golangci.yml`) |
| `just plymouth-client` | Runs the `plymouth-client` check |
| `just initramfs-tools [compat]` | Builds an initramfs-tools image from the compat output in a pinned Ubuntu container with no network (`ubuntu:noble-20261120.1` by digest, its packages pinned .debs from snapshot.ubuntu.com, both fetched by Nix through `checks.splash-initramfs-tools-ubuntu`) and checks it holds the binary, links and scripts in order; needs Docker. Each step prints a line as it starts and fails by name when it outlasts its bound (`splash/scripts/initramfs-tools-image.sh`). It does not boot the image |
| `just initramfs-tools-no-hook` | Runs `initramfs-tools` on a compat output without Splash's initramfs-tools hook and passes only if it fails naming `usr/bin/lys-splash`; needs Docker |
| `just initramfs-tools-checks` | Runs both of the above at once, as CI does |
| `just initramfs-tools-pin <tag> <snapshot>` | Regenerates `splash/nix/initramfs-tools-ubuntu.json`: the image of that tag by digest and the .debs its packages need from that snapshot |

## Nix

- `just packages lys-splash`: the package (`nix/package.nix`), outputs `out` and `compat`.
- `nix fmt`: alejandra.
- `just checks splash-<name>` runs each of these, from the repository root. Repository-wide recipes, the Nix layout, CI and releases are in [Developing lys](/development/).

| Check | Tests |
| --- | --- |
| `package` | Builds the package and runs the unit tests |
| `plymouth-client` | nixpkgs' `plymouth` client against the server |
| `units` | Every unit conflicts with its Plymouth unit; units and initramfs-tools script agree on a table of kernel command lines |
| `module` | Evaluates the NixOS module and finds the splash in the initrd |
| `vms-greeter` | VMs on virtio-gpu, without a display and on vkms, booted at once, their scenarios in turn, each failure naming its scenario: `boot`, a boot through the module on virtio-gpu and with no display; `greeter`, hand-over to Login's greeter on `lys-wm`, checking every screen dump: the splash fades its group out, and the greeter's first frame holds the logo exactly where the splash left it while its screen fades in, then a login into a `lys-wm` session, checking every flip `scanout-watch` reads off the primary plane across both hand-overs: never dark, never black, never the kernel's console, and from the greeter's last frame to the desktop's a monotonic blend of the two with frames between, and the journal's steps from the splash's `deactivate` to the session's compositor, in order and each PAM open and teardown within its bound; `autologin`, a boot into a session without a greeter, the greeter after its logout, and a reboot in which the framebuffer console had not taken over yet; on one vkms VM with two outputs, one turned, `kms`, the kms package's real-card test as root, then `greeter-outputs`, hand-over to the greeter with both outputs lit by the splash and both taken by the greeter, then `journal`, reading the guest's whole journal through a slowly drained VM shell |
| `vms-luks` | An OVMF VM, `e2e`, the full path, each stage failing by name: OVMF and simpledrm, virtio-gpu, a LUKS root and a second LUKS disk unlocked by one passphrase at the splash, switch root, the plymouth client, hand-over to the greeter, the reboot splash |
| `vms-luks-headless` | A display-less OVMF VM, `e2e-headless`, typing its LUKS passphrase at the text fallback |
| `vms-firmware` | An OVMF VM: `kms-switch`, the splash on simpledrm, then on the native driver as it takes over, then `daemon`, the daemon on virtio-gpu with the plymouth client and systemd's password agent, then detached as `plymouthd` logging to the journal |

The grid, the lys logo, the BGRT logo's placement and the record of the last
frame are `desktop/splashframe`, outside the splash, because Login's greeter
computes its first frame from them too.

virtio-gpu and vkms have no Vulkan driver, so `nix/greeter.nix` sets
`LYS_WM_RENDERER=lavapipe` in the session variables, which reach the greeter's
`lys-wm` through PAM: it renders with Vulkan on lavapipe instead of stopping.

Expected frames live in `internal/theme/testdata/golden`; this manual's
pictures of the splash are those files.
