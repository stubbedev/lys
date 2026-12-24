### lysctl config

config-summary = Die Einstellungen des Desktops
config-service = die Konfiguration
config-param-path = Die Einstellung oder der Abschnitt
config-label-setting = Einstellung
config-label-value = Wert
config-label-set-by = Gesetzt durch
config-label-section = Abschnitt
config-label-what-it-is = Inhalt
config-not-overridden = nicht überschrieben
config-dropped = verworfen
config-every-override = Alle Überschreibungen
config-error-no-section = es gibt keinen Abschnitt namens { $name }
config-error-not-set = { $path } ist nicht gesetzt
config-error-no-default = { $path } hat keinen Standardwert

## list
config-list = Die Einstellungen mit ihren Werten auflisten, und woher sie stammen
config-list-help = Eine Einstellung ist so, wie der Desktop sie ausliefert ({ $default }), durch die Konfigurationsdatei gesetzt ({ $config }) oder darüber hinaus überschrieben ({ $runtime }). API-Schlüssel und die Header-Werte eines KI-Anbieters werden verborgen.
config-list-under = Nur die Einstellungen dieses Abschnitts
config-list-empty = Solche Einstellungen gibt es nicht.

## get
config-get = Den Wert einer Einstellung oder eines ganzen Abschnitts ausgeben
config-get-help = Was hier ausgegeben wird, nimmt config set wieder an.
config-get-example-1 = ausgeben, wo die Leiste ist
config-get-example-2 = alle Einstellungen der Uhr ausgeben

## set
config-set = Eine Einstellung über die Konfigurationsdatei hinaus überschreiben
config-set-help = Eine Einstellung mit Text übernimmt den Wert unverändert, jede andere liest ihn als YAML. Eine laufende Shell übernimmt die Änderung sofort.
config-set-value = Der Wert, so wie get ihn ausgibt
config-set-example-1 = die Leiste verschieben
config-set-example-2 = den Abschnitt aus der Standardeingabe setzen

## reset
config-reset = Die Überschreibung einer Einstellung verwerfen
config-reset-help = Dann gilt wieder, was die Konfigurationsdatei sagt, oder sonst der Standardwert.
config-reset-path = Die Einstellung

## reset-all
config-reset-all = Alle Überschreibungen verwerfen
config-reset-all-help = Die Konfigurationsdatei bleibt unverändert.
config-reset-all-confirm = Alle Einstellungen verwerfen, die außerhalb der Konfigurationsdatei geändert wurden?

## sections
config-sections = Die Abschnitte auflisten, in denen die Einstellungen stehen
config-sections-empty = Es gibt keine Abschnitte.

## default
config-default = Ausgeben, welchen Wert eine Einstellung hat, solange sie nicht gesetzt ist
config-default-help = Ohne PATH sind es alle Einstellungen, als Konfigurationsdatei, die nichts ändert.
config-default-example-1 = ausgeben, wo die Leiste ist, solange sie nicht verschoben wird
config-default-example-2 = alle Einstellungen mit ihren Standardwerten in einer Datei ablegen

## schema
config-schema = Das JSON-Schema der Konfigurationsdatei ausgeben
config-schema-help = Ein Editor prüft und vervollständigt die Datei damit. Die Shell legt eine Kopie als schema.json neben die Datei.
