launcher-encoding-encoded = { $encoding } gecodeerd
launcher-encoding-decoded = { $encoding } gedecodeerd
launcher-jwt-header = JWT-header, handtekening niet gecontroleerd
launcher-jwt-claims = JWT-claims, handtekening niet gecontroleerd
launcher-jwt-unverified = De handtekening is niet gecontroleerd: iedereen kan deze claims schrijven.
launcher-hash-of-text = { $hash } van de tekst
launcher-action-copy-hash = { $hash } kopiëren
launcher-generated-uuid = Willekeurige UUID
launcher-generated-password = Willekeurig wachtwoord, { $length ->
    [one] { $length } teken
   *[other] { $length } tekens
}
launcher-timestamp-unix = Unix-tijd
launcher-timestamp-local = Lokale tijd, { $zone }
launcher-color-hex = Hex
launcher-color-gamut = Gamut
launcher-color-clipped = Buiten sRGB, afgekapt getoond
launcher-color-contrast = Contrast met de achtergrond
launcher-color-contrast-aaa = { $ratio }:1, AAA
launcher-color-contrast-aa = { $ratio }:1, AA
launcher-color-contrast-aa-large = { $ratio }:1, AA alleen voor grote tekst
launcher-color-contrast-fails = { $ratio }:1, te laag voor tekst
launcher-transform-upper = Hoofdletters
launcher-transform-lower = Kleine letters
launcher-transform-title = Elk Woord Een Hoofdletter
launcher-transform-snake = snake_case
launcher-transform-kebab = kebab-case
launcher-transform-camel = camelCase
launcher-transform-json = JSON, opgemaakt
launcher-transform-minify = JSON, verkleind
launcher-transform-trim = Regels bijgesneden
launcher-transform-sort = Regels gesorteerd
launcher-transform-of-clipboard = { $transform }, van het klembord
launcher-section-timers = Timers
launcher-timer-start-timer = Timer van { $span } starten
launcher-timer-start-stopwatch = Stopwatch starten
launcher-timer-remind-in = Herinner me over { $span }
launcher-timer-remind-at = Herinner me om { $time }
launcher-timer-remind-on = Herinner me { $time }
launcher-timer-kind-timer = Timer
launcher-timer-kind-reminder = Herinnering
launcher-timer-kind-stopwatch = Stopwatch
launcher-timer-left = Nog { $time }
launcher-timer-running-for = Loopt al { $time }
launcher-timer-reminds-at = Om { $time }
launcher-reminder-not-added = De herinnering is niet toegevoegd
launcher-timer-gone = De timer loopt niet meer
launcher-action-stop-stopwatch = Stoppen
launcher-action-cancel-timer = Annuleren
launcher-action-copy-without-unit = Kopiëren zonder eenheid
launcher-action-copy-without-separators = Kopiëren zonder scheidingstekens
launcher-action-copy-precision = Kopiëren met precisie…
launcher-answer-decimals = { $places ->
    [0] Geen decimalen
    [one] { $places } decimaal
   *[other] { $places } decimalen
}
launcher-picker-calculator-history = Rekenmachinegeschiedenis
launcher-action-use-in-calculation = Gebruiken in nieuwe berekening
launcher-footer-large-type = Grote tekst
