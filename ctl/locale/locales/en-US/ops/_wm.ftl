### lysctl wm

wm-summary = The compositor lys-wm: its config, its binds and its actions
wm-none = none
wm-label-binary = Binary
wm-label-protocol = Protocol
wm-label-config-problems = Config problems
wm-label-submap = Submap
wm-label-overview = Overview
wm-label-reduced-motion = Reduced motion
wm-label-cast = Dynamic screencast
wm-label-problem = Problem
wm-label-chord = Chord
wm-label-action = Action
wm-label-flags = Flags
wm-label-surface = Surface
wm-label-layer = Layer
wm-label-keyboard = Keyboard
wm-label-upgraded = Upgraded
wm-label-process = Process
wm-label-clients = Clients
wm-label-windows = Windows
wm-error-events-limited = the events tell of every window, and some are not to be reached

## status
wm-status = Show the state of the compositor

## binary
wm-binary = Print the path of the lys-wm the session runs

## reload
wm-reload = Read the config again and list what of it was not applied
wm-reload-help = A config that cannot be read is refused, and the running one stays.

## problems
wm-problems = List what the last load of the config did not apply
wm-problems-empty = The config is applied in full.
wm-problems-refused = The config was refused, and the one before it stays.

## dismiss-notice
wm-dismiss-notice = Hide the notice on screen about the config or a failed upgrade

## dispatch
wm-dispatch = Run actions by their names, as a keybind does
wm-dispatch-help = Each ACTION is one action with its arguments, quoted. They run in order and at once, and stop at the first that fails. https://stubbedev.github.io/lys/wm/actions lists them; most have a command of their own under window, workspace, output and input.
wm-dispatch-action = The name of an action, then its arguments
wm-dispatch-example-1 = start a terminal from the compositor
wm-dispatch-example-2 = start one on workspace 3
wm-dispatch-example-3 = show what each frame draws anew

## watch
wm-watch = Print what happens until lys-wm exits
wm-watch-help = https://stubbedev.github.io/lys/wm/ipc describes the events.
wm-watch-event = The events to print, every one when left out
wm-watch-snapshot = Print the events that build the current state first
wm-watch-example-1 = print every event, one JSON object on a line
wm-watch-example-2 = print the submap now and whenever it changes

## binds
wm-binds = List the keybinds
wm-binds-empty = The config binds no key.

## submap
wm-submap = Print or choose the submap whose binds are in force
wm-submap-default = The default binds are in force.
wm-submap-submap = The name of the submap, or { $reset } for the default binds
wm-submap-example-1 = switch to the binds of the submap resize
wm-submap-example-2 = go back to the default binds

## layers
wm-layers = List the bars, panels and wallpapers
wm-layers-empty = There are no layer surfaces.

## overview
wm-overview = Print whether the overview is open, or open and close it
wm-overview-state = Open it, close it, or switch between the two
wm-overview-of = The windows to show: those of the workspace, the output or the focused app
wm-overview-example-1 = open the overview, or close it
wm-overview-example-2 = show every window of the focused app

## show-desktop
wm-show-desktop = Slide the windows aside to reach the desktop, or back
wm-show-desktop-state = Slide them aside, back, or to the other of the two
wm-show-desktop-all = On every output instead of the one under the pointer

## cast
wm-cast = Print what the dynamic screencasts show
wm-cast-help = The cast commands of window and output point them at one.
wm-cast-window = window { $window }
wm-cast-output = output { $output }
wm-cast-nothing = nothing

## stop-cast
wm-stop-cast = Show nothing in the dynamic screencasts

## upgrade
wm-upgrade = Move the session to another lys-wm, keeping its windows
wm-upgrade-help = It is refused, and the session stays as it was, when a client cannot be kept.
wm-upgrade-binary = The path of the new lys-wm
wm-upgrade-notice = Show a refusal or a failure on every output until it is dismissed
wm-upgrade-example-1 = move to the installed lys-wm
wm-upgrade-unchanged = no, it runs that file already

## exit
wm-exit = End the session
wm-exit-confirm = End the session and close every window?
