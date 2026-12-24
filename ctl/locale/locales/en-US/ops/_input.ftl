### lysctl input

input-summary = The input devices, the keyboard layout and the lock keys
input-label-number = Number
input-label-caps-lock = Caps Lock
input-label-num-lock = Num Lock
input-label-scroll-lock = Scroll Lock
input-error-no-active-layout = the keyboard has no active layout
input-error-no-layout = no layout is called { $name }
input-error-several-layouts =
    { $count ->
       *[other] { $count } layouts are called { $name }; name one of them by its number
    }
input-error-delay = { $value } is neither { $off } nor a time from 0ms to { $longest }ms

## list
input-list = List the input devices
input-list-empty = There are no input devices.

## layouts
input-layouts = List the layouts of the keyboard and mark the active one
input-layouts-empty = The keyboard has no layout.

## layout
input-layout = Print or choose the layout of the keyboard
input-layout-layout = The number or the name of a layout, as layouts lists them, or { $next }
input-layout-example-1 = go to the next layout, and from the last to the first
input-layout-example-2 = type with the Danish layout

## locks
input-locks = Show which lock keys are on

## sticky-keys
input-sticky-keys = Let a modifier pressed alone hold for the next key
input-sticky-keys-help = Pressed twice, the modifier stays on until it is pressed again.
input-sticky-keys-state = Turn it on or off

## slow-keys
input-slow-keys = Take a key only once it was held for a time
input-slow-keys-delay = How long to hold a key, or { $off }
input-slow-keys-example-1 = ignore keys that are only brushed
input-slow-keys-example-2 = take every key at once
