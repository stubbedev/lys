#!/usr/bin/env bash
set -euo pipefail
scripts=$(mktemp -d)
trap 'rm -rf "$scripts"' EXIT
for file in "$@"; do
    if [[ "$file" != *justfile && "$file" != *.just ]]; then
        mkdir -p "$scripts/$(dirname "$file")"
        cp "$file" "$scripts/${file%.sh}.sh"
        continue
    fi
    just --justfile "$file" --dump --dump-format json \
        | jq --raw-output0 --arg file "$file" --from-file "$JUSTFILE_SCRIPTS" \
        | while IFS= read -r -d '' path && IFS= read -r -d '' script; do
            mkdir -p "$scripts/$(dirname "$path")"
            printf '%s\n' "$script" > "$scripts/$path"
        done
done
mapfile -d '' -t checked < <(find "$scripts" -name '*.sh' -printf '%P\0' | sort -z)
cd "$scripts" && shellcheck --norc "${checked[@]}"
