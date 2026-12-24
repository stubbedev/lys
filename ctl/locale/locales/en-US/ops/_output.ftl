### lysctl output

output-summary = The outputs: their focus, their power, their light and what they show
output-service-brightness = the brightness service
output-service-auto-brightness = automatic brightness
output-service-night-light = the night light
output-empty = There are no outputs.
output-until-reload = This lasts until lys-wm reads its config again.
output-when-enabled = An output that is disabled has it once it is enabled.
output-param-name = The name of the output
output-param-or-focused = The name of the output, the focused one when left out
output-param-or-all = The name of the output, all of them when left out
output-param-toward = The output: { ctl-toward-output }
output-label-mode = Mode
output-label-scale = Scale
output-label-position = Position
output-label-rotation = Rotation
output-label-zoom = Zoom
output-label-hdr = HDR
output-label-shader = Shader
output-label-shader-error = Shader error
output-label-frames = Frames
output-is-primary = primary
output-mirrors = mirrors { $output }
output-disabled = disabled
output-preferred = preferred
output-not-supported = not supported
output-error-scale = { $value } is not a scale above 0
output-error-zoom = { $value } is neither in, out, reset nor a factor
output-error-not-dimmable = no output that can be dimmed is called { $name }
output-error-focus-unknown = which output has the focus is not known, so name one

## list
output-list = List the outputs and mark the focused one

## show
output-show = Show an output

## focus
output-focus = Focus an output and the window focused there

## power
output-power = Turn the outputs on or off
output-power-help = An output that is off keeps its windows, and only this turns it on again.
output-power-state = Turn them on, off, or to the other of the two
output-power-example-1 = turn every output off
output-power-example-2 = turn one off, or on again

## modes
output-modes = List the modes the outputs can show and mark the current ones
output-modes-help = It lists the outputs that are disabled as well.

## mode
output-mode = Set the size and the refresh rate of an output
output-mode-help = Modes lists what an output can show. { output-when-enabled } { output-until-reload }
output-mode-mode = Its size in pixels, and after an @ its refresh rate in hertz, the fastest when left out
output-mode-example-1 = show that size at 144 hertz
output-mode-example-2 = show that size as fast as the output can

## scale
output-scale = Set how large an output draws
output-scale-help = { output-when-enabled } { output-until-reload }
output-scale-scale = How many times the size of its pixels, from 0.25 to 10
output-scale-example-1 = draw half as large again

## rotate
output-rotate = Turn or flip what an output shows
output-rotate-help = { output-when-enabled } { output-until-reload }
output-rotate-rotation = How far it is turned counter-clockwise, in degrees, a flipped one after it is mirrored left to right
output-rotate-example-1 = show it on a monitor that stands on its side

## enable
output-enable = Bring a disabled output back into the layout

## disable
output-disable = Take an output out of the layout
output-disable-help = Its workspaces move to another output, which power off does not do. The last output that shows the desktop stays. { output-until-reload }

## primary
output-primary = Make an output the primary one

## clear-primary
output-clear-primary = Leave no output the primary one

## mirror
output-mirror = Make an output show what another one does
output-mirror-shown = The name of the output it shows
output-mirror-example-1 = show the laptop's screen on the projector

## unmirror
output-unmirror = Give an output that mirrors another its own workspaces again

## create
output-create = Add a virtual output and print its name
output-create-mode = Its size in pixels, and its refresh rate in hertz after an @ when it is not 60
output-create-name = Its name, one lys-wm chooses when left out
output-create-scale = Its scale, that of the config when left out
output-create-example-1 = add an output to share or to stream
output-create-example-2 = add one for a tablet

## remove
output-remove = Remove a virtual output
output-remove-help = Its workspaces move to another output, as when a cable is pulled.

## zoom
output-zoom = Magnify the output under the pointer
output-zoom-to = In, out, reset, or a factor from 1 to 16
output-zoom-example-1 = magnify half as much again, around the pointer
output-zoom-example-2 = magnify three times
output-zoom-example-3 = show everything again

## cast
output-cast = Show an output in the dynamic screencasts
output-cast-help = A dynamic screencast goes on without a stop when it is pointed at something else.

## frames
output-frames = Count the frames each output has shown

## brightness
output-brightness = Print or set how bright an output is
output-brightness-help = Without LEVEL the brightness is printed. A change stops at the lowest level that the config of lys-shell allows, and the level it reached is printed.
output-brightness-level = The level from 0 to 100, or a step such as +5 or -10
output-brightness-example-1 = set the focused output to 50%
output-brightness-example-2 = raise it by 10 points
output-brightness-example-3 = lower another one by 10 points

## resume-auto-brightness
output-resume-auto-brightness = Let the light in the room set the brightness again
output-resume-auto-brightness-help = Automatic brightness pauses when the brightness is changed by hand.

## night-light
output-night-light = Print or set whether the outputs show warmer colours for the night
output-night-light-help = Without STATE it is printed, with the colour temperature while it is on. A schedule turns it on or off again at its next change.
output-night-light-state = Turn it on or off, or switch between the two
output-night-light-example-1 = turn it on, or off when it is on

## preview-night-light
output-preview-night-light = Show a colour temperature for { $seconds } seconds
output-preview-night-light-help = Afterwards the outputs show what they did before, the night light when it is on.
output-preview-night-light-kelvin = The colour temperature, from { $warmest }, the warmest, to { $coolest }
output-preview-night-light-example-1 = see how warm 3000 kelvin is
