#!/usr/bin/env bash
# Takes the manual's pictures: run.sh OUT [SCENE]... (just docshots). Every
# scene is a session of its own in a sandbox with a made-up home, no network
# and no socket of this machine, so no picture shows what is on it.
set -euo pipefail

out=$(realpath "${1:?the directory to write the pictures to}")
shift
root=$(realpath "$(dirname "${BASH_SOURCE[0]}")/../..")
src=$root/ci/docshots
scenes=("$@")
if [ ${#scenes[@]} -eq 0 ]; then
    mapfile -t scenes < <(sed -n 's/^scene_\([a-z]*\)() {$/\1/p' "$src/scenes.sh")
fi

work=$(mktemp -d)
trap 'rm -rf -- "${work:?}"' EXIT
cd "$root"
lys=${XDG_CACHE_HOME:-$HOME/.cache}/lys-docshots
icons=$lys/share/icons/hicolor/scalable/apps
mkdir -p "$lys/bin" "$lys/share/applications" "$icons"
nix build --out-link "$work/tools" --impure --expr \
    "import $src/tools.nix { pkgs = (builtins.getFlake \"$root\").inputs.nixpkgs.legacyPackages.\${builtins.currentSystem}; }" &
tools=$!
CGO_ENABLED=0 go build -o "$lys/bin/" ./ci/docshots ./ctl/cmd/lysctl ./desktop/cmd/lys-docthumb \
    ./files/cmd/lys-files ./login/cmd/lys-login ./mail/cmd/... ./accounts/cmd/lys-accounts ./secrets/cmd/lys-secrets \
    ./settings/cmd/lys-settings ./shell/cmd/lys-shell ./ui/cmd/lys-ui-settings ./viewer/cmd/lys-viewer ./wm/cmd/lys-wm
wait "$tools"
cp {files,mail,settings,viewer}/resources/dev.stubbe.lys.*.desktop "$lys/share/applications/"
cp {files,mail,settings,viewer}/resources/lys-*.svg "$icons/"
tools=$(realpath "$work/tools")

take() {
    local pictures=$work/$1
    mkdir "$pictures"
    if ! timeout 90 "$tools/bin/bwrap" --unshare-all --die-with-parent --new-session --clearenv \
        --uid 1000 --gid 1000 --hostname lys --proc /proc --dev /dev --perms 1777 --tmpfs /tmp \
        --tmpfs /run --dir /run/dbus --perms 0700 --dir /run/user/1000 --dir /home/sam \
        --ro-bind /nix/store /nix/store --ro-bind "$tools" /tools --symlink /tools/bin /bin \
        --symlink /tools/lib/locale /usr/lib/locale --ro-bind "$src/etc" /etc --ro-bind "$src" /src \
        --ro-bind docs/wm/shaders /shaders --ro-bind "$lys" /lys --bind "$pictures" /out --setenv SCENE "$1" \
        /tools/bin/bash /src/session.sh >"$pictures/session.log" 2>&1; then
        echo "docshots: the scene $1 failed:" >&2
        tail -n 20 "$pictures/session.log" "$pictures"/logs/*.log >&2
        return 1
    fi
    "$tools/bin/python3" "$src/encode.py" "$out" "$pictures"/*.png
}

running=()
for scene in "${scenes[@]}"; do
    take "$scene" &
    running+=("$!")
done
failed=0
for scene in "${running[@]}"; do
    wait "$scene" || failed=1
done
exit "$failed"
