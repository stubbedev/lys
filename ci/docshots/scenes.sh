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

"scene_$SCENE"
