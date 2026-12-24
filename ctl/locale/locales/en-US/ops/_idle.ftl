### lysctl idle

idle-summary = Keeping the desktop awake while nobody uses it
idle-service = the idle inhibition
idle-forever = forever
idle-until-off = until it is turned off
idle-param-duration = How long, as 90, 30m, 1h30m or { $forever }, the stored duration when left out; a bare number is in minutes
idle-label-kept-awake = Kept awake
idle-label-ends = Ends
idle-label-remaining = Remaining
idle-label-duration = Duration
idle-label-apps = Apps
idle-label-reason = Reason
idle-error-length = { $value } is neither a length such as 90, 30m or 1h30m nor { $forever }

## status
idle-status = Show whether the desktop is kept awake, for how long and by which apps

## on
idle-on = Keep the desktop awake
idle-on-help = The outputs do not dim, the session does not lock and the machine does not suspend because nobody uses it. While it is on already, it gets a new end.
idle-on-example-1 = keep it awake for an hour and a half
idle-on-example-2 = keep it awake until it is turned off

## off
idle-off = Stop keeping the desktop awake
idle-off-help = An app that keeps it awake goes on doing so.

## toggle
idle-toggle = Keep the desktop awake, or stop when it is kept awake already

## duration
idle-duration = Print or set how long the desktop is kept awake unless told
idle-duration-help = Without DURATION it is printed. Setting it starts the time over while the desktop is kept awake.
idle-duration-duration = The new duration, as 90, 30m, 1h30m or { $forever }; a bare number is in minutes
idle-duration-example-1 = keep it awake for 45 minutes from now on

## holds
idle-holds = List the apps that keep the desktop awake, and why
idle-holds-empty = No app keeps the desktop awake.

## watch
idle-watch = Print what keeps the desktop awake now, and whenever that changes
