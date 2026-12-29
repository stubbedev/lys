launcher-encoding-encoded = { $encoding } encodé
launcher-encoding-decoded = { $encoding } décodé
launcher-jwt-header = En-tête JWT, signature non vérifiée
launcher-jwt-claims = Revendications JWT, signature non vérifiée
launcher-jwt-unverified = La signature n’est pas vérifiée : n’importe qui peut écrire ces revendications.
launcher-hash-of-text = { $hash } du texte
launcher-action-copy-hash = Copier { $hash }
launcher-generated-uuid = UUID aléatoire
launcher-generated-password = Mot de passe aléatoire, { $length ->
    [one] { $length } caractère
   *[other] { $length } caractères
}
launcher-timestamp-unix = Heure Unix
launcher-timestamp-local = Heure locale, { $zone }
launcher-color-hex = Hex
launcher-color-gamut = Gamut
launcher-color-clipped = Hors sRGB, affichée écrêtée
launcher-color-contrast = Contraste sur le fond
launcher-color-contrast-aaa = { $ratio }:1, AAA
launcher-color-contrast-aa = { $ratio }:1, AA
launcher-color-contrast-aa-large = { $ratio }:1, AA pour le grand texte seulement
launcher-color-contrast-fails = { $ratio }:1, trop faible pour du texte
launcher-transform-upper = Majuscules
launcher-transform-lower = Minuscules
launcher-transform-title = Majuscule À Chaque Mot
launcher-transform-snake = snake_case
launcher-transform-kebab = kebab-case
launcher-transform-camel = camelCase
launcher-transform-json = JSON, mis en forme
launcher-transform-minify = JSON, minifié
launcher-transform-trim = Lignes rognées
launcher-transform-sort = Lignes triées
launcher-transform-of-clipboard = { $transform }, depuis le presse-papiers
launcher-section-timers = Minuteurs
launcher-timer-start-timer = Lancer un minuteur de { $span }
launcher-timer-start-stopwatch = Lancer un chronomètre
launcher-timer-remind-in = Me rappeler dans { $span }
launcher-timer-remind-at = Me rappeler à { $time }
launcher-timer-remind-on = Me le rappeler { $time }
launcher-timer-kind-timer = Minuteur
launcher-timer-kind-reminder = Rappel
launcher-timer-kind-stopwatch = Chronomètre
launcher-timer-left = Encore { $time }
launcher-timer-running-for = En cours depuis { $time }
launcher-timer-reminds-at = À { $time }
launcher-reminder-not-added = Le rappel n’a pas été ajouté
launcher-timer-gone = Le minuteur ne tourne plus
launcher-action-stop-stopwatch = Arrêter
launcher-action-cancel-timer = Annuler
launcher-action-copy-without-unit = Copier sans l’unité
launcher-action-copy-without-separators = Copier sans séparateurs
launcher-action-copy-precision = Copier avec une précision…
launcher-answer-decimals = { $places ->
    [0] Aucune décimale
    [one] { $places } décimale
   *[other] { $places } décimales
}
launcher-picker-calculator-history = Historique de la calculatrice
launcher-action-use-in-calculation = Utiliser dans un nouveau calcul
launcher-footer-large-type = Grand texte
