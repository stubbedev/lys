#!/usr/bin/env bash
set -euo pipefail

usage() {
	echo "usage: test.sh [--skip PATTERN] [--default FLAGS] [GO_TEST_ARG...]" >&2
	exit 2
}

skip=
default=-shuffle=on
while (($# > 0)); do
	case $1 in
	--skip)
		(($# >= 2)) || usage
		skip=$2
		shift 2
		;;
	--default)
		(($# >= 2)) || usage
		default=$2
		shift 2
		;;
	*) break ;;
	esac
done
if [[ -n ${LYS_TEST_SKIP-} ]]; then
	skip=${skip:+$skip|}$LYS_TEST_SKIP
fi

set -o noglob
# shellcheck disable=SC2086
exec go test -run "${LYS_TEST_RUN-}" -skip "$skip" ${LYS_TEST_ARGS-$default} ${LYS_TEST_PACKAGES:-./...} "$@"
