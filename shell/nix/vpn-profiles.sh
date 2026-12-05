# shellcheck shell=bash
set -euo pipefail
shopt -s nullglob
export LC_ALL=C

declared=$LYS_SHELL_VPN_PROFILES
connections=$LYS_SHELL_VPN_CONNECTIONS
records=$STATE_DIRECTORY
from_file=$LYS_SHELL_VPN_FROM_FILE
one_line=$LYS_SHELL_VPN_ONE_LINE
backslash=\\

load=()
reload=false
failed=false

secret() {
  local raw size
  if ! raw=$(cat -- "$1" && printf x) || ! size=$(wc -c <"$1"); then
    echo "lys-shell-vpn-profiles: cannot read $1" >&2
    return 1
  fi
  raw=${raw%x}
  if [[ $size -ne ${#raw} ]]; then
    echo "lys-shell-vpn-profiles: $1 holds a NUL byte" >&2
    return 1
  fi
  raw=${raw%$'\n'}
  if [[ ! $raw =~ ^($one_line)$ ]]; then
    echo "lys-shell-vpn-profiles: $1 is not one line without surrounding whitespace" >&2
    return 1
  fi
  printf '%s' "${raw//"$backslash"/"$backslash$backslash"}"
}

render() {
  local line value
  while IFS= read -r line; do
    value=${line#*=}
    if [[ $line != *=* || $value != "$from_file"* ]]; then
      printf '%s\n' "$line"
      continue
    fi
    value=$(secret "${value#"$from_file"}") || return 1
    printf '%s=%s\n' "${line%%=*}" "$value"
  done <"$1"
}

for source in "$declared"/*.nmconnection; do
  name=${source##*/}
  target=$connections/$name
  rendered=$(mktemp "$records/.$name.XXXXXX")
  if ! render "$source" >"$rendered"; then
    rm "$rendered"
    echo "lys-shell-vpn-profiles: not writing $target" >&2
    failed=true
    continue
  fi
  if [[ -e $target ]]; then
    if cmp -s "$rendered" "$target"; then
      mv -fT "$rendered" "$records/$name"
      continue
    fi
    if [[ ! -e $records/$name ]] || ! cmp -s "$target" "$records/$name"; then
      rm "$rendered"
      echo "keeping $target: it changed since lys-shell wrote it"
      continue
    fi
  fi
  staged=$(mktemp "$connections/.$name.XXXXXX")
  cat "$rendered" >"$staged"
  mv -fT "$staged" "$target"
  mv -fT "$rendered" "$records/$name"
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
if [[ $failed == true ]]; then
  exit 1
fi
