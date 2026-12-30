#!/usr/bin/env bash
# Takes the manual's pictures of single windows: windows.sh OUT (just
# windowshots). Tests draw them without a compositor, of made-up people, dark
# and light.
set -euo pipefail

out=$(realpath "${1:?the directory to write the pictures to}")
cd "$(dirname "${BASH_SOURCE[0]}")/../.."
work=$(mktemp -d)
trap 'rm -rf -- "${work:?}"' EXIT
LYS_TEST_SHOTS=$work go test -count=1 -timeout 5m -run '^TestTheManualShowsTheWindow$' \
    ./agents/internal/client ./agents/internal/tui ./calendar/internal/client ./contacts/internal/client ./notes/internal/client \
    ./settings/internal/settings ./shell/shell/bar
for picture in "$work"/*.png; do
    name=$(basename "$picture" .png)
    nix shell --inputs-from . nixpkgs#libwebp -c cwebp -quiet -q 90 "$picture" -o "$out/$name.webp"
done
