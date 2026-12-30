# Developing lys

lys is one Go module, `github.com/stubbedev/lys`, in one repository. Each
component lives in its own directory (`lib/`, `ui/`, `desktop/`, `wm/`,
`shell/`, `login/`, `settings/`, `viewer/`, `files/`, `accounts/`, `calendar/`, `contacts/`, `notes/`,
`mail/`, `polkit/`,
`power/`, `secrets/`, `splash/`, `ctl/`, `session/`) with its own justfile, Nix modules and lint
config. Everything is driven through `just`; CI calls the same recipes.

## Dev shells

`nix develop` is the shell for the whole repository. Each component has its own,
with the tools and environment its tests need: `nix develop .#wm`,
`nix develop .#login`. Run a component's recipes in its shell from the root:

```sh
just in wm plain race        # recipes of wm/justfile, in .#wm
just in wm pace-gate vulkan  # a recipe with its arguments
```

Inside a shell, `just <component>::<recipe>` runs the same recipe:
`just login::check`. `just --list --list-submodules` lists every recipe.

The `test` and `race` recipes of every component run `scripts/test.sh`, on the
host and in the component's `docker` recipe alike. Four variables narrow a run:

| Variable | Effect |
| --- | --- |
| `LYS_TEST_PACKAGES` | The packages to test, `./...` unless set |
| `LYS_TEST_RUN` | The pattern of `go test -run` |
| `LYS_TEST_SKIP` | The pattern of `go test -skip`, beside what the recipe always skips |
| `LYS_TEST_ARGS` | Flags in place of `-shuffle=on`, which every test recipe runs with: a random order fails a test that leans on what an earlier one left behind |

```sh
LYS_TEST_PACKAGES=./internal/harness LYS_TEST_RUN=Cursor just wm::docker test
```

`just session::docker` runs the apps as they are shipped, in one session: their
services started by the bus, their windows on a headless lys-wm, driven by a
pointer and a keyboard and read as a screen reader reads them. `just
session::shots` keeps pictures of the windows in `session/shots/` too. An app
joins with its entry in `apps` of `session/apps_test.go`.

## Repository recipes

| Recipe | Effect |
| --- | --- |
| `just gates [target]...` | Every Go gate and race suite of the targets (default every component) in parallel, each recipe in its own process in its component's dev shell, as many at once as cores and memory allow, over one Go build cache; prints each result, the failures' logs and the wall clock. A target is a component or one part of a component with `shards` (`wm/2`), with `:gates` for its Go gates alone or `:race` for its race suite alone, as CI's Go jobs name them: `just gates wm/3:race lib`. A component with `shards` named whole (`settings`, `wm:race`) runs as every part `ci/components.json` splits it into, planned by `ci/affected -gates` from the same definitions CI's jobs use, so no race suite runs as one package past Go's ten-minute package timeout. A component with `shards` has a last part for its static gates, the ones `static-gates` names (`ui/3` for ui's one shard). A part that splits a package by test name runs that package in a process of its own beside the part's other packages. The test packages two or more parts of one recipe share compile once before any part starts, so parallel parts only link and run them instead of each compiling them at the same time. A target whose justfile `just --fmt --check` refuses fails before anything runs, and so does a tree whose Go imports `nix/go-packages.json` no longer matches (`just go-packages` rewrites it). |
| `just checks <name>...` | Build Nix checks for this machine, named `<component>-<check>`: `just checks login-vms-greeter wm-module`. |
| `just vm-checks <name>...` | Run NixOS VM checks one after another on closures built first: the drivers, then each test alone. |
| `just build-stage <component>... [vm]...` | A CI build job for this machine: every package and non-VM check of the components, and the named VM checks' closures, in one `nix build` that keeps going past a failure. Their dev shells are `just build-shells`' work. |
| `just build-shells <component>...` | The CI job the Go, further and package jobs wait for: the components' dev shells on this machine. |
| `just build-caches` | The CI job every other build job of a run waits for: every Go build cache layer the packages take, so a `go.mod` change pays the cold path once. `just cold-path-check`, part of `just repository-check`, holds that set to the one the packages' derivations take. |
| `just packages <name>...` | Build flake packages: `just packages lys-wm`. |
| `just affected [base]` | The components and CI jobs a change since `base` (default `origin/main`) touches. |
| `just repository-check` | At the same time: a tidy `go.mod`, the CI helpers' tests and lint, `nix/go-packages.json` matching the tree, every literal that names a fact declared once (`ci/literals`), the issue forms and labelers matching the `issue-areas` of `ci/components.json`, the reference of lysctl in `docs/ctl/reference` matching what its nouns declare, the `vms` lists of `ci/components.json` naming every VM check of the flake once, the caches job's layers matching the ones the packages take, and each package hashing only its own sources (touching `docs/`, or importing in one more test a module the tree imports already, changes no package, touching a Go package changes exactly its importers and what is built on them); prints each part's result and the wall clock. |
| `just outputs-check <system>` | Every package, dev shell and check of the flake evaluating on a system (`x86_64-linux`, `aarch64-linux`), in nix-eval-jobs workers that share one 8 GiB budget. |
| `just go-packages` | Rewrite `nix/go-packages.json` after a change to the imports, the embedded files or the set of Go packages. |
| `just app-icons` | Write every copy of the icons of the desktop's parts (`docs/public/lys-*.svg` and the ones the packages install) after a change to `ci/appicons/icons.go`; its test fails while a copy differs. |
| `just docshots [scene]...` | Take the manual's pictures (`docs/public/shots`) again after the look of an app changes, all of them or the named scenes of `ci/docshots/scenes.sh`. Each scene runs the desktop built from the tree on lys-wm's headless backend, in a bubblewrap sandbox with a made-up home, its own buses and no network. |
| `just windowshots` | Draw the manual's pictures of the Agents, Calendar, Contacts and Notes windows, of the agents in a terminal and of their page of Settings, and of the shell's dropdowns and widgets of the day and the agents again, dark and light. Their tests draw them, of made-up people and without a compositor. |
| `just issue-forms` | Rewrite the issue forms' area dropdown (`.github/ISSUE_TEMPLATE/`) and the issue labeler's map from each area to its label (`.github/workflows/issue-labeler.yml`) after a change to the `issue-areas` of `ci/components.json` or to the forms' templates in `ci/issueforms/templates/`. |
| `just issue-labels` | Print the `gh label create` commands that give each issue area's label its colour and description on GitHub. |
| `just update` | Update every Go dependency, then the vendor hash. |
| `just vendor-hash` | Recompute the `vendorHash` of `nix/go.nix` and of `nix/go-base-modules.nix` after a `go.mod` change. |
| `just release-patch`, `release-minor`, `release-major` | Tag the next release once CI passed on the commit. |

## Nix

