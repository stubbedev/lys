### lysctl workspace

workspace-summary = The workspaces and scratchpads, and how their windows are laid out
workspace-label-windows = Windows
workspace-label-visible = Visible
workspace-label-tiled = Tiled
workspace-label-floating = Floating
workspace-label-scratchpad = Scratchpad
workspace-error-no-window = no window { $window }
workspace-error-not-layout = it is not the JSON of a layout

## list
workspace-list = List the open workspaces and mark the focused one
workspace-list-empty = There are no workspaces.

## focus
workspace-focus = Show a workspace and focus it
workspace-focus-help = { ctl-workspace-help }
workspace-focus-workspace = The workspace
workspace-focus-example-1 = go to workspace 3
workspace-focus-example-2 = go back to the one before

## move-to-output
workspace-move-to-output = Move the focused workspace with its windows to an output
workspace-move-to-output-output = The output: { ctl-toward-output }

## swap
workspace-swap = Swap the workspaces two outputs show
workspace-swap-first = One output: { ctl-toward-output }
workspace-swap-second = The other output: { ctl-toward-output }

## arrange
workspace-arrange = Lay out the focused workspace as a tree or a strip of columns
workspace-arrange-help = A tree is of splits and tab groups. A strip scrolls sideways, and each window that is not nested becomes a column of it.
workspace-arrange-as = How to lay out the windows

## layouts
workspace-layouts = List how the windows of each workspace are laid out
workspace-layouts-help = As JSON each layout is one that set-layout takes.
workspace-layouts-empty = No workspace holds a window.

## set-layout
workspace-set-layout = Build the layout of a workspace
workspace-set-layout-help = The windows the layout names move to its workspace, its tree is built anew and its floating windows take their places.
workspace-set-layout-layout = The JSON of one layout, as in that of layouts

## scratchpads
workspace-scratchpads = List the scratchpads and mark those that show
workspace-scratchpads-empty = There are no scratchpads.

## scratchpad
workspace-scratchpad = Show a scratchpad over the focused output, or hide it there
workspace-scratchpad-scratchpad = The name of the scratchpad

## hide-scratchpad
workspace-hide-scratchpad = Hide the scratchpad over the focused output
