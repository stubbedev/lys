#!/usr/bin/env bash
# Runs inside the sandbox of run.sh: starts the desktop and takes its pictures.
set -euo pipefail

width=1440 height=900 scale=2
export HOME=/home/sam USER=sam LOGNAME=sam XDG_RUNTIME_DIR=/run/user/1000 LANG=en_US.UTF-8 TZ=Europe/Copenhagen
export PATH=/lys/bin:/tools/bin XDG_DATA_DIRS=/lys/share:/tools/share XKB_CONFIG_ROOT=/tools/share/X11/xkb
export DBUS_SYSTEM_BUS_ADDRESS=unix:path=/run/dbus/system_bus_socket DBUS_SESSION_BUS_ADDRESS=unix:path=$XDG_RUNTIME_DIR/bus
export XDG_CURRENT_DESKTOP=lys-wm XCURSOR_THEME=Adwaita TERMINAL=foot SSL_CERT_FILE=/tmp/mail.pem
export GI_TYPELIB_PATH=/tools/lib/girepository-1.0
cd "$HOME"

until_ok() {
    for _ in $(seq 100); do
        if "$@" >/dev/null 2>&1; then return 0; fi
        sleep 0.1
    done
    echo "gave up waiting for: $*" >&2
    return 1
}

# shot NAME SECONDS [X,Y WxH] waits for the scene to settle and takes it.
shot() {
    sleep "$2"
    if [ $# -eq 3 ]; then
        grim -g "$3" "/out/$1.png"
    else
        grim -o DOCS "/out/$1.png"
    fi
}

click() { docshots click "$1" "$2" "$width" "$height"; }
park() { docshots move "$((width - 2))" "$((height - 2))" "$width" "$height"; }

launch() {
    local app_id=$1
    shift
    "$@" >"/out/logs/$app_id.log" 2>&1 &
    until_ok eval "lysctl window list | grep -q '$app_id'"
}

no_windows() {
    [ -z "$(lysctl window list)" ]
}

close_all() {
    local id
    for id in $(lysctl window list --json | python3 -c 'import json,sys; [print(w["id"]) for w in json.load(sys.stdin)]'); do
        lysctl window close "$id" >/dev/null
    done
    until_ok no_windows
}

mkdir -p /out/logs
dbus-daemon --config-file=/etc/bus.conf --address="$DBUS_SYSTEM_BUS_ADDRESS" --fork --nopidfile
dbus-daemon --config-file=/etc/bus.conf --address="$DBUS_SESSION_BUS_ADDRESS" --fork --nopidfile
python3 /src/home.py /tmp/mail
cp -R /src/config "$HOME/.config"
python3 /src/services.py >/out/logs/services.log 2>&1 &
docshots imap 127.0.0.1:1993 sam@example.org sesame /tmp/mail /tmp/mail.pem 2>/out/logs/imap.log &
until_ok grep -q ready /out/logs/services.log
until_ok test -s /tmp/mail.pem

lys-wm --backend headless --renderer soft >/out/logs/wm.log 2>&1 &
until_ok test -S "$XDG_RUNTIME_DIR/wayland-0"
export WAYLAND_DISPLAY=wayland-0
until_ok eval "find $XDG_RUNTIME_DIR/lys-wm -type s | grep -q ."
LYS_WM_SOCKET=$(find "$XDG_RUNTIME_DIR/lys-wm" -type s | head -n 1)
export LYS_WM_SOCKET
lysctl output create "$((width * scale))x$((height * scale))" --scale "$scale" --name DOCS >/dev/null
lysctl output disable HEADLESS-1
lysctl workspace focus 1
lysctl icon setup >/dev/null
exec 3< <(printf sesame)
lys-secrets -unlock-fd 3 >/out/logs/secrets.log 2>&1 &
lys-shell shell >/out/logs/shell.log 2>&1 &
until_ok eval "lysctl bar list | grep -q ."
until_ok grep -q "login collection was" /out/logs/secrets.log
for protocol in imap smtp; do
    printf sesame | lysctl secret set "Mail" - -a xdg:schema=dev.stubbe.lys.Mail.Password -a account=home -a "protocol=$protocol"
done
lys-mail -body-parser /lys/bin/lys-mail-body >/out/logs/mail.log 2>&1 &
until_ok eval "lysctl mail list | grep -q Birch"
park

# shellcheck source=/dev/null
source /src/scenes.sh
