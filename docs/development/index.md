# Developing lys

lys is one Go module, `github.com/stubbedev/lys`. Each component has its own
directory with a justfile, Nix modules and a lint config. You need
[Nix](https://nixos.org/download/) with flakes; it brings Go and every other tool.

```sh
git clone https://github.com/stubbedev/lys
cd lys
nix develop                 # the tools of the whole repository
just --list --list-submodules
```

## Build and run

```sh
nix develop .#files          # the shell of one component
go build ./files/cmd/lys-files
just packages lys-files      # its Nix package, as it is shipped
```

Binaries build with `CGO_ENABLED=0`.

## Test a change

```sh
just affected                # the components your change touches
just gates files             # their vet, lint, tests, build and race suite
just in files test           # one recipe, in the component's dev shell
```

Run a few tests only:

```sh
LYS_TEST_PACKAGES=./internal/harness LYS_TEST_RUN=Cursor just wm::docker test
```

| Variable | Effect |
| --- | --- |
| `LYS_TEST_PACKAGES` | Packages to test, `./...` by default |
| `LYS_TEST_RUN` | Pattern for `go test -run` |
| `LYS_TEST_SKIP` | Pattern for `go test -skip` |
| `LYS_TEST_ARGS` | Flags in place of `-shuffle=on` |

`just gates` also takes one part or one kind of gate: `wm/2`, `lib:race`,
`ui/3:gates`.

### Tests that open windows

Tests that start a compositor, a bus or a session are skipped on your desktop.
Run them in a container or a virtual machine:

| Command | Runs |
| --- | --- |
| `just wm::docker test` | A component's recipe in a container |
| `just checks login-vms-greeter` | One Nix check, named `<component>-<check>` |
| `just vm-checks <check>...` | Several VM checks, one after another |
| `just session::docker` | The apps together in one session |

In a new test, start the compositor through `wltest.Headless` or
`wltest.Compositor`.

### Before you push

| You changed | Run |
| --- | --- |
| Go code | `just gates <component>...` |
| Imports, embedded files or the set of packages | `just go-packages` |
| `go.mod` | `just vendor-hash`, then `just repository-check` |
| The flake, `nix/` or `ci/` | `just repository-check` and `just outputs-check x86_64-linux` |
| A program lys starts | `ci/exec-allowlist.json`, then `just repository-check` |

## Format

```sh
just files::fmt              # Go
nix fmt                      # Nix
```

## Generated files

| Command | Writes |
| --- | --- |
| `just go-packages` | `nix/go-packages.json` |
| `just vendor-hash` | The vendor hashes in `nix/` |
| `just ctl::reference` | The [CLI reference](/ctl/reference/) and the [MCP tools](/mcp/tools) |
| `just issue-forms` | The issue forms and the labeler's map |
| `just app-icons` | The icons of the apps |
| `just update` | Every Go dependency, then the vendor hashes |

## This manual

```sh
cd docs
npm ci
npm run dev                  # the site with live reload
```

Take the pictures again after an app's look changes. They come from a sandbox
with a made-up home:

```sh
just docshots                # every scene
just docshots launcher       # one scene of ci/docshots/scenes.sh
just windowshots             # the windows drawn by tests
```

Keep pages short: what it does, a command or a config snippet, a picture, a
table of options.

## Add a component

1. Create `<name>/` with a `justfile`, an `.golangci.yml` and `cmd/lys-<name>/`.
2. Add it to `components` in `ci/components.json`:

   ```json
   "notes": {
     "depends": ["packaging"],
     "package": true,
     "gates": ["vet", "lint", "test", "build"],
     "race": true
   }
   ```

3. Add it to `issue-areas` in the same file and run `just issue-forms`.
4. Run `just repository-check`. It names what is missing.

| Key of a component | Meaning |
| --- | --- |
| `paths` | Files outside its directory that belong to it |
| `gates` | Recipes of its justfile that CI runs |
| `race` | Whether it has a race suite |
| `package` | Whether it ships an archive, a `.deb` and a `.rpm` |
| `shards` | How its tests split into parallel parts |
| `depends` | Components it needs besides the ones it imports |
| `no-outputs` | `true` when the flake has no package or check of it but VM ones, so CI builds nothing for it |
| `vms` | Its VM checks, one list for each CI job |
| `jobs` | Further CI jobs, each with a `run` command |

`go-jobs` groups the gates into CI jobs. A package whose tests read files from
the repository's root is listed in `root-readers`.

A change under `ci/` tests every component, unless the file is listed in `own`
of the `repository` component.

## CI

A push or pull request runs only what its change can affect. See the plan
without running it:

```sh
just affected origin/main
```

| Run | VM checks, `.deb`, `.rpm` and archives |
| --- | --- |
| Push to `main` | No |
| Pull request | Those its change affects |
| Daily, 03:17 UTC | All |
| By hand | All |

Start a full run of `main` by hand:

```sh
gh workflow run ci.yml --ref main
```

Every job has a limit of ten minutes. Require the `ci` status: it passes when
every planned job passed. A pull request from a fork builds without the binary
cache's token, so it takes longer.

### Regenerated files on Dependabot's pull requests

`.github/workflows/vendor-hash.yml` runs `just vendor-hash` on Dependabot's pull
requests and pushes the result. It needs a deploy key that may write:

```sh
repo=stubbedev/lys
dir=$(mktemp -d)
ssh-keygen -q -t ed25519 -N '' -C 'vendor-hash workflow' -f "$dir/key"
gh repo deploy-key add "$dir/key.pub" -R "$repo" --allow-write --title 'vendor-hash workflow'
gh secret set VENDOR_HASH_DEPLOY_KEY --app dependabot -R "$repo" < "$dir/key"
rm -rf "$dir"
```

## Release

Every component is released under one version. On a `main` whose current commit
passed a full run, daily or by hand:

```sh
just release-patch           # or release-minor, release-major
```

The tag builds each component's archive, `.deb` and `.rpm` and publishes them on
one GitHub release.
