### lysctl window

window-summary = The windows: their focus, their place and how each shows
window-param-window = The ID of the window, the focused one when left out
window-param-id = The ID of the window
window-param-scratchpad = The name of the scratchpad
window-param-workspace = The workspace
window-state-unresponsive = unresponsive
window-state-urgent = urgent
window-state-floating = floating
window-state-fullscreen = fullscreen
window-state-maximized = maximized
window-state-pinned = pinned
window-state-minimized = minimized
window-state-swallowed = swallowed
window-label-position = Position
window-label-process = Process
window-subject = window { $window } of { $app }, { $title }
window-error-no-window = no window { $window }
window-error-not-target = { $value } is neither the ID of a window nor a place to go
window-state-help = Without STATE it is printed.
window-state-state = Turn it on, off, or to the other of the two
window-on-scrolling = It is for a scrolling workspace.

## list
window-list = List the windows, oldest first, and mark the focused one
window-list-empty = There are no windows.

## show
window-show = Show a window

## pick
window-pick = Wait for a click on a window and print its ID
window-pick-help = Escape cancels.

## icon
window-icon = Print the icon a window gave itself, as a PNG
window-icon-example-1 = save the icon of window 7
window-icon-size = The edge in pixels it is wanted at: the image closest to it is printed

## focus
window-focus = Focus a window
window-focus-help = A window on another workspace is shown there, and a minimized one comes back. Besides an ID, WINDOW is left, right, up or down, last for the window focused before, urgent for one that asks for attention, floating or tiled for the windows of that kind on the workspace, or parent and child for the group around the focused window and back.
window-focus-example-1 = focus window 7
window-focus-example-2 = focus the window to the left
window-focus-example-3 = go back to the window focused before
window-focus-window = The ID of the window, or where it is
window-focus-left = the window to the left
window-focus-right = the window to the right
window-focus-up = the window above
window-focus-down = the window below
window-focus-last = the window focused before
window-focus-urgent = the window that asks for attention
window-focus-floating = the floating windows
window-focus-tiled = the tiled windows
window-focus-parent = the group around the focused window
window-focus-child = back down from a group

## close
window-close = Ask a window to close

## minimize
window-minimize = Hide a window with its dialogs

## restore
window-restore = Bring a minimized window back and focus it
window-restore-window = The ID of the window, the one minimized last when left out

## summon
window-summon = Bring an app's window here and focus it, or start the app
window-summon-example-1 = bring a terminal to this workspace, or open one
window-summon-app = A regular expression without spaces that the app ID matches
window-summon-command = The shell command to run when there is no such window

## float
window-float = Print or set whether a window floats

## fullscreen
window-fullscreen = Print or set whether a window covers its output
window-fullscreen-example-1 = make the window fullscreen, or end that
window-fullscreen-example-2 = let a video player fill its tile
window-fullscreen-fake = Leave the window where it is and only tell it that it is fullscreen

## maximize
window-maximize = Print or set whether a window fills the usable area
window-maximize-help = { window-state-help } A maximized window leaves the bars in sight.

## pin
window-pin = Print or set whether a window stays on every workspace
window-pin-help = { window-state-help } A tiled window floats first.

## swallow
window-swallow = Print or set whether a window hides its terminal
window-swallow-help = { window-state-help } It is on for a window shown in place of the terminal it was started from.

## move
window-move = Move a window
window-move-help = At the edge of its workspace the window crosses to the neighbouring output. Out lifts it out of its group.
window-move-way = Which way, or out of its group

## swap
window-swap = Exchange a window with its neighbour
window-swap-help = Each place keeps its size.
window-swap-direction = Which way

## resize
window-resize = Grow or shrink a window
window-resize-example-1 = make it 40 pixels wider and 20 lower
window-resize-width = The pixels to add to its width
window-resize-height = The pixels to add to its height

## place
window-place = Float a window onto a part of the screen
window-place-help = Restore returns the window to where it was before, floating or tiled.
window-place-position = The part of the usable area

## move-to-workspace
window-move-to-workspace = Move a window to a workspace
window-move-to-workspace-help = { ctl-workspace-help }
window-move-to-workspace-example-1 = send the window to workspace 3
window-move-to-workspace-example-2 = take it to a new workspace
window-move-to-workspace-follow = Show that workspace, with the window focused

## move-to-output
window-move-to-output = Move a window to an output and focus it there
window-move-to-output-output = The output: { ctl-toward-output }

## move-to-scratchpad
window-move-to-scratchpad = Move a window into a scratchpad

## group
window-group = Wrap a window in a new group
window-group-layout = How the group lays out its windows
window-group-ephemeral = Dissolve the group when one window is left

## regroup
window-regroup = Change the layout of a window's group
window-regroup-help = Toggle-tabs goes between tabs and the split before them, opposite between the two splits.
window-regroup-layout = The new layout

## tab
window-tab = Show a tab of the nearest tab group around the focused window
window-tab-tab = The number of the tab from 1, next or prev
window-tab-wrap = Go on at the other end after the last tab

## lock-tabs
window-lock-tabs = Keep new windows out of the nearest tab group around a window
window-lock-tabs-state = Lock the group, unlock it, or switch between the two

## equalize
window-equalize = Give the windows of a window's group equal shares
window-equalize-all = Do so for every group of the workspace

## consume
window-consume = Move a window into the column beside it
window-consume-help = { window-on-scrolling }
window-consume-side = The side the column is on

## expel
window-expel = Take a window out into a column of its own
window-expel-help = { window-on-scrolling }

## center
window-center = Scroll a window's column to the middle of the output
window-center-help = { window-on-scrolling }

## column-width
window-column-width = Set the width of a window's column
window-column-width-help = WIDTH is a share of the output such as 50%, pixels such as 800px, either with + or - to change it by that much, or next and prev for the presets of the config. { window-on-scrolling }
window-column-width-example-1 = take half of the output
window-column-width-example-2 = take a tenth of it more
window-column-width-example-3 = go to the next preset
window-column-width-width = The width, or the change

## column-layout
window-column-layout = Show the windows of a window's column stacked or as tabs
window-column-layout-help = { window-on-scrolling }
window-column-layout-layout = How to show them

## set
window-set = Give a window a rule of its own until it closes
window-set-help = KEY and VALUE are those of a window rule in lys-wm's config, and win over every rule there.
window-set-example-1 = let window 7 shine through
window-set-example-2 = give it a red border
window-set-key = The key of the rule
window-set-value = Its value, as in the config file

## cast
window-cast = Show a window in the dynamic screencasts
window-cast-help = A dynamic screencast goes on without a stop when it is pointed at something else.
