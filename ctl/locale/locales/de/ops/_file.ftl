### lysctl file

file-summary = Papierkorb, Laufwerke, Netzwerkorte und Dateisuche
file-service-drives = der Laufwerksdienst
file-location-help = Ein Ort ist ein Pfad, oder etwa sftp://ann@host/srv, smb://host/share, davs://host/files, ftp://host/ oder mtp://1-3/ für das, was anderswo liegt.
file-param-password = Das Passwort für den Server, statt des von der Dateiverwaltung gespeicherten
file-param-file-or-folder = Eine Datei oder ein Ordner
file-param-drive = Der Name eines Laufwerks, sein Gerät oder wo es eingehängt ist
file-label-drive = Laufwerk
file-label-mounted-at = Eingehängt in
file-label-target = Ziel
file-label-from = Herkunft
file-label-trashed = Gelöscht
file-transferred = { $count ->
    [one] { $count } Datei nach { $to }
   *[other] { $count } Dateien nach { $to }
}
file-skipped = { $count ->
    [one] { $count } übersprungen
   *[other] { $count } übersprungen
}
file-written = { $size } nach { $path }
file-deleted = { $count ->
    [one] { $count } Datei gelöscht
   *[other] { $count } Dateien gelöscht
}
file-error-no-location = { $value } ist kein Ort
file-error-find = { $value } finden
file-error-part = einen Teil ab 0 und von höchstens { $longest } Bytes lesen
file-error-too-long = es sind mehr als { $longest } Bytes übrig; lesen Sie einen Teil dieser Länge
file-error-is-folder = { $path } ist ein Ordner
file-error-read = { $path } lesen
file-error-not-regular = { $path } ist keine Datei mit eigenem Inhalt
file-error-not-folder = { $path } ist kein Ordner
file-error-no-home = es gibt keinen persönlichen Ordner
file-error-connect = mit { $server } verbinden
file-error-auth = { $detail }; geben Sie das Passwort an oder lassen Sie es die Dateiverwaltung speichern
file-error-host-key = { $detail }; verbinden Sie sich zuerst mit der Dateiverwaltung, um ihm zu vertrauen
file-error-certificate = { $detail }; verbinden Sie sich stattdessen mit der Dateiverwaltung, um ihm zu vertrauen
file-error-limit = die Grenze { $limit } liegt nicht zwischen 1 und { $longest }
file-error-no-drive = kein Laufwerk heißt { $name }
file-error-several-drives = { $count ->
    [one] { $count } Laufwerke heißen { $name }; nennen Sie eines davon bei seinem Gerät
   *[other] { $count } Laufwerke heißen { $name }; nennen Sie eines davon bei seinem Gerät
}
file-error-encrypted = { $drive } ist verschlüsselt; geben Sie seine Passphrase an
file-error-not-removable = { $drive } ist kein Laufwerk zum Abziehen; file unmount hängt es aus
file-error-no-shell = die Shell, die { $drive } erreicht, läuft nicht
file-error-drive-gone = { $drive } ist nicht mehr da
file-error-busy = { $detail } durch { $holders }
file-error-no-trashed = keine gelöschte Datei heißt { $name }
file-error-several-trashed = { $count ->
    [one] { $count } gelöschte Dateien heißen { $name }; nennen Sie eine davon bei ihrem Namen im Papierkorb
   *[other] { $count } gelöschte Dateien heißen { $name }; nennen Sie eine davon bei ihrem Namen im Papierkorb
}
file-error-holds-unreachable = { $location } enthält Dateien, die nicht erreicht werden dürfen
file-error-trash-unreachable = der Papierkorb enthält Dateien, die nicht erreicht werden dürfen

## search
file-search = Dateien nach den Wörtern in ihren Namen finden
file-search-help = Der beste Treffer kommt zuerst, zuletzt benutzte Dateien vor den übrigen. Caches, Build-Ausgaben und andere Laufwerke bleiben außen vor.
file-search-word = Ein Teil des Namens, in beliebiger Schreibung
file-search-in = Der Ordner, in dem gesucht wird, sonst der persönliche Ordner
file-search-limit = Wie viele Dateien höchstens aufgelistet werden
file-search-hidden = Auch versteckte Dateien durchsuchen
file-search-empty = Keine Datei heißt so.
file-search-example-1 = die Namen mit beiden Wörtern finden

## open
file-open = Dateien oder Links mit der passenden App öffnen
file-open-help = app default sagt, welche App das ist, und app openers, welche es sonst gibt.
file-open-target = Eine Datei oder ein Link
file-open-app = Die ID oder der Name der App, die verwendet wird
file-open-example-1 = ein Bild mit einer anderen App öffnen

