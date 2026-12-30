# shellcheck shell=bash
# The scenes of the manual, one function each. run.sh gives every scene a
# session of its own.

# editor opens one with a program in it, and has it do what $1 says. A floating
# terminal is as large as its window and not as its text.
editor() {
    launch foot foot -o resize-by-cells=no nvim -c "set number laststatus=0 tabstop=4${1:-}" "$HOME/Projects/weather/main.go"
}

# two_windows opens a folder of pictures beside an editor.
two_windows() {
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    editor
}

scene_desktop() {
    launch dev.stubbe.lys.files lys-files "$HOME/Pictures/Hiking"
    editor ' | norm 13G'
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
    two_windows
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
    two_windows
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
    click 602 795
    shot login-accessibility 1.5 '480,590 480x260'
}

# wm_config takes the window manager's config from its input and loads it.
wm_config() {
    mkdir -p "$HOME/.config/lys-wm"
    cat >"$HOME/.config/lys-wm/config.yaml"
    lysctl compositor reload >/dev/null || return 0
}

scene_notice() {
    two_windows
    wm_config <<END
gaps: {inner: wide, outer: 0}
END
    shot wm-notice 2 '0,0 1440x450'
}

scene_scratchpad() {
    wm_config <<END
scratchpads:
  term: {size: 60%x50%}
END
    launch foot foot bash -i
    lysctl window move-to-scratchpad term >/dev/null
    two_windows
    sleep 1
    lysctl workspace scratchpad term >/dev/null
    sleep 1
    wtype 'lysctl workspace scratchpads' -k Return
    shot wm-scratchpad 2
}

scene_switcher() {
    nested
    two_windows
    lysctl window move-to-workspace 2 >/dev/null
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Documents/Trip plan.md"
    sleep 1
    outside docshots switch 6 &
    outside shot wm-switcher 2 '540,450 1800x900'
}

scene_titlebar() {
    wm_config <<END
titlebars:
  floating: true
  side: right
  buttons: [minimize, maximize, close]
END
    two_windows
    lysctl window float on >/dev/null
    shot wm-titlebar 2 '260,220 920x520'
}

scene_shader() {
    nested "shader: /shaders/grayscale.frag"
    two_windows
    outside shot wm-grayscale 3
}

scene_dock() {
    cat >>"$HOME/.config/lys-shell/config.yaml" <<END
dock:
  enabled: true
  pinned: [dev.stubbe.lys.files, dev.stubbe.lys.mail, dev.stubbe.lys.viewer, dev.stubbe.lys.settings, foot]
END
    two_windows
    shot shell-dock 3 '420,760 600x140'
}

scene_markup() {
    cat >>"$HOME/.config/lys-shell/config.yaml" <<END
modules:
  screenshot: {notify: false}
END
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Pictures/Hiking/Dusk over the ridge.jpg"
    sleep 1
    lysctl capture window >/dev/null &
    sleep 2.5
    lysctl workspace focus 2
    click 1340 820
    sleep 2
    click 837 86
    click 1073 86
    click 208 86
    drag 795 357 905 467
    click 97 86
    drag 620 290 775 376
    park
    shot shell-markup 1 '0,60 1440x840'
}

scene_dialogs() {
    two_windows
    launch dev.stubbe.lys.viewer lys-viewer "$HOME/Documents/Trip plan.md"
    lysctl portal show-dialog share-source >/dev/null &
    shot dialog-share 3 '180,170 1080x560'
    wtype -k Escape
    sleep 1
    python3 /src/authenticate.py &
    shot dialog-authenticate 2 '400,230 640x440'
}

scene_sources() {
    lysctl launcher -show search &
    sleep 1.5
    wtype '/files '
    sleep 1
    wtype hik
    wtype -k Down
    shot launcher-source 2.5
    wtype -k Escape
    sleep 0.5
    wl-copy --primary "The forecast says fog until noon."
    lysctl launcher -show selection &
    sleep 1.5
    wtype -M ctrl k -m ctrl
    shot launcher-selection 1.5
}

scene_custom() {
    lysctl config set bar.layout '[{"monitor":"*","left":["dashboard","workspaces","custom-files"],"center":["clock"],"right":["custom-disk","custom-cpu-temp","notifications","power"]}]' >/dev/null
    cat >>"$HOME/.config/lys-shell/config.yaml" <<END
modules:
  custom:
    - {id: files, icon-name: ld-folder-symbolic, left-click: lys-files, format: Files}
    - {id: disk, icon-name: ld-hard-drive-symbolic, command: "echo '41G / 120G'"}
    - {id: cpu-temp, icon-name: ld-thermometer-symbolic, command: "echo '48°C'"}
END
    shot bar-custom 3 '960,0 480x64'
}

scene_toolkit() {
    launch dev.stubbe.lys.ui.settings lys-ui-settings
    lysctl window float on >/dev/null
    shot ui-demo 2 '330,240 780x480'
    close_all
    LYS_UI_INSPECT=1 launch dev.stubbe.lys.ui.settings lys-ui-settings
    sleep 1
    wtype -M ctrl -M shift c -m shift -m ctrl
    sleep 0.5
    click 720 471
    shot ui-inspector 1 '0,60 1440x840'
}

"scene_$SCENE"
