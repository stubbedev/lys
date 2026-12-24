### lysctl app

app-summary = Die installierten Apps und welche davon was öffnet
app-param-app = Die ID oder der Name einer App, wie list sie zeigt
app-param-type = Ein Typ wie image/png, eine Dateiendung wie .png oder ein Linkanfang wie https:
app-label-comment = Kommentar
app-label-command = Befehl
app-label-opens = Öffnet
app-label-action = Aktion
app-no-opener = keine App öffnet { $type }
app-error-action-and-target = eine Aktion öffnet keine Dateien: geben Sie ein Ziel oder eine Aktion an, nicht beides
app-error-reach-portal = das Portal erreichen, das eigene Standards führt
app-error-unknown-ending = kein Dateityp mit der Endung { $ending } ist bekannt
app-error-not-type = { $value } ist kein Typ wie image/png, .png oder https:

## list
app-list = Die Apps auflisten
app-list-all = Auch die Apps auflisten, die Menüs auslassen
app-list-empty = Es gibt keine Apps.

## show
app-show = Eine App, ihren Befehl und ihre Aktionen zeigen

## start
app-start = Eine App starten, mit Dateien oder Links, falls angegeben
app-start-help = Die App überdauert das Terminal, aus dem sie gestartet wird.
app-start-example-1 = einen Link in Firefox öffnen
app-start-example-2 = sie mit einer der Aktionen starten, die show auflistet
app-start-target = Eine zu öffnende Datei oder ein Link
app-start-action = Eine der Aktionen der App

## run
app-run = Einen Befehl ausführen, der das Terminal überdauert
app-run-help = Der Befehl läuft ohne Shell und ohne Ein- oder Ausgabe im aktuellen Verzeichnis. Setzen Sie -- vor einen Befehl mit eigenen Optionen.
app-run-example-1 = eine Datei abspielen, bis mpv geschlossen wird
app-run-example-2 = eine Shell-Zeile ausführen
app-run-command = Das Programm, dann seine Argumente

## openers
app-openers = Die Apps auflisten, die einen Typ öffnen, und den Standard markieren
app-openers-example-1 = auflisten, was ein PDF-Dokument öffnet
app-openers-empty = Keine App öffnet diesen Typ.

## default
app-default = Die App ausgeben oder festlegen, die einen Typ öffnet
app-default-help = Ohne APP wird der Standard ausgegeben.
app-default-example-1 = ausgeben, was ein PDF-Dokument öffnet
app-default-example-2 = Links in Firefox öffnen
app-default-app = Die ID oder der Name der App, die ab jetzt verwendet wird

## reset-default
app-reset-default = Wieder das System die App wählen lassen, die einen Typ öffnet
