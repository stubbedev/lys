# Actions

What a key, a gesture or a screen corner can do, and `lysctl compositor dispatch` too:

```yaml
binds:
  - {chord: SUPER + O, action: workspace previous}
  - {chord: SUPER + B, action: exec firefox}
```

```sh
lysctl compositor dispatch "workspace 3" "exec firefox"
```

This page is generated from `wm.Actions`; run `go test ./wm/internal/wm -update` after changing them.

| Action | Arguments | Effect |
| --- | --- | --- |
| `focus` | `<left\|right\|up\|down>` | Move focus to the neighbouring window, or to the next output at the edge. |
| `move` | `<left\|right\|up\|down>` | Move the focused window; at the workspace's edge it goes to the neighbouring output, and focus follows. A floating window steps by `floating.step` pixels. |
| `workspace` | `<n\|name\|e+n\|e-n\|m+n\|m-n\|empty\|previous>` | Show workspace n or the named one; the n-th open one after or before the current, of every output (e) or the focused one (m); the lowest free number (empty); or the one shown before (previous). |
| `movetoworkspace` | `<n\|name\|e+n\|e-n\|m+n\|m-n\|empty\|previous> [follow]` | Move the focused window to a workspace, chosen as for workspace; with follow, show that workspace with the window focused, in one switch. |
| `focusoutput` | `<left\|right\|up\|down\|next\|name>` | Focus the neighbouring output in that direction, or the output with that name, and the window focused there. |
| `movetooutput` | `<left\|right\|up\|down\|next\|name>` | Move the focused window onto the workspace that output shows and focus it there; next is the output after the focused one, left to right, wrapping; a floating window keeps its place relative to the output. |
| `moveworkspacetooutput` | `<left\|right\|up\|down\|next\|name>` | Move the focused workspace with its windows, layout and focus to that output and show it there; floating windows keep their place relative to the output, inside its area. |
| `swapworkspaces` | `<output> <output>` | Swap the workspaces two outputs show, each with its windows; an output is a direction from the focused one or a name. |
| `scratchpad` | `<toggle <name>\|hide>` | Show the named scratchpad over the focused output, or hide it there. An empty one runs its `exec` from `scratchpads`. hide hides the one that shows. |
| `movetoscratchpad` | `<name>` | Move the focused window into the named scratchpad; it hides with the scratchpad unless that shows on its output. movetoworkspace brings it back. |
| `kill` |  | Ask the focused window to close. |
| `focuswindow` | `<id>` | Focus the window with this IPC ID, showing its workspace on its output and raising it, and its tab when grouped; a minimized window comes back. |
| `minimize` | `[id]` | Hide the focused window, or the one with this IPC ID, with its dialogs; the rest of its workspace takes its space. |
| `restore` | `[id]` | Bring back the window with this IPC ID, or the one minimized last on the focused workspace, and focus it. |
| `overview` | `[toggle\|show\|hide] [workspace\|output\|app]` | Open or close the overview: the windows of the workspace shown (workspace, the default), of all the output's workspaces (output), or of the focused window's app everywhere (app). toggle unless told. |
| `closewindow` | `<id>` | Ask the window with this IPC ID to close. |
| `dpms` | `<on\|off\|toggle> [output]` | Turn outputs on or off, or one output by name; off outputs keep their windows and wake only on dpms on. |
| `mirror` | `<output> <output>` | Make the first output show the second, as an outputs rule's mirror does, turning it on if it is off, until the next reload. Refused when the second would not show the desktop, or when no output would. |
| `unmirror` | `<output>` | Give an output that mirrors another its own workspaces again, until the next reload; on any other output it does nothing. |
| `primaryoutput` | `<output>` | Make the output the primary one in place of what `primary_output` names, until the next reload. Refused for an output that is off or mirrors another. |
| `clearprimaryoutput` |  | Leave no output primary, whatever `primary_output` names, until the next reload. |
| `reload` |  | Read the config file again; a bad file keeps the running config and reports the error. |
| `dismissconfignotice` |  | Hide the notice on screen about config problems and a failed `lysctl compositor upgrade --notice`; `lysctl compositor problems` still lists the config problems, and the next reload shows what it finds. |
| `exit` |  | End the session: lys-wm closes its clients, Xwayland and IPC socket and exits, as on SIGTERM. |
| `nextlayout` |  | Switch the keyboard to its next layout, wrapping after the last. With one layout it does nothing. |
| `switchlayout` | `<n>` | Switch the keyboard to its layout n, counting from 0 in the order the `keyboard_layouts` query lists them; an n past the last layout is refused and changes nothing. |
| `stickykeys` | `<on\|off>` | Turn sticky keys on or off: a modifier pressed and released alone applies to the next key, pressed twice it stays on until pressed again. |
| `slowkeys` | `<ms>` | Accept a key only once it was held this many milliseconds; 0 turns slow keys off. |
| `global` | `<app_id>:<id>` | Press the global shortcut an application registered, and release it with the bind. |
| `exec` | `<command>` | Run a shell command with sh -c. |
| `summon` | `<app_id> <command>` | Bring the window whose `app_id` matches the pattern to the focused workspace and focus it, or run the command when there is none. The pattern is a Go (RE2) regular expression without spaces: `summon ^spotify$ spotify`. |
| `copyprimary` |  | Copy the primary selection, what was last highlighted, onto the clipboard with every type it offers, and show a notification saying so. With nothing selected it fails, and the clipboard stays as it was. |
| `makegroup` | `<h\|v\|tab> [ephemeral]` | Wrap the focused window in a new group; an ephemeral group dissolves when one window is left. |
| `setlayout` | `<tree\|scroll>` | Turn the focused workspace into a tree of splits and tab groups, or into a scrollable strip of columns. Every window and the focus stay. |
| `columnwidth` | `<preset next\|preset prev\|+n%\|-n%\|n%\|+npx\|-npx\|npx>` | On a scrolling workspace, set the focused column's width to the next or previous of `scroll.presets`, change it by n percent of the output's width or n pixels, or set it to n percent or a fixed n pixels. |
| `consume` | `<left\|right>` | On a scrolling workspace, move the focused window into the bottom of the column on that side. |
| `expel` |  | On a scrolling workspace, take the focused window out of its column into a column of its own to the right. |
| `center` |  | On a scrolling workspace, scroll the view so the focused column is in the middle of the output. |
| `columndisplay` | `<stack\|tab>` | On a scrolling workspace, show the windows of the focused column stacked over each other or as tabs. |
| `changegroup` | `<h\|v\|tab\|toggletab\|opposite>` | Change the layout of the focused group, or of the group around the focused window. toggletab switches between tabs and the split before; opposite turns h into v and back. |
| `focustab` | `<prev\|next\|n> [wrap]` | Show the previous, next or n-th tab of the nearest tab group around the focused window; prev and next stop at the ends unless wrap. |
| `focusparent` |  | Focus the group around the focused window or group, so move, swap, moveout, kill, togglefloating and movetoworkspace act on all of it. |
| `focuschild` |  | Undo one focusparent, down toward the focused window. |
| `swap` | `<left\|right\|up\|down>` | Exchange the focused window or group with its neighbour in that direction; each slot keeps its size. |
| `moveout` |  | Lift the focused window or group out of its group, placing it after that group in the one around it. |
| `equalize` | `[all]` | Give the children of the focused group, or of the group around the focused window, equal shares again; all does so for the whole tree. |
| `locktab` | `[toggle\|on\|off]` | Lock the nearest tab group around the focused window: new windows open beside it, and move and swap neither enter nor leave it. toggle unless told. |
| `submap` | `<name\|reset>` | Switch binds to the named submap, or back to the default ones. |
| `togglefloating` |  | Float the focused window centred at half the output, or tile it again. |
| `place` | `<left\|right\|top\|bottom\|topleft\|topright\|bottomleft\|bottomright\|fill\|center\|restore\|leftthird\|centerthird\|rightthird\|lefttwothirds\|righttwothirds\|almostfill>` | Float the focused window onto that half, third, quarter or the whole usable area, or centre it. almostfill is nine tenths of it; restore returns the window to where it was before. |
| `focusfloating` | `[toggle\|on\|off]` | Move focus between the floating windows of the focused workspace (on) and its tiled ones (off); toggle unless told. |
| `fullscreen` | `[toggle\|on\|off] [fake]` | Make the focused window cover its output, or end that; toggle unless told. With fake it stays in its place and is only told it is fullscreen, so a video fills the tile. |
| `setprop` | `<id> <key> <value>` | Give the window with this IPC ID a rule key until it closes: `setprop 7 border {active: red}`, `setprop 7 opacity 0.8`. The value is YAML, as in the config file. |
| `showdesktop` | `[toggle\|on\|off] [all]` | Slide the windows of the output under the pointer, or of every output with all, to the edges to reach the desktop. A click on one or the action again brings them back. toggle unless told. |
| `swallow` | `[toggle\|on\|off]` | For a window that swallowed its terminal (see [`swallow`](./config#swallow)), or that terminal: off shows the terminal beside the window, on hides it again; toggle unless told. |
| `pin` | `[toggle\|on\|off]` | Keep the focused window on screen through workspace switches of its output, floating above the workspace's other floating windows; a tiled window floats first. toggle unless told; moving it to a workspace or tiling it unpins it. |
| `maximize` | `[toggle\|on\|off]` | Make the focused window fill its output's usable area inside the outer gaps, keeping bars and its border, above its workspace's other windows, or end that; toggle unless told. |
| `resizeactive` | `<dx> <dy>` | Grow or shrink the focused window by pixels; tiled windows move their right or bottom edge, else their left or top one. |
| `movewindow` |  | Mouse binds only: drag the window under the pointer; a tiled window drops into the tree where you let go. |
| `resizewindow` |  | Mouse binds only: resize the window under the pointer from its nearest corner. |
| `zoom` | `<in\|out\|reset\|set> [factor]` | Magnify the output under the pointer around the pointer: by factor, 1.5 unless given, from where it is going, back to 1, or to factor, up to 16. |
| `debug` | `<damage\|opaque\|planes\|protocol> [toggle\|on\|off], protocol dump <file>, <trace\|profile> <start <file>\|stop>, heap <file>, spin <ms>` | Show or record what the compositor does, to find a fault. [Debug a session](./ipc#debugging-a-running-session) has an example of each. |
| `casttarget` | `<window [id]\|output [name]\|clear>` | Point the dynamic screencast source at a window or an output, the focused one unless given, or at nothing. A stream of that source follows without stopping. |
| `focuslast` |  | Focus the window focused before the focused one, showing its workspace; pressed again, it toggles between the two. |
| `focusurgent` |  | Focus the most recently used window that asks for attention, or the window focused before, as focuslast. |
| `cycle` | `<next\|prev> [app\|workspace\|output]` | Focus the next window in most-recently-used order, optionally only of the focused app, workspace or output. The order changes once the modifiers are let go. |
| `switcher` | `<next\|prev> [app]` | Alt-Tab: select the next or previous window in most-recently-used order, optionally of the focused app. Letting go of the modifiers focuses it; Escape cancels. |
