launcher-encoding-encoded = { $encoding } encoded
launcher-encoding-decoded = { $encoding } decoded
launcher-jwt-header = JWT header, signature not verified
launcher-jwt-claims = JWT claims, signature not verified
launcher-jwt-unverified = The signature is not verified: anyone can write these claims.
launcher-hash-of-text = { $hash } of the text
launcher-action-copy-hash = Copy { $hash }
launcher-generated-uuid = Random UUID
launcher-generated-password = Random password, { $length ->
    [one] { $length } character
   *[other] { $length } characters
}
launcher-timestamp-unix = Unix time
launcher-timestamp-local = Local time, { $zone }
launcher-color-hex = Hex
launcher-color-gamut = Gamut
launcher-color-clipped = Outside sRGB, shown clipped
launcher-color-contrast = Contrast on the background
launcher-color-contrast-aaa = { $ratio }:1, AAA
launcher-color-contrast-aa = { $ratio }:1, AA
launcher-color-contrast-aa-large = { $ratio }:1, AA for large text only
launcher-color-contrast-fails = { $ratio }:1, too low for text
launcher-transform-upper = Upper case
launcher-transform-lower = Lower case
launcher-transform-title = Title Case
launcher-transform-snake = snake_case
launcher-transform-kebab = kebab-case
launcher-transform-camel = camelCase
launcher-transform-json = JSON, pretty-printed
launcher-transform-minify = JSON, minified
launcher-transform-trim = Lines trimmed
launcher-transform-sort = Lines sorted
launcher-transform-of-clipboard = { $transform }, from the clipboard
launcher-section-timers = Timers
launcher-timer-start-timer = Start a { $span } Timer
launcher-timer-start-stopwatch = Start a Stopwatch
launcher-timer-remind-in = Remind Me in { $span }
launcher-timer-remind-at = Remind Me at { $time }
launcher-timer-remind-on = Remind Me { $time }
launcher-timer-kind-timer = Timer
launcher-timer-kind-reminder = Reminder
launcher-timer-kind-stopwatch = Stopwatch
launcher-timer-left = { $time } left
launcher-timer-running-for = Running for { $time }
launcher-timer-reminds-at = At { $time }
launcher-reminder-not-added = The reminder was not added
launcher-timer-gone = The timer is no longer running
launcher-action-stop-stopwatch = Stop
launcher-action-cancel-timer = Cancel
launcher-action-copy-without-unit = Copy Without Unit
launcher-action-copy-without-separators = Copy Without Separators
launcher-action-copy-precision = Copy with Precision…
launcher-answer-decimals = { $places ->
    [0] No decimals
    [one] { $places } decimal
   *[other] { $places } decimals
}
launcher-picker-calculator-history = Calculator History
launcher-action-use-in-calculation = Use in New Calculation
launcher-footer-large-type = Large Type