The root flake builds every component from one source tree and one download of
its modules, so a `go.mod` change needs one `just vendor-hash`. The `vendorHash`
of `nix/go.nix` covers the module cache `go.mod` and `go.sum` pin, and nothing
else of the tree. Each package's source is only what it builds from: `go.mod`, `go.sum`,
the Go packages its `subPackages` and `goPackages` import (with the test files
and test imports of its `goTests`), the files they embed, and the `resources`
its install steps read, all repository paths. `lysGo.build` in `nix/go.nix`
assembles it from `nix/go-packages.json`, which `ci/gopackages` writes from
the tracked Go files, so a commit rebuilds only the packages, and the VM images
on them, whose sources it touched. A package's version is the hash of that
source. A package's build starts from Go build cache layers, each a
derivation compiled once per architecture and shared by every package that
needs it, and holding only the entries it compiled:
`lys-go-build-cache-std`, the whole standard library, a derivation of the Go
toolchain alone; `lys-go-build-cache-modules`, every package of every module
`go.mod` requires that the tree imports, a derivation of `go.mod` and
`go.sum` alone, over `lys-go-build-cache-base-modules`, the same of the modules
`nix/go-base-modules.nix` names (`golang.org/x/sys`) and of their lines in
`go.mod` and `go.sum` alone, so a new import of a module lys already requires rebuilds
nothing (keyed on the set of third-party packages lys imported, folio's first
import of `golang.org/x/text/encoding/htmlindex` rebuilt it and every Go
package of every lane cold, past the lane builds' 6 minutes); and one
`lys-go-build-cache-<dir>` per lys package another package imports, which
compiles that package from its own source and its dependencies' layers,
so a change rebuilds its package's layer, the layers of the packages that
import it and the programs on them, and nothing else. A package that one
other lys package imports and no test does compiles in its importer's
layer instead of one of its own: a change to it rebuilds that layer
anyway, and every layer is a derivation whose Nix overhead outweighs
compiling a small package, so the 739 layers of run 49097938233 are 550. Every build after
the standard library's reads the modules from `lys-go-module-cache`, the
modules `go.mod` requires extracted once from the `vendorHash` download, read
only. The layer of a lys package that imports no module but the base ones, itself
or through another, is built from those alone (`lys-go-base-module-cache`), so a
bump of any other module leaves it: that is two thirds of the layers, and a bump
of fsd, which rebuilt all 784, rebuilds 240. A program's build links the layers of its packages into its `GOCACHE`
and compiles only its `main` packages and tests before it links: lys-shell's
build phase took 4 s on its layers on twelve x86_64 cores, where compiling its
380 packages itself had taken 3 to 4 minutes on four CI cores. Every program first asks `go list`
whether a lys package it builds on is stale, and every layer compiles with
`go build -v` and lists what it compiled beyond its own packages; each
fails naming those packages, so a missing layer cannot turn into a silent
recompile. `repository-go-build-cache-guard` builds lys-polkit, and
lib/upower's layer, without the layers they take and expects those
failures. The modules layer asks the same of every external
package the tree imports, so narrowing it to those cannot leave a lane
compiling one cold either. `packages.lys-go-build-caches` is every layer the
packages take, and the caches job of a run builds them all before the others
start, so a `go.mod` change pays the cold path once there rather than in each
lane build; `just cold-path-check` holds that set to the one the packages'
derivations take, in both directions. A package maps in `completions` each
binary that prints its shell completions to the command that does,
`lysctl completion <shell>`;
`lysGo.build` runs it for bash, zsh and fish and
installs the output as `share/bash-completion/completions/<name>`,
`share/zsh/site-functions/_<name>` and
`share/fish/vendor_completions.d/<name>.fish`, so they cannot drift from the
flags, and fails the build when one prints nothing or exits non-zero. A
cross build, whose binaries the build machine cannot run, installs none, as
nixpkgs does. The release archives carry the same files, generated by
`just shell::dist` and `just ctl::dist`, for the `.deb` and `.rpm`. The flake exposes
`packages.lys-<component>`, `nixosModules.lys-<component>`,
`homeModules.lys-<component>`, the whole desktop as `nixosModules.lys` and
`homeModules.lys` (`nix/modules.nix`), `overlays.default`, one dev shell per
component, and every check as `checks.<system>.<component>-<check>`. Every
module is keyed by its output (`nix/keyed.nix`), so it can be imported twice;
the `modules` checks import each twice, enable the whole desktop and hold
`programs.lys.persistence` to the state directories of the units it installs.
Components' VM scenarios that run on the same machine are subtests of one
NixOS test, one boot for all of them: `nix/desktop-vms.nix` gathers them into
`desktop-vms-session` (lys-shell on lys-wm, and a GtkStatusIcon under
Xwayland shown, clicked and removed through lys-shell's tray), `desktop-vms-idle` (the idle
wakeup gate), `desktop-vms-screencast` (a screen shared through lys-shell's
portal) and
`desktop-vms-system` (KMS, lys-users, lys-secrets activation, lys-power
freezing a user's unit on battery, lys-polkit,
then the clock steps and suspend of `shell/internal/clockwatch` and
`lib/timerfd`). The session
VM, the idle VM, the screencast VM and the system VM are a CI job each, since the lane's
longest job is its critical path: the screencast and system VMs in one job
took 6.6 minutes after the 2.9-minute build (193 s and 105 s of test script
after a minute of closure download), and apart about 4.5 and 3 minutes.

The idle wakeup gate (`nix/idle-vm.nix`) measures a still session of lys-wm,
lys-shell and lys-power with `power/internal/tools/threadenergy`, which counts
each thread's wakeups beside the daemon, from the moment both say they
have started (lys-power's unit is active once it reports ready, and the
shell's Shell1 `Started` turns true once its bars show, their dropdowns are
built and its tray has synced): the first 5 s against a startup budget, then
the minute after in three windows against the idle one, with nothing waited
out between. It fails when one of them wakes more often, or keeps the GPU
busier, over a window than `nix/idle-budgets.json` allows, naming the process
and its busiest threads, and when lys-power or lys-shell restarted while it
measured. It then opens a client that redraws every frame in its own scope,
hides it on another workspace, and fails unless lys-wm puts it to sleep, the
shell naps its scope (CPU and I/O weight 20, 50 ms timer slack), the client
wakes at most `hidden_client_wakeups` times over the window while lys-wm
stays within its budget, and showing it again restores all of it. Last it
gives the shell a clock that shows seconds and fails unless the gate catches
it.

## CI

Every CI job, and every local gate run, finishes in under ten minutes of wall
clock; a job that grows past that is split or made cheaper, never given a longer
timeout. Every job's `timeout-minutes` is 10.

`ci/components.json` holds `components`, `sharded-gates`, `static-gates`,
`gate-runners`, `package-inputs`, `go-jobs`, `go-cache-roots` and `issue-areas`. Per component it says
which files outside its directory are its own (`paths`: a file, a directory
ending in `/`, or `**/` and a pattern of a base name in any directory, as the
packaging checks read every `**/*.nix` and `**/justfile`), which recipes of its justfile are its Go gates
(`gates`), whether it has a race suite (`race`), how its race suite and the
gates `sharded-gates` names split into parts (`shards`), its
further jobs (each a `run` command on named runners, with `go-cache-from` when it
borrows a Go job's build cache and `after-build` when it
uses its component's build rather than only a dev shell), the runners whose
shared build builds its Nix checks though it has no Go suite there
(`checks`), its NixOS VM checks
(`vms`, a list of jobs, each a list of checks run in one job), and
what besides its Go imports it depends on (a VM test that boots another
component's package). `gate-runners` names the runners that run only some of
the Go gates, and which: aarch64 runs only the gates whose result depends on
the architecture (`test`, `build`, `test-lysdebug`, `atspi`,
`atspi-verify`, `dist`), and vet, lint, formatting, `no-fused` and `vuln`
run on x86_64 alone; `ci/affected` refuses a gate no runner
runs, and `just gates` applies the same list on the machine it runs on.
x86_64 runs every gate but `test`: every component with a test gate but
polkit and splash has a race suite, which runs the same tests under the race
detector, so the plain run on x86_64 only repeated them, at 1009 s of the Go
jobs' recipe time in run 45974767264. Each test now runs once per
architecture, under `-race` on x86_64 and plainly on aarch64. The price is
that polkit's and splash's tests, which have no race suite, run on aarch64
alone, and that no CI job runs the other components' tests plainly on
x86_64.
Every component that runs `no-fused` checks the same rule on x86_64 in its
formatting gate (`fmt-check`, which `lint` runs where a component has no
`fmt-check` gate): `ci/fusefix -check` type-checks the component's packages
with `go/types` as `no-fused` compiles them (linux/arm64, no cgo, no tests)
and names every float product, or quotient by a constant power of two, that
reaches an addition or subtraction unrounded: directly, by a compound
assignment, through the locals it is assigned to (closures that capture them
included), or as what a function of the same package returns from its one
`return`, in 1 to 3 s a component.
`just fmt` runs it without `-check` before the formatter, converting each such
product to its own type ([Determinism](/lib/development#determinism)).
`no-fused` stays the gate behind it: the compiler also fuses a product passed
to an inlined call, one an inlined call of another package returns and one a
struct field or a complex number holds, which the fixer does not follow.
The same gate runs `ci/formatters`, which holds every component's
`.golangci.yml` to one set of formatters. golangci-lint reads one config per
run, the one nearest the directory it runs from, so the components'
`formatters` sections may differ in two things alone: gci's last section,
`prefix(github.com/stubbedev/lys/<component>)`, which groups the component's
own imports, and exclusion paths under `third_party/`, upstream code carried
verbatim. Any other difference fails the gate, naming both sections. The
prefix still differs, so a component's files are formatted as it formats them
only from inside the component, where its `just fmt` and `just fmt-check` run.
`go-jobs` lists, per runner, the Go jobs: each a list of
targets run together by one `just gates`. On every push and pull request the
plan job runs `ci/affected`, which takes the changed files, adds every
component importing or depending on a changed one, and plans only their work.
A push to `main` takes the files changed since the last commit a full run passed
on, not since the push before it: what a failed run or one a later push
cancelled has not shown to work is planned again, so a green run speaks for the
whole commit, which `just release-patch` goes by.
Of that work it leaves out what passed in a run since: a job of a run at commit
`s`, green or not, stands when the plan of what changed since `s` does not hold
it (`-since-passed`, `ci/affected/passed.go`). A Go job counts by target and a
shared build or package job by component, so a job that is part of a red run
still spares the targets that nothing touched since. Only a job that ended in
success counts, and only one of a push to `main` of this repository: a pull
request's run stands for nothing. The caches, dev shells and builds that what
is left needs run with it. The plan reads the ten newest such runs
(`maxRunsRead`), and what it cannot read runs again, with a warning on the run.
The plan's summary lists what it left out. The weekly run, a manual run and a
pull request leave out nothing.
A change to the shared files (`go.mod`, the flake, `nix/`, `ci/`, the root
justfile, the CI workflow and its setup action) plans every component, as do
the weekly scheduled run and a manual one, with one exception: the repository
component's `go-packages` names `nix/go-packages.json`, which every change to
the in-module imports rewrites. A change to it plans the repository job, which
checks the file against the tree, and, from the entries that differ between the
file at the merge base and at `HEAD`, the components owning the changed package
directories and their importers, since those entries decide what their Nix
packages build from. A regeneration that changes no component's entry plans
only the repository job.

How far a change goes depends on what it is (`ci/affected/links.go`):

- A Go source written by hand is followed by package. It plans the components
  with a package that imports the changed one, directly or not, then the ones
  that name one of those in `depends` or take its Nix package or module, and so
  on. Components that only import or run it in their tests, or run its program
  in a check, are planned without what depends on them.
- A `_test.go` file, a `testdata` directory or a package only tests import plans
  its component and the ones whose tests compile or read it, and no more. So
  does a Nix file that only checks import, with the components whose checks do.
- Anything else of a component (embedded files, resources, message catalogues,
  generated or cgo sources, other Nix files, a deleted file) plans every component
  that imports any package of it, and so on. So do test data that ships or that
  a Nix file takes, and the tests of a package in some derivation's `goTests`,
  since any VM check may run them.

The links come from `nix/go-packages.json`, from the paths and programs the
sources name (`"../../ui/media/testdata"`, `filepath.Join("..", "..", "ui", ...)`,
`"./wm/cmd/lys-wm"`), from the `dist` recipes, and from the Nix files that
`flake.nix` gives each component (`ci/affected/nixlinks.go`). A package that
reads from the repository's root, through `lib/srcroot` or a path that ends
there, is listed in `root-readers` of `ci/components.json` with the files of
other components it reads, `[]` for none. `["."]` is a test that holds the
sources or imports of every component to a rule: the packaging component's
source rules job runs it by name for a change to any of them. The plan fails on
a reader that is missing or no longer reads, on such a test that the job does
not run, on a `goTests` that names no package, and on a Nix file that takes the
flake's packages in a form it does not read.

The weekly `flake-lock-update` workflow never commits to `main` unchecked.
It runs `nix flake update`, pushes the new `flake.lock` to the
`flake-lock-update` branch and starts `ci` on it by `workflow_dispatch`, which
plans every component, so a generated file that follows nixpkgs (hwdata's
`lib/edid/pnp_gen.go`) fails on the update itself. `ci`'s own `land` job, which
runs only on that branch, fast-forwards `main` to the commit the run checked
once every planned job passed; a failing run lands nothing, and `main` keeps
its `flake.lock`. The workflow dispatches `ci` rather than opening a pull
request because the repository does not let GitHub Actions create pull
requests, and a push or pull request made with the workflow's token starts no
workflow, while a `workflow_dispatch` does. `ci` lands the update rather than
a second workflow reacting to it, because GitHub starts no workflow of its own
on a run that a workflow's token dispatched.

The repository job also runs `ci/execsites`, which holds every process lys
starts at runtime to `ci/exec-allowlist.json`. It parses, with `go/parser`
alone, the Go packages the flake's packages ship (the import closure, from
`nix/go-packages.json`, of the main packages their `subPackages` name) and
finds every `os/exec` `Command`, `CommandContext`, `LookPath` and `Cmd`
literal, `os.StartProcess`, `syscall` `Exec`, `ForkExec` and `StartProcess`,
and `unix.Exec`, following import aliases and string constants to the program;
a program it cannot resolve is `dynamic`. A `go` entry names the package, the
enclosing function and the program. The same tool reads the Nix files the
flake's packages and modules are built from (neither checks nor dev shells)
and the systemd and D-Bus unit files for what they put on `PATH`
(`makeBinPath`, `--suffix`/`--prefix PATH`, `environment.systemPackages`,
`home.packages`, a unit's `path`) and the programs their `Exec*` lines run,
and a non-lys program among them needs a `packaging` entry naming the file and
the program. Every entry gives a `class` (`integration` for the user's
programs and those a protocol mandates, `own` for a lys program, `replace`
for one an issue removes, which `issue` names) and a `reason`. A start without
an entry fails at its line, and so does an entry nothing in the tree matches,
so the change that removes a start deletes its entry.

The licences job, which a change to any component plans, also runs
`ci/literals`: every literal that names a fact is a constant that one package
exports and every other imports, tests included. By its form it knows bus names
and object paths, environment variables, file paths, media types, schemes, icon
names and lys programs, and fails at the line of a second spelling, naming the
constant to import, or of a value that several packages spell and none exports.
Of any other value it only refuses that two packages declare it as a constant.
A test of the package that exports a constant may spell it, to pin it. Values
that are alike by chance have an entry with their packages and a `reason` in
`ci/literals-allowlist.json`, and the change that removes the last spelling of a
package deletes the package from its entry.

The same job holds `docs/ctl/reference`, `docs/mcp/tools.md` and the names of the
MCP tools that lys-settings shows to what the nouns of lysctl declare:
`just ctl::reference` writes them.

A shared build job runs packaging's three flake checks. `packaging-shellcheck` renders every recipe of
every justfile the way just runs it, a line recipe line by line in the
justfile's shell and a script recipe whole, with each `{{ }}` as a plain word
and exported or positional parameters set, and runs shellcheck over them and
every tracked `*.sh` file; it proves itself on the fixtures in `nix/lint`
first. A value of just reaches the shell as an exported (`$name`) or positional
parameter, never interpolated into a command. `packaging-nix-format` fails when
a tracked `.nix` file is not as alejandra, the flake's formatter, writes it:
`nix fmt` writes them. `packaging-vm-console` tests what `nix/vm-test`, which
every VM test is made with, adds to the NixOS test driver: a guest that does not
answer within 30 seconds of a command's timeout fails that command, with what
each of its processes waits for in the test's log, and is powered off.

The account runs about twenty jobs at once, so a full run's wall clock is about
its runner-minutes divided by twenty, plus the longest lane's build, and
each job pays about a minute of fixed cost (runner, checkout, Nix install, the
dev shell). Jobs are therefore as few as fit: work is grouped until a job holds
about four to seven warm minutes of it, and split only where one suite alone
comes near ten. A runner has four cores, and `just gates` runs four recipes at
once, so a job whose recipes are each a few minutes long ends with its longest
one: lib's race suite (510 s) and its gates (test 377 s, lint 204 s) in one
job took 9.7 minutes, the last job of run 44897398937, so they run apart, the
race suite beside power and login's race suite. wm's race parts (76 to 114 s
each on four local cores, `wm/5` 37 s) share jobs in pairs, except `wm/2`,
which has a job of its own. shell's three race parts take about two minutes
each, and `shell/2` has a job of its own too: together, `shell/2:race
wm/2:race` took 34 to 133 s to get ready and 186 to 277 s for wm/2's harness
tests warm, but cold, in the second attempt of run 48945984978, the `go build`
of both components took 189 s and four race processes on four cores left the
harness tests unfinished at the 8 minutes; apart, each job compiles one
component and runs two race processes. desktop's race suite (202 to 300 s
warm) and its gates run apart for the same reason: in that attempt, cold,
`vet`, `lint` and `no-fused` took 58, 152 and 196 s beside the race suite,
which had not finished 389 s after the 91 s `go build`. The parts of settings' race suite
run one test at a time each, so a part keeps one core busy: with a job each,
run 52780836043 spent 1147 runner-seconds on five jobs, 453 of them on
`settings/4`. They are six parts in two jobs, `settings/1 2 3 6` and
`settings/4 5`, each compiling settings once. A change under `lib/` recompiles
almost every component, and in run 49030149119 three jobs overran the 8
minutes that way: `shell:gates` (582 s, 122 s warm), `ui/2:gates ui/3:gates`
(541 s, 187 s warm) and `settings/3:race ui/1:gates login:gates` (530 s, 216 s
warm), with `ui/3`'s `lint` alone at 347 s and `ui/2`'s `test-lysdebug` at
351 s. So a component's static-gates part has a job apart from its other
gates (`shell/3:gates` and `shell/4:gates`, `ui/2:gates` and `ui/3:gates`),
and `settings/3:race` runs apart from `ui/1:gates login:gates`. The jobs
past six minutes of run 49035875494 are split the same way:
`settings/2:race wm:gates` (415 s, 114 s to get ready) becomes
two jobs, ui's race suite (408 s, 119 s to get
ready, its two parts on four cores) becomes `ui/1:race` and `ui/2:race`, and
aarch64's `lib wm polkit splash` job (335 s, fourteen recipes four at a time)
becomes `wm` and `lib polkit splash`. lib's race suite (278 to 316 s, 313 to
347 s of its job) is throughput-bound: under `-race` on four local cores its
packages take 735 s of test time, of which `./xkb` takes 174 s and `./gpu`
95 s, so `lib/1:race` runs those two and `lib/2:race` the rest (466 s of test
time), each in a job of its own. x86_64 goes from 21 to 24 Go jobs and
aarch64 from 4 to 5.

A job has to finish inside its 8 minutes with no cache at all, as GitHub may
have evicted its entry. In run 52612465255 it had evicted `lib/2:race`'s,
and that job, 200 to 317 s with it, compiled everything, ran the 145 packages
whose results it otherwise restores and overran twice in a row. So that
part is two: `lib/2` the thirteen slowest packages after `./gpu` and `./xkb`,
`lib/3` every other. With an empty build cache on four local cores the
thirteen's first seven take 179 s and all others 358 s; the six moved over
since are 150 s of test time. The job of the nine small components overran as
well, with its cache (41 recipes, 954 to 1023 s of them race suites,
`calendar`'s 326 s), so `calendar contacts` and `notes agents` run apart from
`mcp splash polkit ctl accounts`: together those four overran in run
52659693785, whose change to `ui` had them compile nearly everything, `agents`'
race suite alone 366 s of it.

The plan lists the jobs, the lanes and each lane's jobs longest first, by how
long each last took: it reads the job times of the three newest runs on
`main` (`longestFirst`, `ci/affected/passed.go`), and a job no run has timed
counts as the longest. Without times, as when GitHub does not answer, the order
is the component jobs, aarch64's Go jobs, then x86_64's, as `go-jobs` lists
them. So the longest
work starts in the first wave of the cap on the stage. Listed by hand,
`settings/4:race` had become the longest job of run 52780836043 (453 s) and
started in the second wave, 9 minutes in. In run 48955172353 the
repository job (393 s), aarch64's lib, wm, polkit and splash gates (378 s) and
its ui gates (311 s) fell into the second wave behind x86_64's Go jobs and
ended the stage at 13.3 minutes with any number of runners. The account takes jobs in the order they
queue, and the Go jobs queue together once the dev shells are built, before
the slower lane builds finish: in run 45974767264 wm's VM jobs were ready at
2.7 minutes but started at 7.0 to 7.7, behind the Go jobs, and ended the run at
13.4. So the Go stage had a cap of sixteen jobs at once (`max-parallel` of
`run.yml`), the rest starting in the matrix's order as those finish, by which
time the VM jobs have queued ahead of them. A list-scheduling simulation of
that run's job times with twenty runners put the run at about 10.6 minutes
with the cap and 11.3 without it; caps from 12 to 15 all came to 10.6 to 11.0.
The cost was that a Go job past the sixteenth waited for a runner even when one
was free. Ordered by measured times, with the jobs of run 52780836043 as they
are grouped now, the simulation gives 16.1 minutes with a cap of sixteen, 15.4
with twenty and 15.8 with none, so the cap is twenty.

A run that changes everything does not end in ten minutes on the twenty free
runners. The same simulation puts the run as it was at 19.4 minutes, where it
took 21.2, so expect about 17. Its work is about 254 runner-minutes, 12.7
minutes on twenty runners that never wait, and the first tests start only once
the plan, the caches and the dev shells are done, 2.7 minutes in. Ten minutes
takes about 160 runner-minutes.

The twenty runners are the account's, not the run's. Run 46141152927
(4e16d9f50) took 17.2 minutes on 168 runner-minutes. It never had more than
13 jobs running at once, because the docs build (18 minutes on one runner) and
CodeQL (10 minutes) ran beside it. The login and desktop VM jobs were ready at
3.7 to 3.9 minutes but waited until 10.0 to 11.5. The docs and security
workflows on `main` therefore start once `ci` has finished (`workflow_run`), so
they no longer take its runners. The docs build runs only when something it
builds from changed since the last deployed build. Security still runs on
every pull request and every night. login's `login-vms-sessions` and
`login-vms-greetd`, 7.2 minutes as one job and the run's last, are a job each.
That run's work cannot finish in ten minutes even on twenty runners: the same
simulation, reproducing it at 17.3 minutes on twelve runners, gives 12.6 with
the cap on twenty, and a scheduler with perfect priority 11.1. Its cold builds
built `lys-login` in four jobs, `lys-settings` in three and `lys-shell` in two.

The jobs run in lanes, each a build and the jobs on it, none waiting for
another lane's build:

1. **Component lanes**, one per component with VM checks (on x86_64), the
   `lanes` of the plan, run by `.github/workflows/lane.yml`: the component's
   build job, `just build-stage wm wm-vms-desktop ...`, builds its packages,
   non-VM checks and VM closures, and its VM jobs and the further jobs it
   marks `after-build` start as soon as that build is done, not after the
   other components' builds: wm's VM jobs no longer wait for splash's build.
   No job frees the runner's disk: no check builds a disk image any more,
   and a cold build of every component's outputs uses about 4 GiB of the
   85 GiB a runner has free.

   No VM check builds a disk image of its system. `useBootLoader` copies the
   whole system closure, 1.4 to 3.8 GiB, into a qcow2 image that every change
   to a package in it rebuilds and the build job pushes whole: two of them
   made a splash Go change push 5.5 GiB, past the build job's push limit
   (#382), where the same change now pushes 294 MiB. splash's LUKS checks,
   which boot a specialisation that `switch-to-configuration boot`
   installs, boot directly instead: the host is their boot loader, the
   guest's `boot.loader.external` hook writes the toplevel it installs to
   the machine's `xchg` directory, and the run script boots that toplevel's
   kernel, initrd and `init`, as systemd-boot's entry would, under OVMF.
2. **Caches**, per architecture: one job, `just build-caches`, builds every
   Go build cache layer the packages take, which a `go.mod` change empties.
   The shared builds and the lanes wait for it, so that cold
   path is paid once here instead of in each job that compiles Go, where it
   ran past the six-minute build step (372 s and 366 s against 27-53 s warm,
   run 47936369312). Its entries get nine minutes rather than six, from the
   layers' measured cold path: 2m56s to 6m58s on eight cores depending on how
   many build at once, against the 6 the other entries take. At 739 layers
   the x86_64 cold path outgrew them (run 49097938233: 8m47s of layers, timed
   out); layers only for packages that more than one package or a test imports,
   each compiled with one `go` command instead of three, brought it to 550
   layers and two thirds of the time on the same machine. At 784 it timed out
   again (run 51588526419); a `go.mod` change now rebuilds only the layers that
   need more than the base modules. A layer that is built is in the binary cache
   even when its job times out, so the next run goes on from there.
3. **Shared build**, per architecture: every other component with Go suites
   or `checks` there builds in a job of at most twelve, `just build-stage lib
   ui ...`, its packages and non-VM checks. Nix evaluates all of a job's
   components before it builds any, which for twenty took 5m18s of the six
   minutes on aarch64. Building a check is running it, so a component
   whose only work is Nix checks (`modules`, on x86_64) has no further job:
   one after a build stage that pushed only substitutes and could not build
   them. A component with none of these (`repository`, `packaging`)
   builds nothing. No job waits for it; the `ci` job does.
4. **Dev shells**, per architecture: one job, `just build-shells lib ui ...`,
   builds the dev shells of the components with Go suites or packages there,
   which is all the Go jobs, the other further jobs and the package jobs use,
   so they start a minute or so after the plan instead of after the slowest
   component build. It waits for the plan alone: no dev shell takes a Go build
   cache layer. It is the only job that builds them: no VM or
   `after-build` job uses a dev shell, so a build job fetching the gigabyte
   or more of a dev shell's inputs again would only take time from its own
   six-minute build. It realises the environments side by side, one
   `nix print-dev-env` each, and names each failure with its log: one after
   another, they took 60 s of the job's 76 s build step in run 45974767264
   though every one was in the binary cache already, and every Go and
   further job waits for this job. They and the package jobs start only
   once it passed, or when the plan has no dev shell to build: in the first
   attempt of run 48945984978 the caches job failed, so this job was
   skipped, and the Go and package jobs, which had only required that it
   did not fail, started with `max-jobs = 0` and failed evaluating the dev
   shells no job had built.

A build job builds only the jobs nix-eval-jobs does not find in a binary cache (`--check-cache-status`), so outputs an earlier run already pushed, VM disk images included, are neither built nor downloaded again. Every build job of a run of the repository's own commits pushes each store
path to the binary cache (`xilos.dev`, through `XILO_TOKEN`) as the build
finishes it, with `xilo watch`, so uploads overlap the
build. The build stops after six minutes, and the next step pushes whatever
the watch has not, whether the build passed, failed or timed out; uploads are
chunked and deduplicated, so a re-run continues from what was built and
uploaded instead of starting over. Derivations two
VM components share, such as `lys-wm` in the VM closures of wm, login and
splash, are built by each of their jobs on a cold cache, side by side, and
substituted once one of them pushed. Both kinds of build job run
`.github/workflows/build.yml`, and every later job but the package jobs runs
`.github/workflows/run.yml`, whose Nix runs with `max-jobs = 0` when the
build stage pushed: it only substitutes, so a job that would build a lys
derivation fails instead of building it again. A lane lists its VM jobs longest first, so they take the
first runners. The jobs on the builds:

   - **VM jobs**, one per entry of a component's `vms`:
     `just vm-checks <check>...` on the closures its component's build job
     built. Checks share a job when they share most of a closure and still
     fit; a check
     near ten minutes is split into checks of fewer scenarios, each still one
     boot for all of its scenarios (`wm-vms-desktop` and `wm-vms-apps` were
     one check of about nine minutes). The `vms`
     lists are the one place the checks are named. VM jobs run on x86_64, the
     only runner with KVM, and `just repository-check` fails unless the lists
     hold every VM check the flake has there, each exactly once, and none it
     lacks.
   - **Further jobs**, each a `run` command: lib's GPU and headless
     suites (one job, `just in lib gpu headless`), ui's (a job each, `just in
     ui gpu` and `just in ui headless`), wm's Vulkan
     pacing gate (apart, since it is timing-sensitive and near five
     minutes) and the repository check, on the dev shells, and splash's
     initramfs-tools image, which needs `lys-splash`, after splash's build.
   - **Go jobs**, one per entry of `go-jobs`: `just gates <target>...`, each
     gate recipe in its own process in its component's dev shell, as many at
     once as cores and memory allow, after one `go build` of the job's
     components fills its Go build cache. A target is a component, or a part
     `<component>/<k>` of one with `shards`, with `:gates` or `:race` to run
     only that suite; a bare target runs every suite the component has on that
     runner, and race suites run on x86_64 only, so the plan writes a bare
     target as `<component>:gates` on aarch64. `ci/affected` refuses a
     `go-jobs` that does not run each component's Go gates on every runner and
     its race suite on x86_64 exactly once, either whole or in every one of its
     parts that runs something there, that names a suite or part a component
     lacks (the race suite has no static part) or a part that runs no gate on
     its runner, or a component whose `shards` no job uses, and a
     `static-gates` entry that is no component's gate or that `sharded-gates`
     also splits. A gates part runs nothing on a runner whose `gate-runners`
     leave it none of its gates: on x86_64, which runs no `test`, the gates
     parts of settings, shell and wm below their shards are empty, so their
     gates parts run nothing there, and a whole-component target such as
     `settings:gates` runs as its parts that have a gate on that runner;
     `just gates` names the part and the architecture when a target runs
     nothing. A push runs each Go job
     with only its affected targets, and skips it when none is; the job keeps
     its id, and with it its Go build cache, whatever subset runs.
   - **Shards**: a component one of whose suites would not fit a job lists
     `shards`, each a list of its package directories (`./cmd/lys-wm`,
     `./internal/...`) and of tests of one package by name
     (`{"package": "./internal/harness", "tests": ["TestA", "TestB"]}`), which
     splits a package too slow for one job. Part *k* of its race suite, and of
     each gate the top-level `sharded-gates` names (`test` and
     `test-lysdebug`), tests only shard *k*'s packages, and its named tests
     with `go test -run '^(TestA|TestB)$'`; the part after them, `wm/4` for wm's
     three shards, tests every package of `go list ./...` no shard names (with
     the recipe's build flags: `-race` for race, `-tags lysdebug` for
     test-lysdebug), every package split by test name with
     `-skip` of every test the shards name, and runs every other gate but the
     static ones, so no test is dropped when a package or a test is added. The
     static gates, those the top-level `static-gates` names (`fmt-check`,
     `vet`, `lint`, `no-fused`, `vuln`), read the whole tree rather than test
     packages, so they run once, whole, in a last part of their own, part
     *n*+2 of the Go gates of a component with *n* shards (`ui/3`, `shell/4`,
     `wm/5`), on a runner that runs one of them; the race suite stops at part
     *n*+1. A change to a package every one of a component's packages imports
     leaves those checks nothing cached: ui's took vet 222 s, lint 369 s and
     no-fused 224 s of one four-core job in run 45393011425, which with the
     tests beside them came to 602 s, so they now run beside the tests in a
     job of their own rather than after them. `go test` takes one
     `-run` for all its packages, so `just gates` runs a part's recipe once
     for its whole packages and once more for each package it splits, each in
     a process of its own, with the packages in `$LYS_TEST_PACKAGES` and the
     patterns in `$LYS_TEST_RUN` and `$LYS_TEST_SKIP`, which `scripts/test.sh`
     tests instead of `./...` and every test. wm splits
     its race suite: the harness, about thirty-six minutes of test time as one
     part, runs in four groups equal in measured test time, `wm/1` to `wm/4`,
     and `wm/5` runs every other wm package. ui splits its test and lysdebug suites (`ui/1`, the
     client and app tests, `ui/2` the rest beside build and the at-spi gates,
     `ui/3` its static gates), of which x86_64 runs the lysdebug parts and
     aarch64 runs ui's gates whole, shell its test and race suites, of which
     CI runs only the race suite in parts (`shell/1` runs five of
     `./shell/bar`'s slowest tests beside four light packages, `shell/2` the
     rest of `./shell/bar` beside the portal and the dialogs, `shell/3` every
     other package), and settings its race suite: `./internal/settings` runs
     one test at a time, since the UI's font shaper and preview state are not
     goroutine-safe, and takes about fifteen minutes under `-race` on four
     local cores, so `settings/1` to `settings/4` run four named groups of
     its tests, `settings/5` the rest of it, and
     `settings/6` every other settings package. lib splits its test and race
     suites: `lib/1` runs `./gpu` and `./xkb`, its two slowest packages,
     `lib/2` the thirteen next slowest, `lib/3` every other package, of which
     x86_64 runs each race part in a job of its own and aarch64 every test
     part in one job. A property every page
     holds is a `pageCheck` of the one sweep that builds and lays out every
     page once for all of them, not a test of its own that builds them all
     again. A new test
     joins the part after the shards, so when a part outgrows its job, regroup the named
     tests from `go test -json` times. `ci/affected` refuses a shard that names a directory
     without tests, a test its package does not declare, a name that is not
     a test function's or a test twice, a package both whole and by test
     name, and a sharded recipe that ignores one of the three variables, on
     every plan, not only when `ci/` changes.
   - Each Go job restores the newest Go build cache it saved, by its job id,
     and saves it at the end whether it passed, failed or timed out, under a
     key of this run: the job's command stops at 8 minutes, so the save
     always has the rest of the ten, where the job's own timeout had
     cancelled it mid-save and left every cold run after the DWARF change
     (run 47410000725) to start cold again, so the next run starts from this run's compiled packages,
     lint results and test results, not from the first run of the day's. When
     its command passed, or ran every recipe to its end with failed tests or
     lint findings but every package built, it saves only the build and lint
     cache entries it used (`.github/actions/go-cache-save`), so a cache
     holds one job's working set rather than every entry of the last five
     days. Run 52619637979 had two failed tests in 41 finished recipes and
     still saved every entry, as each red run before it had, so that job's
     entry had grown from 967 MB to 1.44 GB in three runs, 8.1 GB unpacked.
     A command that stopped early or timed out may not have reached the
     packages it would have used, so the job saves every entry, and one that used no entry
     saves and deletes nothing: in the first attempt of run 48945984978 every
     Go job failed evaluating its dev shell before compiling anything, and
     each dropped every restored entry as unused, saved the empty cache and
     deleted its warm one, so the second attempt compiled cold and Go desktop
     and Go shell/2:race wm/2:race ran past their 8 minutes. The trim matters: the repository's caches
     had grown past the 10 GB GitHub keeps, one job's to 1.9 GB that took 90 s
     to restore, and the eviction left Go lib to start cold in run
     44897398937, without one cached test result. The command runs in a
     session of its own, and before the save the job kills what is left of
     that session and waits until it is gone: the runner's timeout and a
     newer push's cancellation signal only the command's shell, so the
     `go` and `golangci-lint` processes under it kept writing to the cache,
     tar failed on files that changed as it read them, and the cache action
     only warns when its save fails. Once the entry is on the ref, the job
     deletes its older entries on the same ref (the workflows grant
     `actions: write` for it); when it is not, the save failed, the job
     fails and deletes nothing; a job that restored and compiled no Go, as
     splash's initramfs-tools image, has no cache directory and saves
     nothing. Each cancelled run's failed save used to
     delete ui/2:gates ui/3:gates files' only entry, so runs 47577800666
     and 47582500893 compiled cold, doubled every step and ran past the 8
     minutes, whose saves failed the same way. Each job keeps one entry:
     two runs' worth came to 10.7 GB, and the eviction left settings/2:gates desktop to
     compile cold past its ten minutes in the run on 3e961121a. A Go job's
     id follows its targets, so regrouping `go-jobs` renames jobs: every
     renamed job used to start cold, and cold race suites ran past ten
     minutes on 70fb560f5, 14c4a2aa5 and f234e0743, while the old ids'
     entries were never deleted and held 13.36 GB against the 10 GB, so
     GitHub evicted warm ones. The plan job therefore lists the Go job
     caches the run can restore (its own ref's, its base branch's and the
     default branch's) and hands them to `ci/affected -caches`, which, for
     each Go job of `go-jobs` that has saved no entry yet, picks the entry
     of another job on its runner that ran the most of its targets, its
     race suites first, then the most of its components, then the newest;
     the job restores that one when it has none of its own
     (`go-cache-fallback`), so a renamed job starts from the compiled
     packages of the job that ran its targets before. The plan job then
     deletes, on its own ref, every entry of a job that saves none, or no
     longer exists, and that no job picked, so the entries number at most one
     per Go job plus one fallback per job yet to save its own. The
     downloaded modules are not in a job's entry: every Go job restores one
     shared entry of `~/go/pkg/mod/cache/download`, keyed on `go.sum`, and
     Go extracts what it imports from those zips. The plan job is its one
     writer: when `go.sum` has no entry yet it runs `go mod download` for
     every module, saves it and deletes the modules of an older `go.sum`
     (a Go job that saved it would hold only the modules its own packages
     need). Each job had saved the whole module cache, 496 MB unpacked,
     about thirty times over. Only a run on the default branch saves or
     deletes a cache: `ci/affected -cache-ref -default-ref` says so in the
     plan's `save-caches`, and the plan job, the setup action's
     `go-cache-save` and the package jobs follow it. Any other run restores
     the default branch's entries and saves none: a pull request's ref,
     `refs/pull/N/merge`, would hold a second full set of Go job caches,
     9.3 GB at main's sizes, which only that pull request's later runs
     could restore and nothing deletes once it closes, and the first such
     save would carry the repository past the 10 GB and evict main's warm
     entries. A branch's manual run and a release tag's package jobs are
     the same: nothing restores their entries. A pull request from a fork
     gets a read-only token, so it must neither save nor delete, and as a
     pull request it does neither. A pull request that changes `go.sum`
     finds no module entry, and each Go job downloads the modules it
     imports. The Go job caches of one run on main alone came to 9.3 GB of
     the 10 GB in run 47397345243, each a job's whole working set: the
     90-minute trim dropped under 5% of any of them, and the golangci-lint
     cache was 2 to 9 MB of each. Nearly all of it is compiled packages, a
     race and a plain copy of each, and a quarter of those is DWARF that
     nothing a job runs reads: lib's `build`, `vet`, `test`, `race` and `lint`
     filled 1125 MB that saved as 174 MB, and 889 MB saving as 131 MB
     without DWARF. The setup action therefore compiles with
     `GOFLAGS=-gcflags=all=-dwarf=false`, which brings a run's Go job caches
     to about 7 GB and leaves room for the old entries a regroup keeps as
     fallbacks. zstd at level 9 rather than the cache action's 3 would save
     another 9% for about twice the compression time at the end of every
     job, which the ten minutes do not leave.
     As jobs were added the set grew back: run 49378356668 left 38 entries
     of 10.54 GB, and the eviction past the 10 GB took settings/4+5 race's
     entry in run 49370503764 and shell/1+3 race's in run 49358760222, whose
     jobs compiled cold (race prebuild 166 s and 183 s against 2 to 117 s
     warm) and ran past their 8 minutes. Most of it was the same compiled
     packages saved again by each part of one suite: settings/1 to
     settings/4 race build one test binary, 224 MB saved three times beside
     settings/4+5's 379 MB, and shell/2 shares 1204 of its 1324 MB of race
     archives with shell/1+3. `ci/affected` therefore puts the Go jobs of a
     runner that run the same suites of the same components in one cache
     group, whose owner is the job reaching furthest (a whole component, or
     its last part, which holds every package no shard names), and every
     other job of the group rests on it (`go-cache-base`): it restores the
     owner's newest entry first, notes its files, restores its own over it,
     and before its save drops the owner's files again, so its entry holds
     only what it compiled beyond the owner's, and it takes no fallback. A
     job whose Go work stopped early after finding neither an entry of its
     own nor a fallback, and that has no base, saves nothing, since what it
     compiled is a fragment that would stand in for the fallback its next
     run gets: in run 49353943800 shell/1+3 race found no entry, failed at
     the `go-packages` check and saved the 45 MB it had compiled, which the
     next run restored as its own instead of a fallback. One that did
     restore an entry or a fallback saves it with what it compiled, so a
     job past its 8 minutes when cold gets further every run instead of
     starting cold for good. The plan job also
     deletes every entry a newer entry of its job on the same ref replaces,
     which a failed supersede leaves, and no job falls back to one. The
     `ci` job of a run that saves fails when the caches it leaves take more
     than 90% of the 10 GB (`.github/actions/go-cache-save/budget`), since
     every job saves its new entry before it deletes its old one and needs
     the rest as room, and names the largest entries.
     The first run with groups, 49385241341, still left 10.39e9 bytes:
     the groups only join jobs running the same suites of the same
     components, while most of every entry is the packages below them.
     Measured on the tree (each gate recipe compiled into one shared
     Go build cache, with each recipe's working set noted as the trim
     notes it, then every file compressed with zstd at level 3), the
     x86_64 Go job entries hold 5954 MiB of which 2647 MiB are distinct:
     the standard library, the modules, lib, ui and desktop, compiled for
     race, for the plain gates and for no-fused's arm64 build, are in
     six to sixteen entries each. Neither the module cache (`gomod`, the
     plan job's alone) nor the test results (the weekly run's `-count=1`
     aside, Go reuses them, and they are a few kilobytes each) are among
     the duplicates, and a component's gates and race jobs share little
     (a fifth to a third of either), so they stay apart. Every runner
     therefore names roots in `go-cache-roots` of `ci/components.json`,
     suites of components a Go job runs alone, tried in order: a job
     running a root's suite of a component that imports the root's
     component, its tests included, rests on the root's job, for the gates
     it runs and for its race suites on one each (`go-cache-gates-root`,
     `go-cache-race-root`), restoring their entries before its group's base
     and its own and dropping their files before the save, as a base's.
     Before the race root comes the one that rests on in its turn
     (`go-cache-race-floor`): desktop's race entry leaves lib's out, so every
     job on it saved lib's race build again, and run 52671368000 passed the
     budget with 9.02e9 bytes. The
     jobs of the root's own group rest on its owner alone. A job running
     both suites used to rest on the gates root alone and saved desktop's
     race build again: with four such jobs run 51710513045 left 9.43e9
     bytes without viewer login:race power mail's entry, which the eviction
     had taken, and that job compiled cold past its 8 minutes. Each extra
     entry a job restores costs about 20 ms a MiB (run 49385241341
     restored 598 MiB in 12 s and saved as much in 12 s), so a root
     pays only when the job's entry shrinks by at least half the root:
     x86_64 names `desktop:gates`, which nearly every gates job imports,
     `desktop:race`, which the race-only jobs importing desktop restore
     before `lib:race` (desktop's own race jobs rest on `lib:race`), and
     `lib:race`, which every race job imports. The race jobs move 3 to
     228 MiB fewer per run (settings/4+5 and shell/1+3, the eight-minute
     ones, the most), the gates jobs 4 to 124 MiB fewer, but for wm's
     gates, splash and polkit and shell/3's dist, 150 to 223 MiB more,
     three to four and a half seconds; the x86_64 Go job entries come to
     about 4070 MiB from 6269. aarch64 names `ui:gates`: every other
     aarch64 job's components import ui, so they restore ui's entry and
     leave its compiled packages out of their own, about 300 MiB each less
     for shell and the settings group and about 100 MiB for wm. Every
     `dist` compiles with dist-go, `-trimpath` and without cgo, and
     lys-shell's holds all but 1 to 37% of what each other one compiles, so
     every package job restores the entry of the Go job running shell's dist
     gate (the plan's `package-cache-root`, package.yml's `cache-root`) and
     saves none of its own. ui's GPU job tests packages the gates jobs of
     desktop and shell compile, so it borrows as well: `go-cache-from` of a
     component job names a target of a Go job that owns its cache group, and
     the job restores that job's roots and entry and saves nothing. Both
     used to save what they compiled beyond the entry they rested on, which
     is little in most runs, but a job rests on the entries of the run
     before: after a change to lib every one of them compiled lib, ui and
     desktop again and saved it. Run 51743606594 grew the caches from 7.41e9
     to 9.63e9 bytes so, past the budget with the module cache's 162e6. The package
     jobs' entries were 648e6 of that and the GPU job's 415e6; without them
     the run would have left 8.7e9. A package job whose root misses
     its packages takes up to three and a half minutes, in a stage that
     never bounds the run. The plan job deletes the entries of any job that
     saves none.
   - **package**: each packaged component's archive, `.deb` and `.rpm`, on
     the dev shells, for a component whose packages a change touches the
     inputs of: a path `package-inputs` names, `{component}` standing for
     its name (its `packaging/`, `resources/`, justfile and `LICENSE`, the
     shared `packaging/`, `package.yml`, `go.mod` and `go.sum`), or those of
     a component whose package its own depends on, which its job builds and
     installs too. A change to its Go code alone packages nothing: the Go jobs and its Nix build
     compile that code already. A run of every component (the weekly
     schedule, a manual run, a release) changes `go.mod` and so packages
     every component. One job takes several components (`packageJobs` of
     `ci/affected`), at most six unless more share a dependency, and
     components whose packages need a common one share a job, so none is
     built twice. A job per component, distribution and architecture was 32
     jobs and 50.8 runner-minutes of run 52780836043, 25.8 of them setup.
     A job builds every archive in the dev shell of its first
     component, one `dist` after another over one Go build cache
     (`packaging::archives`), then every `.deb` on the runner and every
     `.rpm` in a Fedora container, at the same time
     (`packaging::packages`). `packaging::smoke-tests` then installs and
     runs each package in a chroot of an overlay over the system, so each
     starts from a system without the others and a missing `Depends` shows.
     `dist` recipes compile the release binaries again
     rather than taking them from the Nix packages: those are linked for the
     Nix store, the archives for the distributions' loader. Every `dist`
     compiles through `packaging::go-build`, with
     the flake's `dist-go`: flakes.nix's `go-dist`, go.dev's release of
     the Go version the dev shells pin, not nixpkgs' Go, whose standard library reads
     `/etc/services` and `/etc/protocols` from a `/nix/store` path instead
     of `/etc` and whose linker names a `/nix/store` loader. After the
     archive, the `.deb` and the `.rpm` are built, `packaging::store-check`
     fails the job when one of them holds no ELF file or any file naming a
     `/nix/store` path, and prints each such file with the paths it names;
     `packaging::store-check-test`, run before it, checks the check.
     `packaging::build` runs `debian/rules binary` under
     `dpkg-architecture` rather than `dpkg-buildpackage`, which builds the
     same `.deb` and then spent 35 to 88 seconds of each job in
     `dpkg-genbuildinfo` over the runner's thousands of installed packages,
     for a `.buildinfo` and `.changes` nothing uploads.
     A component whose package depends on another component's (lys-shell's
     on lys-ctl), as the `Depends` of its `control.in` says, has that one
     built in the same job, and `packaging::install` installs
     both, since no apt or dnf repository has either.

A pull request from a fork gets no repository secret, so it has no
`XILO_TOKEN`, and builds without pushing. Whether a run pushes is decided once,
by `ci/affected -repository -head-repository -cache-token` in the plan's
`push-cache`: a run whose commit comes from the repository itself (a push, a
schedule, a manual run, a release, a pull request from one of its branches,
Dependabot's included) pushes, and its plan fails, naming `XILO_TOKEN`, when
the token is missing, so a missing secret never turns into a run that quietly
pushes nothing; a pull request whose head repository is another one pushes
nothing, whether or not it has a token, since its code is not trusted with the
cache. A pull request whose head repository was deleted names none, and its
plan fails. Every job that pushes or only substitutes reads `push-cache`: on a
fork's pull request the build jobs skip the xilo push step, and the jobs on
their outputs (the Go, further, VM and package jobs) run Nix with
`max-jobs = auto` instead of `0`, substituting what `xilos.dev` and
`cache.nixos.org` already hold and building the rest themselves. The run
plans the same work as a pull request from a branch of the repository. What a
change rebuilds is then built once by its build job and again by each job on
it: a change to a component with VM checks builds its packages and VM
closures in every one of its VM jobs, so a fork's cold run may take past the
ten minutes; a maintainer who needs a faster run pushes the fork's branch to
the repository, whose pull request pushes. The plan job's summary shows
whether the run pushes.

To regroup, edit `go-jobs` or a component's `vms` from the job times of a recent
full run (`gh run view <run> --json jobs`); `go run ./ci/affected` prints the
full plan. The order of the lists matters only without times: in run 51998640017
`shell/3:race` (531 s) had slipped to sixteenth, started 930 s in and ran on
alone after most runners were idle, so the plan orders the jobs by their
measured times.

`./.github/actions/setup` turns Nix's global flake registry off: Nix fetches
it from `channels.nixos.org` even for a flake that `--inputs-from` pins, and
one 503 there failed a job before its first test.

The Go test suites run in the Go gates and race jobs only. The packages build
without a `checkPhase`, since it would run the same tests again in each build
job; Nix checks run what the gates cannot, such as `splash-plymouth-client`,
the one test that needs nixpkgs' plymouth.

The `ci` job is the one status to require: it passes when every planned job
passed.

A new component needs an entry in `ci/components.json`; a test fails until it
has one, and another until every gate it names is a recipe of its justfile.
A component with gates also needs a place in `issue-areas`, the area dropdown
of the bug and feature forms in its order: each area's `title`, the `label`
the issue labeler adds for it and the `components` its issues are about.
`just issue-forms` (`ci/issueforms`) writes the forms and the labeler's map
from it through the templates in `ci/issueforms/templates/`, and
`just repository-check` fails when a written file differs, when a component
with gates is in no area or in two, when a title or label repeats, and when
the `component:` labels `.github/labeler.yml` gives pull requests are not
exactly the areas' labels. `just issue-labels` prints the `gh label create`
commands that give each label its colour and description.

### Regenerated files on Dependabot's pull requests

Dependabot updates `go.mod` and `go.sum` but not the files made from them. On
its pull requests `.github/workflows/vendor-hash.yml` runs `just vendor-hash`
in the dev shell and pushes the new hashes to the pull request. It fails when
the recipe fails or changes a file that is no Nix file.

The push needs the private half of a deploy key that may write, stored as a
Dependabot secret, so that only Dependabot's runs read it and the push starts
CI:

```sh
repo=stubbedev/lys
dir=$(mktemp -d)
ssh-keygen -q -t ed25519 -N '' -C 'vendor-hash workflow' -f "$dir/key"
gh repo deploy-key add "$dir/key.pub" -R "$repo" --allow-write --title 'vendor-hash workflow'
gh secret set VENDOR_HASH_DEPLOY_KEY --app dependabot -R "$repo" < "$dir/key"
rm -rf "$dir"
```

## Releases

Every component is released together under one version. `just release-patch`
tags the commit once CI passed on it, and the tag's workflow builds each
packaged component's archive, `.deb` and `.rpm` through its justfile
(`archive`, `smoke-test`, and the shared `packaging::build`) and publishes them
on one GitHub release. Binaries report the version through
`lib/buildinfo.Version`: the tag a checkout was built from, the version
`go install …@vX.Y.Z` records, or the one Nix stamps.
