# lys: every component's recipes as a module (`just login::check`), and the
# recipes that act on the repository as a whole.

set unstable
set shell := ["bash", "-euo", "pipefail", "-c"]

mod lib
mod ui
mod desktop
mod wm
mod shell
mod login
mod settings
mod viewer
mod files
mod polkit
mod power
mod secrets
mod accounts
mod calendar
mod contacts
mod notes
mod agents
mod mail
mod session
mod splash
mod ctl
mod packaging

# List the recipes, the components' included.
default:
    @just --list --list-submodules

# Write the icons of the desktop's parts, to the manual and the packages.
app-icons:
    go run ./ci/appicons

# Take the manual's pictures again, all of them or the named scenes, in a
# sandbox with a made-up home: `just docshots`, `just docshots launcher`.
[positional-arguments]
docshots *scenes:
    ci/docshots/run.sh docs/public/shots "$@"

# Draw the manual's pictures of the Agents, Calendar, Contacts and Notes windows again,
# of the agents in a terminal, of pages of Settings, and of the shell's dropdowns, from
# their tests.
windowshots:
    ci/docshots/windows.sh docs/public/shots

# Run component recipes in the component's dev shell, as CI does:
# `just in wm plain race`, `just in wm pace-gate vulkan`.
in component +args:
    nix develop .#{{ component }} -c just --justfile {{ component }}/justfile --working-directory {{ component }} {{ args }}

# Build Nix checks for this machine's system, one after another so each VM test
# has the machine to itself: `just checks login-vms-greeter wm-module`.
[positional-arguments]
[script("bash")]
checks +names:
    set -euo pipefail
    for name in "$@"; do
        nix build -L --no-link ".#checks.{{ arch() }}-linux.${name}"
    done

# Run NixOS VM checks, one after another, on closures built beforehand: their
# drivers first, which CI's max-jobs = 0 only lets come from the binary cache
# their components' build jobs filled, then each test alone: `just vm-checks login-vms-greeter`.
[positional-arguments]
[script("bash")]
vm-checks +names:
    set -euo pipefail
    drivers=()
    for name in "$@"; do drivers+=(".#checks.{{ arch() }}-linux.${name}.driver"); done
    if ! nix build -L --no-link "${drivers[@]}"; then
        echo "vm-checks: the closures of $* neither built nor came from a substituter; in CI their component's build job builds and pushes them" >&2
        exit 1
    fi
    NIX_CONFIG="max-jobs = 1" just checks "$@"

