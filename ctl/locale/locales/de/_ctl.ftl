### lysctl und lys-mcp: was jeder Befehl sagt

ctl-summary = Den lys-Desktop steuern

## Help
ctl-title-usage = Aufruf:
ctl-title-arguments = Argumente
ctl-title-options = Optionen
ctl-title-commands = Befehle
ctl-title-examples = Beispiele
ctl-title-more = Weiteres
ctl-title-exit-status = Exit-Status
ctl-area-shell = Shell
ctl-area-compositor = Compositor
ctl-area-media = Medien und Aufnahme
ctl-area-system = System
ctl-area-apps = Apps
ctl-option-json = Das Ergebnis als JSON ausgeben, eine Beobachtung als eine Zeile je Wert
ctl-option-help = Zeigen, wie der Befehl verwendet wird
ctl-option-version = Die Version ausgeben
ctl-option-yes = Ohne Rückfrage ausführen
ctl-command-help = Zeigen, wie ein Befehl verwendet wird
ctl-command-completion = Die Vervollständigungen für eine Shell ausgeben
ctl-command-man = Die Handbuchseite ausgeben
ctl-param-values = { $help } ({ $values })
ctl-param-default = { $help } (ohne Angabe { $default })
ctl-param-secret = { $help } ({ $stdin } fragt danach oder liest die Standardeingabe)
ctl-param-stdin = { $help } ({ $stdin } liest die Standardeingabe)
ctl-exit-done = erledigt
ctl-exit-failed = fehlgeschlagen
ctl-exit-misused = die Befehlszeile ist falsch
ctl-exit-not-running = der Dienst läuft nicht
ctl-exit-refused = abgelehnt oder abgebrochen
ctl-exit-other-version = der Dienst spricht eine andere Version seines Protokolls
ctl-run-help = Mit „{ $command }“ erfahren Sie, wie er verwendet wird.
ctl-version = { $program } Version { $version }
ctl-man-section = Benutzerbefehle
ctl-man-name = Name
ctl-man-synopsis = Übersicht
ctl-effect-read = Es ändert nichts.
ctl-effect-write = Es ändert, was sich zurückändern lässt.
ctl-effect-destructive = Was es tut, lässt sich nicht rückgängig machen.
ctl-effect-undoes = Der ausgegebene Befehl macht es rückgängig.
ctl-effect-undoes-sometimes = Was es tut, lässt sich nicht rückgängig machen, es sei denn, es gibt den Befehl dafür aus.
ctl-effect-confirms = Es fragt unter Umständen zuerst nach; { $flag } antwortet mit Ja.
ctl-content-help = Es wird Byte für Byte ausgegeben. In JSON ist es Text oder Base64-Daten, wenn es kein UTF-8-Text ist.

## Questions
ctl-confirm-choices = [j/N]
ctl-confirm-yes-short = j
ctl-confirm-yes = ja
ctl-enter-secret = { $what }:
ctl-secret-value = der Wert

## Results
ctl-yes = ja
ctl-no = nein

## Errors
ctl-cause = { $what }: { $detail }
ctl-error-operation = { $operation }: { $failure }
ctl-error-not-running = { $service } läuft nicht
ctl-error-not-running-provided = { $service } läuft nicht ({ $provider } stellt ihn bereit)
ctl-error-timeout = { $service } hat nicht rechtzeitig geantwortet
ctl-error-missing = { $name } fehlt
ctl-error-no-parameter = es gibt keinen Parameter { $name }
ctl-error-not-one-of = { $value } ist keiner der Werte { $values }
ctl-error-not-duration = { $value } ist keine Dauer wie 30s oder 5m
ctl-error-not-utf8 = es ist kein UTF-8-Text
ctl-error-not-boolean = { $value } ist weder true noch false
ctl-error-not-number = { $value } ist keine Zahl
ctl-error-not-natural = { $value } ist keine ganze Zahl von 0 bis { $largest }
ctl-error-not-integer = { $value } ist keine ganze Zahl
ctl-error-not-array = { $name }: { $value } ist kein Array
ctl-error-not-json-type = { $name }: { $value } ist kein JSON-Wert vom Typ { $type }
ctl-error-not-level = { $value } ist weder eine Stufe von 0 bis 100 noch ein Schritt wie +5 oder -10
ctl-error-empty = es ist leer
ctl-error-no-path = "" ist kein Pfad
ctl-error-find-file = die Datei { $value } finden
ctl-error-unknown-account = unbekanntes Konto: { $name }
ctl-error-unknown-folder = unbekannter Ordner: { $name }
ctl-error-unknown-app = unbekannte App: { $name }
ctl-error-unknown-path = unbekannter Pfad: { $name }
ctl-error-unknown-launcher-row = unbekannte Zeile des Starters: { $name }
ctl-error-write-json = das Ergebnis als JSON schreiben
ctl-error-write-result = das Ergebnis schreiben
ctl-error-nobody-to-ask = { $question } Niemand ist da, um zu antworten; { $flag } sagt Ja
ctl-error-read-answer = die Antwort lesen
ctl-error-cancelled = abgebrochen
ctl-error-secret-on-command-line = { $name }: Ein Geheimnis gehört nicht in die Befehlszeile; geben Sie { $stdin } an, um danach gefragt zu werden oder es von der Standardeingabe zu lesen
ctl-error-stdin-taken = { $name }: Die Standardeingabe wurde bereits für einen anderen Wert gelesen
ctl-error-read-stdin = { $name }: die Standardeingabe lesen
ctl-error-too-many = { $value } ist ein Argument zu viel
ctl-error-no-command = es gibt keinen Befehl { $command }
ctl-error-no-command-near = es gibt keinen Befehl { $command }; meinten Sie { $near }?
ctl-error-flag-value = ungültiges Argument { $value } für die Option „{ $flag }“
ctl-error-no-flag = unbekannte Option: { $flag }
ctl-error-flag-needs-value = die Option braucht ein Argument: { $flag }
ctl-error-flag-syntax = falsche Schreibweise einer Option: { $flag }
ctl-error-shell = SHELL ist eine von { $shells }
ctl-error-write-completions = die Vervollständigungen für { $shell } schreiben
ctl-error-write-manual = die Handbuchseite schreiben
ctl-error-read-terminal = die Einstellungen des Terminals lesen
ctl-error-hide-typing = das Terminal daran hindern, die Eingabe anzuzeigen
ctl-error-show-typing = das Terminal die Eingabe wieder anzeigen lassen
ctl-error-not-connected = dieses Programm ist nicht mit dem Bus verbunden
ctl-error-close-bus = die Verbindung zum Bus schließen