## reveal
file-reveal = Dateien ausgewählt in der Dateiverwaltung zeigen

## list
file-list = Einen Ordner auflisten, auch auf einem Server oder Telefon
file-list-help = ls tut dasselbe für einen Ordner auf diesem Rechner. { file-location-help }
file-list-location = Der aufzulistende Ordner
file-list-empty = Der Ordner ist leer.
file-list-example-1 = einen Ordner auf einem Server auflisten
file-list-example-2 = mit dem Passwort aus einer Datei anmelden

## read
file-read = Eine Datei ausgeben, auch auf einem Server oder Telefon
file-read-help = cat tut dasselbe für eine Datei auf diesem Rechner. { ctl-content-help } Von einer Datei über { $mebibytes } MiB wird ein Teil gelesen, den ein Versatz und eine Länge bestimmen; copy nimmt sie ganz. { file-location-help }
file-read-location = Die zu lesende Datei
file-read-offset = Wie viele Bytes übersprungen werden
file-read-length = Wie viele Bytes höchstens gelesen werden, sonst alle übrigen
file-read-example-1 = eine Datei auf einem Server ausgeben
file-read-example-2 = einen Teil einer Datei ausgeben

## write
file-write = Einen Text in eine Datei schreiben
file-write-help = Er ersetzt auf einmal alles, was die Datei enthielt: Wer die Datei liest, bekommt den alten oder den neuen Text. Die nötigen Ordner werden angelegt.
file-write-text = Was geschrieben wird
file-write-path = Die zu schreibende Datei
file-write-confirm = { $size } nach { $path } schreiben, anstelle dessen, was sie enthält?
file-write-example-1 = schreiben, was eine andere Datei enthält

## copy and move
file-transfer-to = Der Ordner, in den sie kommen
file-transfer-existing = Was geschieht, wenn ein Name vergeben ist
file-transfer-confirm = Ersetzen, was in { $to } denselben Namen hat?
file-transfer-example-1 = eine Datei an einen Server senden
file-transfer-example-2 = die Bilder eines Telefons holen
file-copy = Dateien auf oder von einem Server, Telefon oder Laufwerk kopieren
file-copy-help = cp tut dasselbe zwischen zwei Ordnern dieses Rechners. Vorhandenes wird nur überschrieben, wenn es ersetzt werden soll. { file-location-help }
file-move = Dateien auf oder von einem Server, Telefon oder Laufwerk verschieben
file-move-help = mv tut dasselbe zwischen zwei Ordnern dieses Rechners. Was sich nicht umbenennen lässt, wird ganz kopiert, bevor das Original entfernt wird. Vorhandenes wird nur überschrieben, wenn es ersetzt werden soll. { file-location-help }

## trash
file-trash = Dateien in den Papierkorb legen
file-trash-help = Jede kommt in den Papierkorb des Laufwerks, auf dem sie liegt, und restore holt sie zurück.

## list-trash
file-list-trash = Auflisten, was im Papierkorb jedes Laufwerks liegt
file-list-trash-empty = Der Papierkorb ist leer.

## restore
file-restore = Dateien aus dem Papierkorb an ihren alten Ort zurücklegen
file-restore-help = Was inzwischen dort liegt, wird nicht überschrieben.
file-restore-file = Ihr Name im Papierkorb, wie list-trash ihn zeigt, oder ihr früherer Pfad

## empty-trash
file-empty-trash = Alles im Papierkorb endgültig löschen
file-empty-trash-confirm = Alles im Papierkorb endgültig löschen?

## list-drives
file-list-drives = Die Laufwerke und Telefone auflisten und die eingehängten markieren
file-list-drives-empty = Kein Laufwerk ist angeschlossen.

## mount
file-mount = Ein Laufwerk einhängen und, wenn es verschlüsselt ist, entsperren
file-mount-passphrase = Was ein verschlüsseltes Laufwerk entsperrt
file-mount-example-1 = ein Laufwerk über seinen Namen einhängen
file-mount-example-2 = nach der Passphrase fragen und ein verschlüsseltes einhängen

## unmount
file-unmount = Ein Laufwerk aushängen, das angeschlossen bleibt

## eject
file-eject = Ein Laufwerk aushängen und abschalten, um es abzuziehen

## watch
file-watch = Jedes Laufwerk jetzt ausgeben und wenn es angeschlossen, eingehängt oder entfernt wird
