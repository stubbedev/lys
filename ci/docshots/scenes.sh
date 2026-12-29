# shellcheck shell=bash
# The scenes of the manual, one function each. run.sh gives every scene a
# session of its own.

scene_desktop() {
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    launch foot foot nvim -c 'set number laststatus=0 tabstop=4 | norm 13G' "$HOME/Projects/weather/main.go"
    shot wm-tiles 2
    lysctl notification create "Backup finished" "12 files, 4.1 MB" --app Backup >/dev/null
    lysctl notification create "Noor Haddad" "The 13:12 leaves from platform 4. Shall I get the tickets?" --app Messages >/dev/null
    shot shell-notifications 1
    lysctl notification clear --yes
    lysctl bar dashboard
    shot shell-dashboard 2 '0,0 720x725'
    lysctl bar dashboard
}

scene_overview() {
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    launch foot foot nvim -c 'set number laststatus=0 tabstop=4' "$HOME/Projects/weather/main.go"
    lysctl window group tabs
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Documents/Trip plan.md"
    shot wm-tabs 2
    lysctl workspace focus 2
    launch dev.stubbe.lys.settings lys-settings --page theme
    sleep 2
    lysctl workspace focus 1
    lysctl compositor overview on
    shot wm-overview 2
}

scene_launcher() {
    lysctl launcher -show search &
    sleep 1.5
    wtype 'trip plan'
    shot launcher-files 2.5
    wtype -M ctrl a -m ctrl
    wtype '48 km in miles'
    shot launcher-convert 2
    wtype -M ctrl a -m ctrl
    wtype 'Which station is the warmest?'
    sleep 1
    wtype -k Tab
    shot launcher-chat 4
}

scene_dropdowns() {
    local name x area
    while read -r name x area; do
        click "$x" 32
        park
        shot "dropdown-$name" 1.5 "$area"
        wtype -k Escape
        sleep 0.5
    done <<END
bluetooth 1285 960,0 480x320
network 1323 960,0 480x660
clock 720 480,0 480x620
END
    click 1406 32
    shot shell-power-menu 1.5
}

scene_apps() {
    launch dev.stubbe.lys.mail lys-mail-client
    shot mail 4
    close_all
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Pictures/Hiking/North wind.jpg"
    shot viewer 2
    close_all
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Documents/Trip plan.md"
    shot viewer-document 2
    close_all
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    click 1334 141
    click 1300 141
    park
    wtype -k Down -k Right -k Right
    shot files 2
}

scene_settings() {
    launch dev.stubbe.lys.settings lys-settings --page theme
    shot settings-theme 2.5
    close_all
    launch dev.stubbe.lys.settings lys-settings --page bar
    shot settings-bar 2.5
    close_all
    launch dev.stubbe.lys.settings lys-settings --page wm-tiling
    shot settings-tiling 2.5
    close_all
    cat >>"$HOME/.config/lys-shell/config.yaml" <<END
styling:
  palette_base_theme: catppuccin-latte
  palette:
    bg: "#eff1f5"
    surface: "#e6e9ef"
    elevated: "#dce0e8"
    fg: "#4c4f69"
    fg_muted: "#5c5f77"
    primary: "#7287fd"
    red: "#d20f39"
    yellow: "#df8e1d"
    green: "#40a02b"
    blue: "#1e66f5"
END
    lysctl wallpaper set "$HOME/Pictures/Hiking/Morning fog.jpg"
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    launch dev.stubbe.lys.settings lys-settings --page theme
    shot shell-light 3
}

scene_lock() {
    lys-login lock >/out/logs/lock.log 2>&1 &
    shot login-lock 4
}

# page ID NAME takes a page of the settings window.
page() {
    launch dev.stubbe.lys.settings lys-settings --page "$1"
    shot "$2" 4
    close_all
}

scene_pages() {
    page wm-outputs settings-displays
    page wallpaper settings-wallpaper
    page wm-binds settings-keys
    page notifications settings-notifications
    page idle settings-idle
}

scene_apppages() {
    page accounts settings-accounts
    page launcher-ai settings-ai
    page passwords settings-passwords
    page lock settings-lock
    page default-apps settings-default-apps
}

# panel MODE NAME [QUERY] takes the launcher in a mode.
panel() {
    lysctl launcher -show "$1" &
    sleep 1.5
    if [ $# -eq 3 ]; then wtype "$3"; fi
    shot "$2" 2
    wtype -k Escape
    sleep 0.5
}

scene_panels() {
    local text
    for text in "Birch Hut, platform 4, 13:12" "https://stubbedev.github.io/lys/" "lysctl audio volume +5"; do
        lysctl clipboard copy "$text" >/dev/null
        sleep 0.3
    done
    panel clipboard launcher-clipboard
    panel emoji launcher-emoji sun
    panel wallpaper launcher-wallpaper
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Documents/Trip plan.md"
    panel window launcher-windows
}

scene_notices() {
    lysctl notification ask "Restart to finish the update?" "Your windows open again afterwards." \
        --app Updates --action yes=Restart --action no=Later >/dev/null &
    sleep 1
    docshots move 1300 120 1440 900
    shot notification-buttons 1 '960,0 480x260'
    lysctl notification clear --yes
    lysctl notification create "Backup finished" "12 files, 4.1 MB" --app Backup >/dev/null
    lysctl notification create "Noor Haddad" "The 13:12 leaves from platform 4." --app Messages >/dev/null
    sleep 7
    click 1366 32
    park
    shot dropdown-notifications 1.5 '960,0 480x560'
}

# terminal NAME COMMAND... takes a terminal that ran the commands.
terminal() {
    local name=$1 command
    shift
    {
        echo 'sleep 0.5'
        for command in "$@"; do
            printf 'printf "\\033[1;33m$\\033[0m %%s\\n" %q\n%s\necho\n' "$command" "$command"
        done
        echo 'exec sleep 60'
    } >"/tmp/$name.sh"
    launch foot foot bash "/tmp/$name.sh"
    shot "$name" 2.5 '0,60 860x480'
    close_all
}

scene_terminal() {
    terminal ctl-first-steps "lysctl network status" "lysctl window list" "lysctl media status" "lysctl wifi list"
    terminal ctl-mail "lysctl mail list" "lysctl mail search beds"
}

scene_layouts() {
    lysctl workspace arrange scroll >/dev/null
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    launch foot foot nvim -c 'set number laststatus=0 tabstop=4' "$HOME/Projects/weather/main.go"
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Documents/Trip plan.md"
    shot wm-scrolling 2
    lysctl workspace arrange tree >/dev/null
    lysctl window float on >/dev/null
    shot wm-floating 2
}

scene_write() {
    launch dev.stubbe.lys.mail lys-mail-client \
        'mailto:noor@example.org?subject=Train%20on%20Friday&body=Yes%20please%2C%20two%20tickets.%20See%20you%20on%20platform%204%20at%20one.'
    shot mail-compose 4
    close_all
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    wtype -M ctrl a -m ctrl
    sleep 0.5
    wtype -k Menu
    shot files-menu 2
}

scene_greeter() {
    mkdir -p /tmp/sessions
    printf '[Desktop Entry]\nName=lys\nExec=true\nType=Application\n' >/tmp/sessions/lys.desktop
    GREETD_SOCK=/tmp/greetd.sock lys-login greet --no-xsessions --sessions /tmp/sessions --state /tmp/greeter \
        --config "$HOME/.config/lys-shell/config.yaml" >/out/logs/greeter.log 2>&1 &
    shot login-greeter 4
}

"scene_$SCENE"
