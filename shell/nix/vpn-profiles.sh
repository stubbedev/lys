# shellcheck shell=bash
set -euo pipefail
shopt -s nullglob

declared=$LYS_SHELL_VPN_PROFILES
connections=/etc/NetworkManager/system-connections
records=$STATE_DIRECTORY

load=()
reload=false

record() {
  cp "$1" "$records/.$2.tmp"
  mv -fT "$records/.$2.tmp" "$records/$2"
}

for source in "$declared"/*.nmconnection; do
  name=${source##*/}
  target=$connections/$name
  if [[ -e $target ]]; then
    if cmp -s "$source" "$target"; then
      record "$source" "$name"
      continue
    fi
    if [[ ! -e $records/$name ]] || ! cmp -s "$target" "$records/$name"; then
      echo "keeping $target: it changed since lys-shell wrote it"
      continue
    fi
  fi
  staged=$(mktemp "$connections/.$name.XXXXXX")
  cat "$source" >"$staged"
  mv -fT "$staged" "$target"
  record "$source" "$name"
  load+=("$target")
done

for written in "$records"/*.nmconnection; do
  name=${written##*/}
  if [[ -e $declared/$name ]]; then
    continue
  fi
  target=$connections/$name
  if [[ -e $target ]] && ! cmp -s "$target" "$written"; then
    echo "keeping $target: it is no longer declared, but it changed since lys-shell wrote it"
  else
    rm -f "$target"
    reload=true
  fi
  rm "$written"
done

if [[ ${#load[@]} -gt 0 ]]; then
  nmcli connection load "${load[@]}"
fi
if [[ $reload == true ]]; then
  nmcli connection reload
fi
