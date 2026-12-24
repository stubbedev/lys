### lysctl power

power-summary = The power profile, the battery, energy use, sleep and device power
power-service = the power service
power-off = off
power-charge-summary = { $limit }, { $why }
power-charge-summary-full-by = { $limit }, { $why }, full by { $time }
power-health-capacity = { $percent }, { $full } of { $design } { $unit }
power-health-cycles = { $count ->
    [one] { $count } cycle
   *[other] { $count } cycles
}
power-health-both = { $capacity }, { $cycles }
power-sleep-summary = { $asleep }, { $depth }
power-label-charge = Charge
power-label-next-unplug = Next unplug
power-label-health = Battery health
power-label-energy = Energy
power-label-paused = Paused
power-label-last-sleep = Last sleep
power-label-limit = Limit
power-label-resumes-under = Resumes under
power-label-full-by = Full by
power-label-dock = Dock
power-label-power = Power
power-label-cpu = CPU
power-label-gpu = GPU
power-label-wakeups = Wakeups/s
power-label-impact = Impact
power-label-unit = Unit
power-label-scope = Scope
power-label-error = Error
power-label-slept = Slept
power-label-for = For
power-label-depth = Depth
power-label-deepest = Deepest
power-label-drain = Drain
power-label-woken-by = Woken by
power-label-kept-shallow-by = Kept shallow by
power-label-hibernated = Hibernated
power-label-policy = Policy
power-label-left-to = Left to
power-label-setting = Setting
power-label-value = Value
power-label-why = Why
power-label-usb-policy = USB policy
power-label-product = Product
power-label-wakes-from = Wakes from
power-label-stands-for = Stands for
power-error-without = it runs without { $part } on this machine
power-error-measure = measure for { $time }

## status
power-status = Show the profile, the battery, the power drawn, what is paused and the last sleep
power-status-help = A part that lys-power runs without, as on a machine without the hardware, is off. The next unplug is what the unplugs recorded at this time of the week predict for today.

## profile
power-profile = Print or switch the power profile
power-profile-help = Without PROFILE the active one is printed.
power-profile-profile = The profile to switch to
power-profile-example-1 = step to the next one, from the most frugal to the fastest

## limit
power-limit = Print or set the charge the battery stops at
power-limit-help = Without PERCENT the limit is printed, with why the battery holds or charges to full. A limit of 100 holds nothing.
power-limit-percent = The charge to stop at, in percent

## full
power-full = Charge to 100% until the next unplug

## energy
power-energy = Show the energy each app uses, the hungriest first
power-energy-help = On battery lys-power measures all the time and answers at once. Otherwise it starts to, and the answer waits until it has covered the time asked for.
power-energy-for = The least time to measure over, up to { $longest }
power-energy-empty = No app was busy.
power-error-measure-time = { $time } is not a time to measure for, which is at most { $longest }

## paused
power-paused = List the background units picked to pause on battery, and which are paused
power-paused-empty = No units are picked to pause.

## resume
power-resume = Resume the paused units until the next unplug

## sleeps
power-sleeps = Show how the last sleeps went, the newest first
power-sleeps-help = Each with how deep it was, what it drew from the battery, what kept it shallow and what woke it.
power-sleeps-empty = No sleep has been measured yet.

## devices
power-devices = Show the setting that powers each idle device down, and why it is managed or left alone
power-devices-help = A value that lys-power has yet to set is shown with the one it is moving to. While another power manager runs, every setting is left to it.
power-devices-empty = No device has a power setting.

## wakers
power-wakers = List the devices that may wake the machine
power-wakers-help = Under the USB policy battery, removable USB devices lose that while on battery; under keep every device keeps it.
power-wakers-empty = No device may wake the machine.
