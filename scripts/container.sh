#!/usr/bin/env bash
set -euo pipefail

usage() {
	echo "usage: container.sh [--gpu] [--shm SIZE] [--node PATH]... [--forward VAR]... [--alias NAME=VAR]... COMPONENT RECIPE MEMORY [-- DOCKER_ARG...]" >&2
	exit 2
}

gpu=0
shm=1g
nodes=()
forward=(LYS_TEST_PACKAGES LYS_TEST_RUN LYS_TEST_SKIP LYS_TEST_ARGS)
aliases=()
while (($# > 0)); do
	case $1 in
	--gpu)
		gpu=1
		nodes+=(/dev/dri/renderD* /dev/nvidia*)
		shift
		;;
	--shm)
		(($# >= 2)) || usage
		shm=$2
		shift 2
		;;
	--node)
		(($# >= 2)) || usage
		nodes+=("$2")
		shift 2
		;;
	--forward)
		(($# >= 2)) || usage
		forward+=("$2")
		shift 2
		;;
	--alias)
		(($# >= 2)) || usage
		[[ $2 == ?*=?* ]] || usage
		aliases+=("$2")
		shift 2
		;;
	-*) usage ;;
	*) break ;;
	esac
done
(($# >= 3)) || usage
component=$1
recipe=$2
memory=$3
shift 3
if (($# > 0)); then
	[[ $1 == -- ]] || usage
	shift
fi

root=$(git rev-parse --show-toplevel)
volume="lys-${component}-go"
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT

nix print-dev-env --accept-flake-config "${root}#${component}" >"$dir/env.sh"
printf 'root:x:0:0::/root:/bin/sh\nlys-%s:x:%s:%s::/go/home:/bin/sh\n' "$component" "$(id -u)" "$(id -g)" >"$dir/passwd"
printf 'root:x:0:\nlys-%s:x:%s:\n' "$component" "$(id -g)" >"$dir/group"
bash=$(nix build --inputs-from "$root" --no-link --print-out-paths nixpkgs#bash^out)/bin/bash
certs=$(nix build --inputs-from "$root" --no-link --print-out-paths nixpkgs#cacert^out)/etc/ssl/certs/ca-bundle.crt
docker volume create "$volume" >/dev/null
docker run --rm -v "$volume:/go" debian:trixie-slim chown "$(id -u):$(id -g)" /go

host=()
for node in "${nodes[@]}"; do
	[[ -c $node ]] && host+=(--device "$node" --group-add "$(stat -c %g "$node")")
done
if ((gpu)) && [[ -e /run/opengl-driver ]]; then
	host+=(-v /run/opengl-driver:/run/opengl-driver:ro)
fi
for var in "${forward[@]}"; do
	[[ -v $var ]] && host+=(-e "$var")
done

# shellcheck disable=SC2016
inner='source /env.sh
set -euo pipefail
export HOME=/go/home GOMODCACHE=/go/mod GOCACHE=/go/cache GOLANGCI_LINT_CACHE=/go/lint TMPDIR=/tmp
unset XDG_RUNTIME_DIR WAYLAND_DISPLAY DISPLAY DBUS_SESSION_BUS_ADDRESS PIPEWIRE_REMOTE PIPEWIRE_RUNTIME_DIR
recipe=$1
shift
for alias in "$@"; do
	source=${alias#*=}
	export "${alias%%=*}=${!source:?"${source} is not set in the dev shell"}"
done
mkdir -p "$HOME"
exec just "$recipe"'

docker run --rm --init --user "$(id -u):$(id -g)" "${host[@]}" "$@" \
	--memory "$memory" --memory-swap "$memory" --pids-limit 4096 --tmpfs "/dev/shm:rw,nosuid,nodev,exec,size=$shm,mode=1777" \
	-v /nix/store:/nix/store:ro -v "$dir/env.sh:/env.sh:ro" -v "$dir/passwd:/etc/passwd:ro" -v "$dir/group:/etc/group:ro" -v "$root:/src" -v "$volume:/go" -w "/src/$component" -e SSL_CERT_FILE="$certs" \
	-e LYS_TEST_HEADLESS=1 debian:trixie-slim "$bash" -c "$inner" docker "$recipe" "${aliases[@]}"
