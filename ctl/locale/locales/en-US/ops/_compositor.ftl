### lysctl compositor

compositor-summary = The compositor lys-wm: its config, its binds and its actions
compositor-none = none
compositor-label-binary = Binary
compositor-label-protocol = Protocol
compositor-label-config-problems = Config problems
compositor-label-submap = Submap
compositor-label-overview = Overview
compositor-label-reduced-motion = Reduced motion
compositor-label-cast = Dynamic screencast
compositor-label-problem = Problem
compositor-label-chord = Chord
compositor-label-action = Action
compositor-label-flags = Flags
compositor-label-surface = Surface
compositor-label-layer = Layer
compositor-label-keyboard = Keyboard
compositor-label-upgraded = Upgraded
compositor-label-process = Process
compositor-label-clients = Clients
compositor-label-windows = Windows
compositor-error-events-limited = the events tell of every window, and some are not to be reached

## status
compositor-status = Show the state of the compositor

## binary
compositor-binary = Print the path of the lys-wm the session runs

## reload
compositor-reload = Read the config again and list what of it was not applied
compositor-reload-help = A config that cannot be read is refused, and the running one stays.

## problems
compositor-problems = List what the last load of the config did not apply
compositor-problems-empty = The config is applied in full.
compositor-problems-refused = The config was refused, and the one before it stays.

## dismiss-notice
compositor-dismiss-notice = Hide the notice on screen about the config or a failed upgrade

## dispatch
compositor-dispatch = Run actions by their names, as a keybind does
compositor-dispatch-help = Each ACTION is one action with its arguments, quoted. They run in order and at once, and stop at the first that fails. https://stubbedev.github.io/lys/wm/actions lists them; most have a command of their own under window, workspace, output and input.
compositor-dispatch-action = The name of an action, then its arguments
compositor-dispatch-example-1 = start a terminal from the compositor
compositor-dispatch-example-2 = start one on workspace 3
compositor-dispatch-example-3 = show what each frame draws anew

## watch
compositor-watch = Print what happens until lys-wm exits
compositor-watch-help = https://stubbedev.github.io/lys/wm/ipc describes the events.
compositor-watch-event = The events to print, every one when left out
compositor-watch-snapshot = Print the events that build the current state first
compositor-watch-example-1 = print every event, one JSON object on a line
compositor-watch-example-2 = print the submap now and whenever it changes

## binds
compositor-binds = List the keybinds
compositor-binds-empty = The config binds no key.

## submap
compositor-submap = Print or choose the submap whose binds are in force
compositor-submap-default = The default binds are in force.
compositor-submap-submap = The name of the submap, or { $reset } for the default binds
compositor-submap-example-1 = switch to the binds of the submap resize
compositor-submap-example-2 = go back to the default binds

## layers
compositor-layers = List the bars, panels and wallpapers
compositor-layers-empty = There are no layer surfaces.

## overview
compositor-overview = Print whether the overview is open, or open and close it
compositor-overview-state = Open it, close it, or switch between the two
compositor-overview-of = The windows to show: those of the workspace, the output or the focused app
compositor-overview-example-1 = open the overview, or close it
compositor-overview-example-2 = show every window of the focused app

## show-desktop
compositor-show-desktop = Slide the windows aside to reach the desktop, or back
compositor-show-desktop-state = Slide them aside, back, or to the other of the two
compositor-show-desktop-all = On every output instead of the one under the pointer

## cast
compositor-cast = Print what the dynamic screencasts show
compositor-cast-help = The cast commands of window and output point them at one.
compositor-cast-window = window { $window }
compositor-cast-output = output { $output }
compositor-cast-nothing = nothing

## stop-cast
compositor-stop-cast = Show nothing in the dynamic screencasts

## upgrade
compositor-upgrade = Move the session to another lys-wm, keeping its windows
compositor-upgrade-help = It is refused, and the session stays as it was, when a client cannot be kept.
compositor-upgrade-binary = The path of the new lys-wm
compositor-upgrade-notice = Show a refusal or a failure on every output until it is dismissed
compositor-upgrade-example-1 = move to the installed lys-wm
compositor-upgrade-unchanged = no, it runs that file already

## exit
compositor-exit = End the session
compositor-exit-confirm = End the session and close every window?