## Services
ctl-service-compositor = der Compositor
ctl-service-shell = die Shell

## What several nouns share
ctl-on = an
ctl-off = aus
ctl-workspace-help = Eine Arbeitsfläche ist ihre Nummer, der Name, den ihr eine Arbeitsflächenregel gibt, e+1 oder e-1 für die nächste oder vorige offene auf allen Ausgaben, m+1 oder m-1 für die der fokussierten Ausgabe, leer für die niedrigste freie Nummer oder previous für die zuvor gezeigte.
ctl-toward-output = ihr Name, eine Richtung von der fokussierten aus oder next
ctl-error-no-focused-output = keine Ausgabe hat den Fokus
ctl-error-no-output-called = keine Ausgabe heißt { $name }
ctl-error-any-window = dies kann jedes Fenster treffen, und eines, das nicht erreicht werden soll, ist offen
ctl-error-no-app-called = keine App heißt { $name }
ctl-error-several-apps-called =
    { $count ->
       *[other] { $count } Apps heißen { $name }; nennen Sie eine davon bei ihrer ID
    }
ctl-to-undo = rückgängig mit:
ctl-undo = Eine Änderung zurücknehmen
ctl-undo-help = Eine Änderung kann einmal zurückgenommen werden, solange { $program } läuft.
ctl-undo-change = Was die Änderung ausgegeben hat
ctl-edit-clear = Ein Teil, der leer werden soll; mehrmals möglich
ctl-error-edit-nothing = es gibt nichts zu ändern: sagen Sie, was anders werden oder was leer werden soll
ctl-error-edit-both = { $part } ist angegeben und soll zugleich leer werden
ctl-error-edit-empty = { $part } ist leer angegeben: leeren Sie es mit { $flag }
ctl-param-account = Der Name, die Adresse oder die ID eines Kontos
ctl-error-no-account-called = kein Konto heißt { $name }
ctl-error-several-accounts-called =
    { $count ->
       *[other] { $count } Konten heißen { $name }; nennen Sie eines davon über seine ID
    }
ctl-error-connection-gone = die Verbindung { $uuid } gibt es nicht mehr

## Labels that many results have
ctl-label-name = Name
ctl-label-state = Zustand
ctl-label-id = ID
ctl-label-uuid = UUID
ctl-label-output = Ausgabe
ctl-label-app = App
ctl-label-device = Gerät
ctl-label-size = Größe
ctl-label-icon = Symbol
ctl-label-kind = Art
ctl-label-address = Adresse
ctl-label-workspace = Arbeitsfläche
ctl-label-volume = Lautstärke
ctl-label-muted = Stumm
ctl-label-used = Belegt
ctl-label-title = Titel
ctl-label-profile = Profil
ctl-label-folder = Ordner
ctl-label-file = Datei
ctl-label-path = Pfad
ctl-label-description = Beschreibung
ctl-label-account = Konto
ctl-label-layout = Layout
ctl-label-type = Typ
ctl-label-status = Status
ctl-label-total = Gesamt
ctl-label-available = Verfügbar
ctl-label-modified = Geändert
ctl-label-date = Datum
ctl-label-automatic = Automatisch
ctl-label-port = Anschluss
ctl-label-error = Fehler
