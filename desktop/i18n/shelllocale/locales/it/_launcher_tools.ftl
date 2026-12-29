launcher-encoding-encoded = { $encoding } codificato
launcher-encoding-decoded = { $encoding } decodificato
launcher-jwt-header = Intestazione JWT, firma non verificata
launcher-jwt-claims = Claim JWT, firma non verificata
launcher-jwt-unverified = La firma non è verificata: chiunque può scrivere questi claim.
launcher-hash-of-text = { $hash } del testo
launcher-action-copy-hash = Copia { $hash }
launcher-generated-uuid = UUID casuale
launcher-generated-password = Password casuale, { $length ->
    [one] { $length } carattere
   *[other] { $length } caratteri
}
launcher-timestamp-unix = Ora Unix
launcher-timestamp-local = Ora locale, { $zone }
launcher-color-hex = Hex
launcher-color-gamut = Gamut
launcher-color-clipped = Fuori da sRGB, mostrato ritagliato
launcher-color-contrast = Contrasto sullo sfondo
launcher-color-contrast-aaa = { $ratio }:1, AAA
launcher-color-contrast-aa = { $ratio }:1, AA
launcher-color-contrast-aa-large = { $ratio }:1, AA solo per testo grande
launcher-color-contrast-fails = { $ratio }:1, troppo basso per il testo
launcher-transform-upper = Maiuscolo
launcher-transform-lower = Minuscolo
launcher-transform-title = Iniziali Maiuscole
launcher-transform-snake = snake_case
launcher-transform-kebab = kebab-case
launcher-transform-camel = camelCase
launcher-transform-json = JSON, formattato
launcher-transform-minify = JSON, minimizzato
launcher-transform-trim = Righe rifilate
launcher-transform-sort = Righe ordinate
launcher-transform-of-clipboard = { $transform }, dagli appunti
launcher-section-timers = Timer
launcher-timer-start-timer = Avvia un timer di { $span }
launcher-timer-start-stopwatch = Avvia un cronometro
launcher-timer-remind-in = Ricordamelo tra { $span }
launcher-timer-remind-at = Ricordamelo alle { $time }
launcher-timer-remind-on = Ricordamelo { $time }
launcher-timer-kind-timer = Timer
launcher-timer-kind-reminder = Promemoria
launcher-timer-kind-stopwatch = Cronometro
launcher-timer-left = Mancano { $time }
launcher-timer-running-for = In corso da { $time }
launcher-timer-reminds-at = Alle { $time }
launcher-reminder-not-added = Il promemoria non è stato aggiunto
launcher-timer-gone = Il timer non è più in corso
launcher-action-stop-stopwatch = Ferma
launcher-action-cancel-timer = Annulla
launcher-action-copy-without-unit = Copia senza unità
launcher-action-copy-without-separators = Copia senza separatori
launcher-action-copy-precision = Copia con precisione…
launcher-answer-decimals = { $places ->
    [0] Nessun decimale
    [one] { $places } decimale
   *[other] { $places } decimali
}
launcher-picker-calculator-history = Cronologia della calcolatrice
launcher-action-use-in-calculation = Usa in un nuovo calcolo
launcher-footer-large-type = Testo grande