# A CI build job for this machine's system, in one nix build that keeps going
# past a failure: every package and non-VM check of the named components, and
# the closures of the named VM checks of theirs, which their CI jobs run. Their
# dev shells are `just build-shells`' work, which no job on a build uses. A
# flake output belongs to the component its name starts with, the longest such
# name winning: `just build-stage lib ui`, `just build-stage wm wm-vms-desktop
# wm-vms-gpus`.
[script("bash")]
build-stage +names:
    set -euo pipefail
    read -ra names <<< {{ quote(names) }}
    mapfile -t components < <(jq -r '.components | keys[]' ci/components.json)
    selected=()
    vms=()
    for name in "${names[@]}"; do
        if [[ " ${components[*]} " == *" ${name} "* ]]; then
            selected+=("$name")
        else
            vms+=("$name")
        fi
    done
    if (( ${#selected[@]} == 0 )); then
        echo "build-stage: ${names[*]} name no component of ci/components.json" >&2
        exit 1
    fi
    for name in "${vms[@]}"; do
        if ! jq -e --arg vm "$name" '[.components[$ARGS.positional[]].vms[]?[]] | index($vm)' ci/components.json --args "${selected[@]}" >/dev/null; then
            echo "build-stage: ${name} is neither a component of ci/components.json nor a VM check of ${selected[*]}" >&2
            exit 1
        fi
    done
    list() { for name; do printf '"%s" ' "$name"; done; }
    just build-jobs "flake: let
        lib = flake.inputs.nixpkgs.lib;
        system = \"{{ arch() }}-linux\";
        selected = [ $(list "${selected[@]}") ];
        owner = import \"\${flake}/ci/output-owner.nix\" { inherit lib; components = [ $(list "${components[@]}") ]; };
        owned = name: lib.elem (owner name) selected;
      in {
        packages = lib.filterAttrs (name: _: lib.hasPrefix \"lys-\" name && owned (lib.removePrefix \"lys-\" name)) flake.outputs.packages.\${system};
        checks = lib.filterAttrs (name: check: owned name && !(check ? driver)) flake.outputs.checks.\${system};
        vms = lib.genAttrs [ $(list "${vms[@]}") ] (name: flake.outputs.checks.\${system}.\${name}.driver);
      }"

# The CI job the Go, further and package jobs wait for, on this machine's
# system: the dev shells of the named components, the only Nix outputs those
# jobs use: `just build-shells lib ui wm`.
[script("bash")]
build-shells +components:
    set -euo pipefail
    list() { for name; do printf '"%s" ' "$name"; done; }
    just build-jobs "flake: let
        lib = flake.inputs.nixpkgs.lib;
        shells = flake.outputs.devShells.{{ arch() }}-linux;
        named = [ $(list {{ components }}) ];
        missing = lib.filter (name: !(shells ? \${name})) named;
      in
        if missing != [ ] then throw \"build-shells: \${toString missing} have no dev shell on {{ arch() }}-linux\"
        else { devShells = lib.getAttrs named shells; }"

# The CI job the build and lane builds wait for, on this machine's system: the
# module cache and every Go build cache layer the packages seed, in one nix
# build, so a commit that changes go.mod pays the cold path once here and every
# build on its outputs only links. The layers are the ones the packages'
# derivations take, `just cold-path-check` holds the two to each other. They are
# many and small, and their cold path is Nix overhead rather than compiling:
# 718 of them rebuilt in 11m13s at four jobs on eight cores, in 6m58s at sixteen
# jobs on all eight, and in 2m56s at sixteen jobs of one core each. The caches
# job therefore runs more of them at once than it has cores, where a lane
# build's few packages want the opposite.
[script("bash")]
build-caches:
    set -euo pipefail
    NIX_CONFIG="max-jobs = 16"$'\n'"cores = 1" just build-jobs "flake: let
        system = \"{{ arch() }}-linux\";
      in {
        packages = { lys-go-build-caches = flake.outputs.packages.\${system}.lys-go-build-caches; };
      }"

# Build every derivation a nix-eval-jobs selection of the flake picks, in one
# nix build that keeps going past a failure, then realise every selected dev
# shell's environment at once, the way `nix develop` and `just gates` load it.
[private]
[script("bash")]
build-jobs select:
    set -euo pipefail
    dir=$(mktemp -d)
    trap 'jobs -pr | xargs -r kill 2>/dev/null; wait; rm -rf "$dir"' EXIT
    just eval-jobs {{ quote(select) }} --check-cache-status > "${dir}/jobs"
    if ! jq -e -s 'length > 0' "${dir}/jobs" >/dev/null; then
        echo "build-jobs: the selection picks nothing to build on {{ arch() }}-linux" >&2
        exit 1
    fi
    jq -r 'select(.cacheStatus == "cached") | "build-jobs: \(.attr) is in the binary cache already"' "${dir}/jobs"
    mapfile -t drvs < <(jq -r 'select(.cacheStatus != "cached") | .drvPath + "^*"' "${dir}/jobs")
    if (( ${#drvs[@]} > 0 )); then
        nix build -L --keep-going --no-link "${drvs[@]}"
    fi
    mapfile -t shells < <(jq -r 'select(.attr | startswith("devShells.")) | .attr | ltrimstr("devShells.")' "${dir}/jobs")
    pids=()
    for shell in "${shells[@]}"; do
        nix print-dev-env --profile "${dir}/${shell}" ".#${shell}" > /dev/null 2> "${dir}/${shell}.log" &
        pids+=("$!")
    done
    failed=0
    for i in "${!pids[@]}"; do
        if ! wait "${pids[$i]}"; then
            echo "build-jobs: the ${shells[$i]} dev shell's environment did not realise:" >&2
            cat "${dir}/${shells[$i]}.log" >&2
            failed=1
        fi
    done
    (( failed == 0 ))

# Evaluate the derivations a nix-eval-jobs selection of the flake picks and
# print them as JSON lines; any evaluation error fails it, naming the
# attribute. Its workers share one 8 GiB budget whatever the machine, so it fits
# beside a desktop session and, with the repository check's other parts, on a
# 16 GB runner: four workers of 2 GiB at most, a worker past its share starting
# afresh after the attribute it is evaluating.
[private]
[script("bash")]
eval-jobs select *flags:
    set -euo pipefail
    budget=8192
    workers=$(( $(nproc) < 4 ? $(nproc) : 4 ))
    out=$(mktemp)
    trap 'rm -f "$out"' EXIT
    nix run --inputs-from . nixpkgs#nix-eval-jobs -- --flake . --force-recurse --workers "$workers" --max-memory-size "$(( budget / workers ))" {{ flags }} --select {{ quote(select) }} > "$out"
    if jq -e -s 'any(.[]; has("error") and .error != null)' "$out" >/dev/null; then
        jq -r 'select(.error != null) | "eval-jobs: \(.attr) does not evaluate:\n\(.error)"' "$out" >&2
        exit 1
    fi
    cat "$out"

# Run the Go gates and race suites of the components (every one when none is
# named) in parallel, each gate recipe in its own process in its component's
# dev shell, sharing one Go build cache, as many at once as cores and memory
# allow, and print the wall clock: `just gates`, `just gates wm shell`. A
# target `<component>:gates` runs only its Go gates and `<component>:race` only
# its race suite, as CI's Go jobs pick them. On a system `gate-runners` in
# ci/components.json names, only the gates it lists there run, and only the
# suites its CI jobs run: aarch64 has no race suite, so `just gates wm` there
# plans no race unit, as CI's aarch64 jobs run none. A component with `shards`
# in ci/components.json splits its race suite and the gates `sharded-gates`
# names into one part per shard and a part for every other package; `wm/2` runs
# only the second part's packages of those, and the part after the shards,
# `wm/5` for wm's four shards, runs the rest of them and every other gate but
# the ones `static-gates` names, which run in a last part of their own, `wm/6`,
# so they run beside the tests rather than after them: `just gates wm/2:race
# wm:gates`. A target without a part runs as every part of it, `wm` as `wm/1`
# to `wm/6`, and as `wm/1` to `wm/5` on aarch64, which runs none of the static
# ones, so a suite CI splits never runs in one process locally; ci/affected
# `-gates`, built in the first target component's dev shell, plans the
# processes from ci/components.json. A shard entry that names tests of a package
# splits that one package: its part runs only those tests, with `go test -run`,
# an entry with `"rest": true` runs every test the other shards do not name
# with `go test -skip`, and the last part runs the package with every test a
# shard names skipped. A split recipe runs once per package it splits, beside
# the run of its whole packages, each a process of its own that reads its
# packages, -run and -skip patterns from $LYS_TEST_PACKAGES, $LYS_TEST_RUN and
# $LYS_TEST_SKIP. A package a shard entry runs the rest of ("rest": true) runs
# in no other part. The test packages two or more parts of one recipe share
# are compiled once, before any part starts, so the parts only link and run:
# four parts compiling the same packages at once took 17.5 GB, past what a
# runner has, and the runner died. Before
# any of it, each target component's justfile must pass `just --fmt --check`,
# and nix/go-packages.json must match the tree's Go imports, which
# `just go-packages` writes, so a change to them fails here rather than in CI.
[script("bash")]
gates *targets:
    set -euo pipefail
    start=$SECONDS
    read -ra targets <<< {{ quote(targets) }}
    if (( ${#targets[@]} == 0 )); then
        mapfile -t targets < <(jq -r '.components | to_entries[] | select(.value.gates or .value.race) | .key' ci/components.json)
    fi
    mapfile -t components < <(printf '%s\n' "${targets[@]%%[/:]*}" | sort -u)
    dir=$(mktemp -d)
    trap 'jobs -pr | xargs -r kill 2>/dev/null; wait; rm -rf "$dir"' EXIT
    declare -A running=() started=() envs=()
    took() { printf 'gates: %s in %ss\n' "$1" "$((SECONDS - $2))"; }
    step=$SECONDS
    for c in "${components[@]}"; do
        if ! just --fmt --check --justfile "${c}/justfile" > "${dir}/fmt.log" 2>&1; then
            echo "gates: ${c}/justfile is not formatted; just --fmt --justfile ${c}/justfile fixes it:" >&2
            cat "${dir}/fmt.log" >&2
            exit 1
        fi
    done
    took "justfile format check" "$step"
    for c in "${components[@]}"; do
        envs[$c]="${dir}/env-${#envs[@]}"
        nix print-dev-env ".#${c}" > "${envs[$c]}" 2> "${envs[$c]}.log" &
        running[$!]=$c
        started[$!]=$SECONDS
    done
    while (( ${#running[@]} )); do
        status=0
        wait -n -p pid "${!running[@]}" || status=$?
        c=${running[$pid]}
        unset "running[$pid]"
        if (( status != 0 )); then
            echo "gates: the ${c} dev shell did not evaluate:" >&2
            cat "${envs[$c]}.log" >&2
            exit 1
        fi
        took "${c} dev shell" "${started[$pid]}"
    done
    step=$SECONDS
    # shellcheck source=/dev/null
    if ! (
        set +euo pipefail
        source "${envs[${components[0]}]}"
        set -euo pipefail
        go run ./ci/gopackages -check nix/go-packages.json
    ) > "${dir}/gopackages.log" 2>&1; then
        echo "gates: nix/go-packages.json does not match the tree; just go-packages rewrites it:" >&2
        cat "${dir}/gopackages.log" >&2
        exit 1
    fi
    took "go-packages check" "$step"
    step=$SECONDS
    # shellcheck source=/dev/null
    if ! (
        set +euo pipefail
        source "${envs[${components[0]}]}"
        set -euo pipefail
        go build -o "${dir}/affected" ./ci/affected &&
            "${dir}/affected" -gates {{ quote(arch()) }} "${targets[@]}"
    ) > "${dir}/plan" 2> "${dir}/plan.log"; then
        echo "gates: ${targets[*]} plan no run:" >&2
        cat "${dir}/plan.log" >&2
        exit 1
    fi
    took "plan" "$step"
    testbuild() {
        build=()
        case "$1" in
            race) export CGO_ENABLED=1; build=(-race) ;;
            test-lysdebug) build=(-tags lysdebug) ;;
        esac
    }
    tasks=()
    compile=0
    declare -A pkgs=() runs=() skips=() rest=() selects=() dropped=()
    while read -r target recipe scope pattern list; do
        task="${target} ${recipe}"
        if [[ "$recipe" != race ]]; then compile=1; fi
        case "$scope" in
            whole) unit=$task ;;
            packages) unit=$task; pkgs[$unit]=$list ;;
            rest) unit=$task; rest[$unit]=$list ;;
            run) unit="${task} ${list}"; pkgs[$unit]=$list; runs[$unit]=$pattern ;;
            skip) unit="${task} ${list}"; pkgs[$unit]=$list; skips[$unit]=$pattern; selects[$task]=1 ;;
        esac
        tasks+=("$unit")
    done < "${dir}/plan"
    running=()
    for task in "${!rest[@]}"; do
        read -r target recipe <<< "$task"
        c=${target%%/*}
        read -ra sharded <<< "${rest[$task]}"
        step=$SECONDS
        # shellcheck source=/dev/null
        if ! (
            set +euo pipefail
            source "${envs[$c]}"
            set -euo pipefail
            cd "$c" &&
                testbuild "$recipe" &&
                go list "${build[@]}" ./... | sort > "${dir}/all" &&
                go list "${build[@]}" "${sharded[@]}" | sort > "${dir}/sharded"
        ) 2> "${dir}/list.log"; then
            echo "gates: the packages of ${target} ${recipe} outside ${c}'s shards do not list:" >&2
            cat "${dir}/list.log" >&2
            exit 1
        fi
        took "${target} ${recipe} package list" "$step"
        pkgs[$task]=$(comm -23 "${dir}/all" "${dir}/sharded" | paste -sd' ')
        if [[ -n "${pkgs[$task]}" ]]; then continue; fi
        if [[ ! -v selects[$task] ]]; then
            echo "gates: ${c}'s shards hold every package, so ${target} ${recipe} would test none" >&2
            exit 1
        fi
        dropped[$task]=1
    done
    kept=()
    for task in "${tasks[@]}"; do
        if [[ ! -v dropped[$task] ]]; then kept+=("$task"); fi
    done
    tasks=("${kept[@]}")
    if (( compile )) && (( ${#tasks[@]} > 1 )); then
        trees=()
        for c in "${components[@]}"; do trees+=("./${c}/..."); done
        step=$SECONDS
        # shellcheck source=/dev/null
        if ! (set +euo pipefail; source "${envs[${components[0]}]}" && set -e && go build "${trees[@]}") > "${dir}/build.log" 2>&1; then
            echo "gates: ${components[*]} do not compile:" >&2
            cat "${dir}/build.log" >&2
            exit 1
        fi
        took "build ${components[*]}" "$step"
    fi
    declare -A variants=() shared=()
    for task in "${tasks[@]}"; do
        read -r target recipe _ <<< "$task"
        case "$recipe" in test | race | test-lysdebug) ;; *) continue ;; esac
        variant="${target%%/*} ${recipe}"
        variants[$variant]+=" ${pkgs[$task]-./...}"
        shared[$variant]=$(( ${shared[$variant]-0} + 1 ))
    done
    while read -r c recipe; do
        if (( shared["$c $recipe"] < 2 )); then continue; fi
        read -ra packages <<< "${variants["$c $recipe"]}"
        mapfile -t packages < <(printf '%s\n' "${packages[@]}" | sort -u)
        step=$SECONDS
        # shellcheck source=/dev/null
        if ! (
            set +euo pipefail
            source "${envs[$c]}"
            set -euo pipefail
            cd "$c" &&
                testbuild "$recipe" &&
                go list -test -export "${build[@]}" "${packages[@]}" > /dev/null
        ) > "${dir}/prebuild.log" 2>&1; then
            echo "gates: the test packages ${c} ${recipe} shares between its parts do not compile:" >&2
            cat "${dir}/prebuild.log" >&2
            exit 1
        fi
        took "${c} ${recipe} prebuild" "$step"
    done < <(printf '%s\n' "${!variants[@]}" | sort)
    memory=$(awk '/^MemAvailable:/ { print int($2 / 3145728) }' /proc/meminfo)
    slots=$(( memory < $(nproc) ? memory : $(nproc) ))
    slots=$(( slots > 0 ? slots : 1 ))
    mapfile -t tasks < <(printf '%s\n' "${tasks[@]}" | awk '{ print ($2 == "race" ? 0 : $2 == "lint" ? 1 : $2 ~ /^test/ ? 2 : 3), $0 }' | sort -s -k1,1n | cut -d' ' -f2-)
    echo "gates: ready in $((SECONDS - start))s, running ${#tasks[@]} recipes, ${slots} at a time"
    log() { printf '%s/%s.log' "$dir" "${1//[\/ ]/-}"; }
    failed=()
    reap() {
        local pid status=0 task
        wait -n -p pid "${!running[@]}" || status=$?
        task=${running[$pid]}
        unset "running[$pid]"
        if (( status == 0 )); then
            printf 'ok    %-40s %4ss\n' "$task" "$((SECONDS - started[$pid]))"
        else
            printf 'FAIL  %-40s %4ss  exit %s\n' "$task" "$((SECONDS - started[$pid]))" "$status"
            failed+=("$task")
        fi
    }
    for task in "${tasks[@]}"; do
        while (( ${#running[@]} >= slots )); do reap; done
        read -r target recipe _ <<< "$task"
        c=${target%%/*}
        (
            set +euo pipefail
            # shellcheck source=/dev/null
            source "${envs[$c]}"
            unset LYS_TEST_PACKAGES LYS_TEST_RUN LYS_TEST_SKIP
            if [[ -v pkgs[$task] ]]; then export LYS_TEST_PACKAGES="${pkgs[$task]}"; fi
            if [[ -v runs[$task] ]]; then export LYS_TEST_RUN="${runs[$task]}"; fi
            if [[ -v skips[$task] ]]; then export LYS_TEST_SKIP="${skips[$task]}"; fi
            exec just --justfile "${c}/justfile" --working-directory "$c" "$recipe"
        ) > "$(log "$task")" 2>&1 &
        running[$!]=$task
        started[$!]=$SECONDS
    done
    while (( ${#running[@]} )); do reap; done
    if [[ "${GITHUB_ACTIONS-}" == true ]]; then
        for task in "${tasks[@]}"; do
            echo "::group::${task}"
            cat "$(log "$task")"
            echo "::endgroup::"
        done
        logs=()
        for task in "${failed[@]}"; do logs+=("$(log "$task")"); done
        .github/actions/go-cache-save/reached "${logs[@]}"
    fi
    for task in "${failed[@]}"; do
        printf '\n===== %s =====\n' "$task"
        cat "$(log "$task")"
    done
    printf '\ngates: %d recipes, %d failed, %ss wall clock\n' "${#tasks[@]}" "${#failed[@]}" "$((SECONDS - start))"
    (( ${#failed[@]} == 0 ))

# Build flake packages: `just packages lys-wm lys-shell`.
[positional-arguments]
[script("bash")]
packages +names:
    set -euo pipefail
    attrs=()
    for name in "$@"; do attrs+=(".#${name}"); done
    nix build -L --no-link "${attrs[@]}"

# The components and CI jobs a change since base touches, imports included.
affected base="origin/main":
    go run ./ci/affected -base {{ base }}

# The repository's own gate, its parts at the same time: a tidy go.mod, the CI
# helpers' and shell tools' tests and lint, nix/go-packages.json matching the tree, the reference
# of lysctl matching what its nouns declare, every
# process start and runtime PATH addition in ci/exec-allowlist.json, every
# literal that names a fact declared once, the NixOS
# modules evaluating, the VM jobs covering every VM check, every Go build
# cache layer a package takes being one the caches job builds, and each package
# hashing only its own sources. Prints each part's result and the wall clock.
[script("bash")]
repository-check:
    set -euo pipefail
    start=$SECONDS
    dir=$(mktemp -d)
    trap 'jobs -pr | xargs -r kill 2>/dev/null; wait; rm -rf "$dir"' EXIT
    declare -A parts=()
    nix develop .#lib -c bash -euo pipefail -c 'go mod tidy -diff && go test ./ci/... && golangci-lint run --config lib/.golangci.yml ./ci/... && go run ./ci/gopackages -check nix/go-packages.json && go run ./ci/issueforms -check && go run ./ctl/reference -check && go run ./ci/execsites ci/exec-allowlist.json' > "${dir}/go" 2>&1 &
    parts[$!]=go
    nix develop .#lib -c go run ./ci/literals > "${dir}/literals" 2>&1 &
    parts[$!]=literals
    nix eval --raw .#nixosModules --apply 'm: builtins.concatStringsSep " " (builtins.attrNames m)' > /dev/null 2> "${dir}/modules" &
    parts[$!]=modules
    just vm-coverage > "${dir}/vm-coverage" 2>&1 &
    parts[$!]=vm-coverage
    just output-coverage > "${dir}/output-coverage" 2>&1 &
    parts[$!]=output-coverage
    nix develop .#lib -c just source-check > "${dir}/sources" 2>&1 &
    parts[$!]=sources
    nix develop .#lib -c just tools-check > "${dir}/tools" 2>&1 &
    parts[$!]=tools
    just cold-path-check > "${dir}/cold-path" 2>&1 &
    parts[$!]=cold-path
    failed=0
    while (( ${#parts[@]} )); do
        status=0
        wait -n -p pid "${!parts[@]}" || status=$?
        part=${parts[$pid]}
        unset "parts[$pid]"
        if (( status == 0 )); then
            printf 'ok    %-12s %4ss\n' "$part" "$((SECONDS - start))"
            continue
        fi
        printf 'FAIL  %-12s %4ss  exit %s\n' "$part" "$((SECONDS - start))" "$status"
        cat "${dir}/${part}"
        failed=1
    done
    printf 'repository-check: %ss wall clock\n' "$((SECONDS - start))"
    (( failed == 0 ))

# Test the shell tools of ci/tools.
[private]
[script("bash")]
tools-check:
    set -euo pipefail
    for test in ci/tools/tests/*.sh; do "$test"; done

# Fail unless every package, dev shell and check of the flake evaluates on
# system, in nix-eval-jobs' workers within one memory budget.
[script("bash")]
outputs-check system:
    set -euo pipefail
    just eval-jobs 'flake: { packages = flake.outputs.packages.{{ system }}; devShells = flake.outputs.devShells.{{ system }}; checks = flake.outputs.checks.{{ system }}; }' > /dev/null

# Fail unless the VM jobs of ci/components.json run every NixOS VM check of the
# flake on x86_64-linux, each once, and name no check the flake lacks.
[private]
[script("bash")]
vm-coverage:
    set -euo pipefail
    # shellcheck disable=SC2016
    flake=$(nix eval --json .#checks.x86_64-linux --apply 'checks: builtins.filter (name: checks.${name} ? driver) (builtins.attrNames checks)')
    problems=$(jq -r -n --argjson flake "$flake" --slurpfile components ci/components.json '
        [$components[0].components[] | .vms[]?[]] as $ci
        | ($flake - $ci | map("vm-coverage: the flake VM check \(.) is in no VM job of ci/components.json"))
        + ($ci - $flake | map("vm-coverage: ci/components.json runs \(.), which is no VM check of the flake on x86_64-linux"))
        + ($ci | group_by(.) | map(select(length > 1) | "vm-coverage: ci/components.json runs \(.[0]) in \(length) jobs"))
        | .[]
    ')
    if [[ -n "$problems" ]]; then
        printf '%s\n' "$problems" >&2
        exit 1
    fi

# Fail unless the components with Go suites that ci/components.json marks
# "no-outputs" are the ones without a package or a check but VM ones in the
# flake, on both systems: CI plans no build for those, and the build of any
# other one alone would pick nothing.
[private]
[script("bash")]
output-coverage:
    set -euo pipefail
    # shellcheck disable=SC2016
    problems=$(nix eval --impure --raw --expr '
      let
        flake = builtins.getFlake "git+file://${toString ./.}";
        inherit (flake.inputs.nixpkgs) lib;
        inherit (lib.importJSON "${flake}/ci/components.json") components;
        owner = import "${flake}/ci/output-owner.nix" { inherit lib; components = lib.attrNames components; };
        outputs = system:
          map (lib.removePrefix "lys-") (lib.filter (lib.hasPrefix "lys-") (lib.attrNames flake.packages.${system}))
          ++ lib.attrNames (lib.filterAttrs (_: check: !(check ? driver)) flake.checks.${system});
        problems = system:
          let owners = map owner (outputs system);
          in lib.concatLists (lib.mapAttrsToList (name: c:
            let marked = c.no-outputs or false; has = lib.elem name owners;
            in lib.optional ((c ? gates || c ? race) && marked == has)
              "output-coverage: ${name} ${if has then "has" else "lacks"} outputs on ${system}, against its no-outputs in ci/components.json\n") components);
      in lib.concatStrings (lib.concatMap problems [ "x86_64-linux" "aarch64-linux" ])
    ')
    if [[ -n "$problems" ]]; then
        printf '%s\n' "$problems" >&2
        exit 1
    fi

# Fail unless the Go build cache layers of the caches stage, `just build-caches`,
# are exactly the ones the packages' derivations take, and the module cache is in
# their closure: a commit that changes go.mod pays the cold path once, in the
# caches job, and a layer the packages take while the stage does not build it
# tells that a lane build would compile it cold instead.
[private]
[script("bash")]
cold-path-check:
    set -euo pipefail
    system=$(nix eval --impure --raw --expr builtins.currentSystem)
    dir=$(mktemp -d)
    trap 'rm -rf "$dir"' EXIT
    caches=$(nix eval --raw ".#packages.${system}.lys-go-build-caches.drvPath")
    requisites=$(nix-store -qR "$caches")
    nix-store -q --references "$caches" | grep 'lys-go-build-cache-.*\.drv$' | sort -u > "$dir/staged"
    # shellcheck disable=SC2016
    nix eval --json ".#packages.${system}" --apply 'ps: builtins.listToAttrs (map (name: { inherit name; value = ps.${name}.drvPath; }) (builtins.filter (name: (ps.${name} ? passthru) && (ps.${name}.passthru ? goBuildCaches)) (builtins.attrNames ps)))' > "$dir/packages"
    : > "$dir/taken"
    while read -r drv; do
        nix-store -q --references "$drv" | grep 'lys-go-build-cache-.*\.drv$' >> "$dir/taken" || true
    done < <(jq -r '.[]' "$dir/packages")
    sort -u -o "$dir/taken" "$dir/taken"
    failed=0
    while read -r layer; do
        if ! grep -qxF "$layer" "$dir/staged"; then
            echo "cold-path-check: ${layer##*/} is a layer a package's build takes and the caches stage does not build, so a lane build compiles it cold" >&2
            failed=1
        fi
    done < "$dir/taken"
    while read -r layer; do
        if ! grep -qxF "$layer" "$dir/taken"; then
            echo "cold-path-check: ${layer##*/} is a layer the caches stage builds and no package's build takes, so the cold path pays for it" >&2
            failed=1
        fi
    done < "$dir/staged"
    for required in lys-go-module-cache lys-go-modules lys-go-base-module-cache lys-go-base-modules; do
        if ! grep -q -- "-$required\(-\|\.drv$\)" <<< "$requisites"; then
            echo "cold-path-check: the caches stage does not build $required, which every layer reads" >&2
            failed=1
        fi
    done
    (( failed == 0 ))

# Fail unless every package's derivation hashes only what it builds from, in a
# copy of the tree: touching every file under docs/ changes no package, and
# touching a Go package changes exactly the packages whose Go targets import it
# (as go list sees them) and the packages built on those.
[private]
[script("bash")]
source-check:
    set -euo pipefail
    system=$(nix eval --impure --raw --expr builtins.currentSystem)
    tree=$(mktemp -d)
    trap 'rm -rf "$tree"' EXIT
    rev=$(git stash create)
    git archive "${rev:-HEAD}" | tar -x -C "$tree"
    cd "$tree"
    git init -q
    git add -A
    export CGO_ENABLED=0
    drvs() { nix eval --json ".#packages.${system}" --apply 'builtins.mapAttrs (_: p: p.drvPath)'; }
    # shellcheck disable=SC2016
    targets=$(nix eval --json ".#packages.${system}" --apply 'ps: builtins.mapAttrs (_: p: { packages = (p.subPackages or [ ]) ++ p.goPackages; tests = p.goTests; }) (builtins.removeAttrs ps (builtins.filter (name: !(ps.${name} ? goTests)) (builtins.attrNames ps)))')
    declare -A deps=()
    for attr in $(jq -r 'keys[]' <<< "$targets"); do
        mapfile -t packages < <(jq -r --arg attr "$attr" '.[$attr].packages[] | "./" + .' <<< "$targets")
        mapfile -t tests < <(jq -r --arg attr "$attr" '.[$attr].tests[] | "./" + .' <<< "$targets")
        list=""
        if (( ${#packages[@]} )); then list+=$(go list -deps -f '{{{{.Dir}}' "${packages[@]}")$'\n'; fi
        if (( ${#tests[@]} )); then list+=$(go list -deps -test -f '{{{{.Dir}}' "${tests[@]}"); fi
        deps[$attr]=$(sort -u <<< "$list")
    done
    changed() { jq -r -n --argjson before "$1" --argjson after "$2" '[$before | keys[] | select($before[.] != $after[.])] | join(" ")'; }
    # shellcheck disable=SC2016
    layers=$(nix eval --json ".#packages.${system}" --apply 'ps: builtins.concatStringsSep " " (map (l: l.name) (builtins.concatMap (p: if p ? passthru && p.passthru ? goBuildCaches then p.passthru.goBuildCaches else [ ]) (builtins.attrValues ps)))')
    before=$(drvs)
    mapfile -d '' docs < <(git ls-files -z docs)
    for file in "${docs[@]}"; do printf '\n' >> "$file"; done
    # The first package's tests import a module the tree imports already.
    imported=$(jq '.[keys_unsorted[0]].testExternal += [[.[] | .external[]?, .testExternal[]? | select(contains("."))] | last]' nix/go-packages.json)
    printf '%s\n' "$imported" > nix/go-packages.json
    after=$(drvs)
    failed=0
    if [[ -n "$(changed "$before" "$after")" ]]; then
        printf 'source-check: touching docs/ and importing a listed module in one more test changed %s\n' "$(changed "$before" "$after")" >&2
        failed=1
    fi
    for package in polkit/cmd/lys-polkit desktop/i18n; do
        before=$after
        mapfile -t files < <(git ls-files -- "$package" | grep -E "^${package}/[^/]+\.go$" | grep -v '_test\.go$')
        if (( ! ${#files[@]} )); then
            printf 'source-check: %s holds no Go file to touch\n' "$package" >&2
            exit 1
        fi
        file=${files[0]}
        printf '\n' >> "$file"
        after=$(drvs)
        importers=()
        for attr in "${!deps[@]}"; do
            if grep -qxF "${tree}/${package}" <<< "${deps[$attr]}"; then importers+=("$(jq -r --arg attr "$attr" '.[$attr]' <<< "$before")"); fi
        done
        want=()
        for attr in $(jq -r 'keys[]' <<< "$before"); do
            requisites=$(nix-store --query --requisites "$(jq -r --arg attr "$attr" '.[$attr]' <<< "$before")")
            for drv in "${importers[@]}"; do
                if grep -qxF "$drv" <<< "$requisites"; then want+=("$attr"); break; fi
            done
        done
        all=" $(changed "$before" "$after") "
        got=$(tr -s ' ' <<< "${all/ lys-go-build-caches / }")
        got=${got# }
        got=${got% }
        if [[ -z "$got" || "$got" != "${want[*]}" ]]; then
            printf 'source-check: touching %s changed [%s], want [%s]\n' "$file" "$got" "${want[*]}" >&2
            failed=1
        fi
        # The caches package takes every layer the packages seed, so a package
        # that seeds one changes it as well: it hashes no source of its own, and
        # the comparison above leaves it out.
        if [[ " $layers " == *" lys-go-build-cache-${package//\//-}-"* && "$all" != *" lys-go-build-caches "* ]]; then
            printf 'source-check: touching %s left lys-go-build-caches unchanged, though it takes every layer a package seeds\n' "$file" >&2
            failed=1
        fi
    done
    (( failed == 0 ))

# Write nix/go-packages.json: each Go package's imports within the module and
# from outside it, and its embedded files, which the packages' filtered sources
# and Go build caches in nix/go.nix follow.
go-packages:
    go run ./ci/gopackages nix/go-packages.json

# Write the issue forms' area dropdown and the labeler's map from the
# issue-areas of ci/components.json.
issue-forms:
    go run ./ci/issueforms

# Print the gh commands that create the label of each issue area of
# ci/components.json, or update the one that exists.
issue-labels:
    go run ./ci/issueforms -labels

# Fail, showing the diff, when go.mod or go.sum is not tidy.
tidy-check:
    go mod tidy -diff

# Update the Go dependencies to their latest versions, then the vendor hash.
update:
    go get -u ./...
    go mod tidy
    just vendor-hash

# Set the vendorHash of nix/go.nix and nix/go-base-modules.nix to the hashes of the modules go.sum pins.
vendor-hash:
    ci/tools/bin/vendor-hash nix/go-base-modules.nix .#lys-polkit.baseGoModules
    ci/tools/bin/vendor-hash nix/go.nix .#lys-polkit.goModules

# A release tag's workflow builds every component's packages. Each recipe tags
# the current commit, refusing anything but a clean default branch CI passed.

# Tag the current commit as the next patch release and push the tag.
release-patch:
    ci/tools/bin/release patch

# Tag the current commit as the next minor release and push the tag.
release-minor:
    ci/tools/bin/release minor

# Tag the current commit as the next major release and push the tag.
release-major:
    ci/tools/bin/release major
