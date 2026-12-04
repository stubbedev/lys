#!/bin/bash
set -euo pipefail

mirror="${1:?usage: initramfs-tools-image.sh <ubuntu mirror URI>}"

step() {
	echo "initramfs-tools: $1" >&2
}

fail() {
	step "$1"
	exit 1
}

bounded() {
	local limit="$1" name="$2"
	shift 2
	step "${name}"
	local start="${SECONDS}" rc=0
	timeout --kill-after=10 "${limit}" "$@" || rc=$?
	case "${rc}" in
	0) step "${name}: done in $((SECONDS - start))s" ;;
	124 | 137) fail "${name} did not finish within ${limit}s" ;;
	*) fail "${name} failed with exit ${rc}" ;;
	esac
}

export DEBIAN_FRONTEND=noninteractive

step "pointing apt at ${mirror}"
sed -i -E "s#^URIs: .*#URIs: ${mirror}#" /etc/apt/sources.list.d/ubuntu.sources
printf '%s\n' 'Acquire::Retries "3";' 'Acquire::http::Timeout "30";' 'Acquire::https::Timeout "30";' >/etc/apt/apt.conf.d/99lys-timeouts

bounded 60 "apt-get update from ${mirror}" apt-get update -qq --error-on=any
bounded 120 "apt-get install from ${mirror}" apt-get install -qq -y --no-install-recommends initramfs-tools linux-image-virtual zstd

step "checking plymouth is not installed"
if dpkg -s plymouth >/dev/null 2>&1; then
	fail "plymouth is installed alongside lys-splash"
fi

step "installing the compat output"
cp -dRf /compat/. /usr/

kernels=(/lib/modules/*)
if [ "${#kernels[@]}" != 1 ] || [ ! -d "${kernels[0]}" ]; then
	fail "want one kernel in /lib/modules, have: ${kernels[*]}"
fi
kernel="${kernels[0]##*/}"

bounded 60 "mkinitramfs for ${kernel}" mkinitramfs -o /tmp/initrd.img "${kernel}"
bounded 30 "lsinitramfs" sh -c 'lsinitramfs /tmp/initrd.img >/tmp/files'

step "checking the image's files"
for want in usr/bin/lys-splash usr/bin/plymouth usr/sbin/plymouthd \
	scripts/init-premount/lys-splash scripts/init-bottom/lys-splash scripts/panic/lys-splash; do
	grep -qx "${want}" /tmp/files || fail "the image has no ${want}"
done

root="$(mktemp -d)"
bounded 30 "unmkinitramfs" unmkinitramfs /tmp/initrd.img "${root}"
main="${root}/main"
[ -d "${main}" ] || main="${root}"

step "checking the scripts' order and the plymouthd link"
for phase in init-premount init-bottom panic; do
	grep -q "/scripts/${phase}/lys-splash" "${main}/scripts/${phase}/ORDER" || fail "scripts/${phase}/ORDER does not run lys-splash"
done
[ "$(readlink -f "${main}/usr/sbin/plymouthd")" = "$(readlink -f "${main}/usr/bin/lys-splash")" ] || fail "plymouthd does not lead to lys-splash"

# shellcheck disable=SC2016
bounded 30 "plymouth --ping in the image, want exit 3 with no daemon" \
	bash -c 'rc=0; chroot "$1" /usr/bin/plymouth --ping || rc=$?; [ "${rc}" = 3 ] || { echo "plymouth --ping exited ${rc}" >&2; exit 1; }' bash "${main}"

step "the image holds lys-splash"
