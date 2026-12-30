---
title: Moving from the old commands
outline: 2
---

<div v-pre>

# Moving from the old commands

Before `lysctl`, the programs of the desktop had commands of their own. These are the ones that are gone, each with the command that does its work now, whose page tells its arguments and options.

[lys-shell](/shell/guide/editing-config#commands-that-lysctl-took-over) and [lys-wm](/wm/config) report a line of their configs that names an old one, with the command to use instead.

## lys-shell

| Before | Now |
| --- | --- |
| `lys-shell audio output-volume` | [`lysctl audio volume`](/ctl/reference/audio#volume) |
| `lys-shell audio output-mute` | [`lysctl audio mute toggle`](/ctl/reference/audio#mute) |
| `lys-shell audio input-volume` | [`lysctl audio volume --input`](/ctl/reference/audio#volume) |
| `lys-shell audio input-mute` | [`lysctl audio mute toggle --input`](/ctl/reference/audio#mute) |
| `lys-shell audio sinks` | [`lysctl audio list`](/ctl/reference/audio#list) |
| `lys-shell audio sources` | [`lysctl audio list --input`](/ctl/reference/audio#list) |
| `lys-shell audio status` | [`lysctl audio status`](/ctl/reference/audio#status) |
| `lys-shell media list` | [`lysctl media list`](/ctl/reference/media#list) |
| `lys-shell media play-pause` | [`lysctl media toggle`](/ctl/reference/media#toggle) |
| `lys-shell media stop` | [`lysctl media stop`](/ctl/reference/media#stop) |
| `lys-shell media next` | [`lysctl media next`](/ctl/reference/media#next) |
| `lys-shell media previous` | [`lysctl media previous`](/ctl/reference/media#previous) |
| `lys-shell media shuffle` | [`lysctl media shuffle`](/ctl/reference/media#shuffle) |
| `lys-shell media loop` | [`lysctl media loop`](/ctl/reference/media#loop) |
| `lys-shell media active` | [`lysctl media use`](/ctl/reference/media#use) |
| `lys-shell media info` | [`lysctl media status`](/ctl/reference/media#status) |
| `lys-shell idle on` | [`lysctl idle on`](/ctl/reference/idle#on) |
| `lys-shell idle off` | [`lysctl idle off`](/ctl/reference/idle#off) |
| `lys-shell idle toggle` | [`lysctl idle toggle`](/ctl/reference/idle#toggle) |
| `lys-shell idle toggle --indefinite` | [`lysctl idle toggle forever`](/ctl/reference/idle#toggle) |
| `lys-shell idle toggle -i` | [`lysctl idle toggle forever`](/ctl/reference/idle#toggle) |
| `lys-shell idle duration` | [`lysctl idle duration`](/ctl/reference/idle#duration) |
| `lys-shell idle remaining` | [`lysctl idle status`](/ctl/reference/idle#status) |
| `lys-shell idle status` | [`lysctl idle status`](/ctl/reference/idle#status) |
| `lys-shell focus end` | [`lysctl focus stop`](/ctl/reference/focus#stop) |
| `lys-shell focus status` | [`lysctl focus status`](/ctl/reference/focus#status) |
| `lys-shell power status` | [`lysctl power profile`](/ctl/reference/power#profile) |
| `lys-shell power list` | [`lysctl power profile`](/ctl/reference/power#profile) |
| `lys-shell power set` | [`lysctl power profile`](/ctl/reference/power#profile) |
| `lys-shell power cycle` | [`lysctl power profile next`](/ctl/reference/power#profile) |
| `lys-shell notify list` | [`lysctl notification list`](/ctl/reference/notification#list) |
| `lys-shell notify status` | [`lysctl notification status`](/ctl/reference/notification#status) |
| `lys-shell notify dismiss` | [`lysctl notification dismiss`](/ctl/reference/notification#dismiss) |
| `lys-shell notify dismiss-all` | [`lysctl notification clear`](/ctl/reference/notification#clear) |
| `lys-shell notify dnd` | [`lysctl notification dnd toggle`](/ctl/reference/notification#dnd) |
| `lys-shell notify dnd --until` | [`lysctl notification dnd --until`](/ctl/reference/notification#dnd) |
| `lys-shell notify dnd -u` | [`lysctl notification dnd --until`](/ctl/reference/notification#dnd) |
| `lys-shell systray list` | [`lysctl tray list`](/ctl/reference/tray#list) |
| `lys-shell systray status` | [`lysctl tray list`](/ctl/reference/tray#list) |
| `lys-shell systray activate` | [`lysctl tray activate`](/ctl/reference/tray#activate) |
| `lys-shell wallpaper set` | [`lysctl wallpaper set`](/ctl/reference/wallpaper#set) |
| `lys-shell wallpaper cycle` | [`lysctl wallpaper cycle`](/ctl/reference/wallpaper#cycle) |
| `lys-shell wallpaper next` | [`lysctl wallpaper next`](/ctl/reference/wallpaper#next) |
| `lys-shell wallpaper previous` | [`lysctl wallpaper previous`](/ctl/reference/wallpaper#previous) |
| `lys-shell wallpaper stop` | [`lysctl wallpaper stop`](/ctl/reference/wallpaper#stop) |
| `lys-shell wallpaper info` | [`lysctl wallpaper status`](/ctl/reference/wallpaper#status) |
| `lys-shell wallpaper theming-monitor` | [`lysctl wallpaper theming`](/ctl/reference/wallpaper#theming) |
| `lys-shell recorder start` | [`lysctl capture start`](/ctl/reference/capture#start) |
| `lys-shell recorder stop` | [`lysctl capture stop`](/ctl/reference/capture#stop) |
| `lys-shell recorder toggle` | [`lysctl capture toggle`](/ctl/reference/capture#toggle) |
| `lys-shell recorder pause` | [`lysctl capture pause`](/ctl/reference/capture#pause) |
| `lys-shell recorder resume` | [`lysctl capture resume`](/ctl/reference/capture#resume) |
| `lys-shell recorder status` | [`lysctl capture status`](/ctl/reference/capture#status) |
| `lys-shell recorder replay start` | [`lysctl capture replay on`](/ctl/reference/capture#replay) |
| `lys-shell recorder replay stop` | [`lysctl capture replay off`](/ctl/reference/capture#replay) |
| `lys-shell recorder replay save` | [`lysctl capture save-replay`](/ctl/reference/capture#save-replay) |
| `lys-shell screenshot` | [`lysctl capture region`](/ctl/reference/capture#region) |
| `lys-shell screenshot region` | [`lysctl capture region`](/ctl/reference/capture#region) |
| `lys-shell screenshot output` | [`lysctl capture output`](/ctl/reference/capture#output) |
| `lys-shell screenshot screen` | [`lysctl capture screen`](/ctl/reference/capture#screen) |
| `lys-shell screenshot window` | [`lysctl capture window`](/ctl/reference/capture#window) |
| `lys-shell screenshot text` | [`lysctl capture text`](/ctl/reference/capture#text) |
| `lys-shell screenshot qr` | [`lysctl capture qr`](/ctl/reference/capture#qr) |
| `lys-shell colorpicker` | [`lysctl capture color --copy`](/ctl/reference/capture#color) |
| `lys-shell colorpicker --no-copy` | [`lysctl capture color`](/ctl/reference/capture#color) |
| `lys-shell config get` | [`lysctl config get`](/ctl/reference/config#get) |
| `lys-shell config set` | [`lysctl config set`](/ctl/reference/config#set) |
| `lys-shell config reset` | [`lysctl config reset`](/ctl/reference/config#reset) |
| `lys-shell config schema` | [`lysctl config schema`](/ctl/reference/config#schema) |
| `lys-shell config default` | [`lysctl config default`](/ctl/reference/config#default) |
| `lys-shell icons setup` | [`lysctl icon setup`](/ctl/reference/icon#setup) |
| `lys-shell icons install` | [`lysctl icon install`](/ctl/reference/icon#install) |
| `lys-shell icons import` | [`lysctl icon import`](/ctl/reference/icon#import) |
| `lys-shell icons remove` | [`lysctl icon remove`](/ctl/reference/icon#remove) |
| `lys-shell icons sources` | [`lysctl icon sets`](/ctl/reference/icon#sets) |
| `lys-shell icons list` | [`lysctl icon list`](/ctl/reference/icon#list) |
| `lys-shell icons open` | [`lysctl icon open`](/ctl/reference/icon#open) |
| `lys-shell icons export` | [`lysctl icon export`](/ctl/reference/icon#export) |
| `lys-shell icons sync` | [`lysctl icon sync`](/ctl/reference/icon#sync) |
| `lys-shell icons sync --dry-run` | [`lysctl icon missing`](/ctl/reference/icon#missing) |
| `lys-shell lock` | [`lysctl session lock`](/ctl/reference/session#lock) |
| `lys-shell logout` | [`lysctl session logout --yes`](/ctl/reference/session#logout) |
| `lys-shell launcher` | [`lysctl launcher -show search`](/ctl/reference/launcher) |
| `lys-shell launcher -show` | [`lysctl launcher -show`](/ctl/reference/launcher) |
| `lys-shell launcher -dmenu` | [`lysctl launcher -dmenu`](/ctl/reference/launcher) |
| `lys-shell launcher -clear-history` | [`lysctl launcher clear`](/ctl/reference/launcher#clear) |
| `lys-shell launcher run` | [`lysctl launcher run`](/ctl/reference/launcher#run) |
| `lys-shell panel start` | [`lysctl shell start`](/ctl/reference/shell#start) |
| `lys-shell panel stop` | [`lysctl shell stop`](/ctl/reference/shell#stop) |
| `lys-shell panel restart` | [`lysctl shell restart`](/ctl/reference/shell#restart) |
| `lys-shell panel status` | [`lysctl shell status`](/ctl/reference/shell#status) |
| `lys-shell panel inspect` | [`lysctl shell inspect`](/ctl/reference/shell#inspect) |
| `lys-shell panel settings` | `lys-settings` |
| `lys-shell panel hide` | [`lysctl bar hide`](/ctl/reference/bar#hide) |
| `lys-shell panel show` | [`lysctl bar show`](/ctl/reference/bar#show) |
| `lys-shell panel toggle` | [`lysctl bar toggle`](/ctl/reference/bar#toggle) |
| `lys-shell panel reveal` | [`lysctl bar reveal`](/ctl/reference/bar#reveal) |
| `lys-shell panel dashboard` | [`lysctl bar dashboard`](/ctl/reference/bar#dashboard) |
| `lys-shell panel focus` | [`lysctl bar focus`](/ctl/reference/bar#focus) |
| `lys-shell widget update` | [`lysctl widget update`](/ctl/reference/widget#update) |
| `lys-shell toast` | [`lysctl widget toast`](/ctl/reference/widget#toast) |
| `lys-shell vpn sso-callback` | [`lysctl vpn complete-sign-in`](/ctl/reference/vpn#complete-sign-in) |

## lys-power

| Before | Now |
| --- | --- |
| `lys-power status` | [`lysctl power status`](/ctl/reference/power#status) |
| `lys-power predict` | [`lysctl power status`](/ctl/reference/power#status) |
| `lys-power full` | [`lysctl power full`](/ctl/reference/power#full) |
| `lys-power energy` | [`lysctl power energy`](/ctl/reference/power#energy) |

## lys-agent

| Before | Now |
| --- | --- |
| `lys-agent sessions` | [`lysctl agent list`](/ctl/reference/agent#list) |
| `lys-agent run` | [`lysctl agent run`](/ctl/reference/agent#run) |

## lys-polkit

| Before | Now |
| --- | --- |
| `lys-polkit revoke` | [`lysctl auth revoke`](/ctl/reference/auth#revoke) |

## lys-wmctl

| Before | Now |
| --- | --- |
| `lys-wmctl dispatch submap reset` | [`lysctl compositor submap reset`](/ctl/reference/compositor#submap) |
| `lys-wmctl dispatch` | [`lysctl compositor dispatch`](/ctl/reference/compositor#dispatch) |
| `lys-wmctl batch` | [`lysctl compositor dispatch`](/ctl/reference/compositor#dispatch) |
| `lys-wmctl reload` | [`lysctl compositor reload`](/ctl/reference/compositor#reload) |
| `lys-wmctl upgrade` | [`lysctl compositor upgrade`](/ctl/reference/compositor#upgrade) |
| `lys-wmctl outputs` | [`lysctl output list`](/ctl/reference/output#list) |
| `lys-wmctl output create` | [`lysctl output create`](/ctl/reference/output#create) |
| `lys-wmctl output remove` | [`lysctl output remove`](/ctl/reference/output#remove) |
| `lys-wmctl workspaces` | [`lysctl workspace list`](/ctl/reference/workspace#list) |
| `lys-wmctl layout` | [`lysctl workspace layouts`](/ctl/reference/workspace#layouts) |
| `lys-wmctl workspace_layouts` | [`lysctl workspace layouts`](/ctl/reference/workspace#layouts) |
| `lys-wmctl set_workspace_layout` | [`lysctl workspace set-layout`](/ctl/reference/workspace#set-layout) |
| `lys-wmctl scratchpads` | [`lysctl workspace scratchpads`](/ctl/reference/workspace#scratchpads) |
| `lys-wmctl windows` | [`lysctl window list`](/ctl/reference/window#list) |
| `lys-wmctl active_window` | [`lysctl window show`](/ctl/reference/window#show) |
| `lys-wmctl pick_window` | [`lysctl window pick`](/ctl/reference/window#pick) |
| `lys-wmctl icon` | [`lysctl window icon`](/ctl/reference/window#icon) |
| `lys-wmctl submap` | [`lysctl compositor submap`](/ctl/reference/compositor#submap) |
| `lys-wmctl keyboard_layouts` | [`lysctl input layouts`](/ctl/reference/input#layouts) |
| `lys-wmctl locks` | [`lysctl input locks`](/ctl/reference/input#locks) |
| `lys-wmctl devices` | [`lysctl input list`](/ctl/reference/input#list) |
| `lys-wmctl reduced_motion` | [`lysctl compositor status`](/ctl/reference/compositor#status) |
| `lys-wmctl version` | [`lysctl compositor status`](/ctl/reference/compositor#status) |
| `lys-wmctl overview` | [`lysctl compositor overview`](/ctl/reference/compositor#overview) |
| `lys-wmctl config_problems` | [`lysctl compositor problems`](/ctl/reference/compositor#problems) |
| `lys-wmctl layers` | [`lysctl compositor layers`](/ctl/reference/compositor#layers) |
| `lys-wmctl binds` | [`lysctl compositor binds`](/ctl/reference/compositor#binds) |
| `lys-wmctl cast_target` | [`lysctl compositor cast`](/ctl/reference/compositor#cast) |
| `lys-wmctl flips` | [`lysctl output frames`](/ctl/reference/output#frames) |
| `lys-wmctl binary` | [`lysctl compositor binary`](/ctl/reference/compositor#binary) |
| `lys-wmctl watch` | [`lysctl compositor watch`](/ctl/reference/compositor#watch) |

## Renamed

A line that begins with one of these means the same with the new name in its place, and the configs are rewritten to it.

| Before | Now |
| --- | --- |
| `lysctl wm` | [`lysctl compositor`](/ctl/reference/compositor) |
| `lysctl calendar new` | [`lysctl calendar create`](/ctl/reference/calendar#create) |
| `lysctl contact new` | [`lysctl contact create`](/ctl/reference/contact#create) |
| `lysctl note add` | [`lysctl note create`](/ctl/reference/note#create) |
| `lysctl note new` | [`lysctl note compose`](/ctl/reference/note#compose) |
| `lysctl todo add` | [`lysctl todo create`](/ctl/reference/todo#create) |
| `lys-agent sessions list` | [`lysctl agent list`](/ctl/reference/agent#list) |
| `lys-agent sessions show` | [`lysctl agent show`](/ctl/reference/agent#show) |
| `lys-agent sessions delete` | [`lysctl agent delete`](/ctl/reference/agent#delete) |
| `lys-agent models` | [`lysctl agent models`](/ctl/reference/agent#models) |

## Without a successor

| Before | Instead |
| --- | --- |
| `lys-shell icons list -i` | The search while typing is gone. `lysctl icon list QUERY` prints the icons that match, best first. |
| `lys-shell launcher -clear-history` | It also worked while the shell was not running. `lysctl launcher clear` asks the running shell, and exits with status 3 when there is none. |
| `lys-shell completions` | The commands that lys-shell has left need none. `lysctl completion` prints those of `lysctl`, which its packages install. |
| `lys-shell config docs` | It wrote pages of this manual, which `just shell::config-reference` does in the repository. |

</div>
